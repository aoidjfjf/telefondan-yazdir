package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed sumatra.exe
var sumatraEXE []byte

//go:embed web/icon.ico
var iconICO []byte

var (
	winspool            = windows.NewLazySystemDLL("winspool.drv")
	procEnumPrinters    = winspool.NewProc("EnumPrintersW")
	procDefaultPrinter  = winspool.NewProc("GetDefaultPrinterW")
	errTimeout          = errors.New("Yazıcı 5 dakikada cevap vermedi. Kağıdı ve kabloyu kontrol et.")
	printerAttrOffline  = uint32(0x400)
	printerStatusBroken = uint32(0x80 | 0x1000) // çevrimdışı, kullanılamıyor
)

type printerInfo2 struct {
	server, name, share, port, driver, comment, location *uint16
	devMode                                              uintptr
	sepFile, processor, datatype, params                 *uint16
	security                                             uintptr
	attributes, priority, defPriority, start, until      uint32
	status, jobs, avgPPM                                 uint32
}

func listPrinters() ([]Printer, error) {
	const flags = 2 | 4 // yerel + kullanıcının ağ bağlantıları
	var need, n uint32
	procEnumPrinters.Call(flags, 0, 2, 0, 0, uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&n)))
	if need == 0 {
		return nil, nil
	}
	// uint64 dilimi işaretçi hizasını garanti eder.
	buf := make([]uint64, need/8+1)
	ok, _, err := procEnumPrinters.Call(flags, 0, 2, uintptr(unsafe.Pointer(&buf[0])), uintptr(need),
		uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return nil, fmt.Errorf("Yazıcı listesi alınamadı: %w", err)
	}
	def := defaultPrinter()
	var out []Printer
	for _, p := range unsafe.Slice((*printerInfo2)(unsafe.Pointer(&buf[0])), n) {
		name := windows.UTF16PtrToString(p.name)
		out = append(out, Printer{Name: name, Default: name == def,
			Offline: p.attributes&printerAttrOffline != 0 || p.status&printerStatusBroken != 0})
	}
	return out, nil
}

func defaultPrinter() string {
	b := make([]uint16, 512)
	n := uint32(len(b))
	ok, _, _ := procDefaultPrinter.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(b)
}

func hidden(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	c.WaitDelay = 5 * time.Second
	return c
}

// sumatraPath gömülü PDF motorunu diske çıkarır; içeriği farklıysa yeniler.
func sumatraPath(dir string) (string, error) {
	p := filepath.Join(dir, "SumatraPDF.exe")
	if b, err := os.ReadFile(p); err == nil && sha256.Sum256(b) == sha256.Sum256(sumatraEXE) {
		return p, nil
	}
	return p, os.WriteFile(p, sumatraEXE, 0o700)
}

func printPDF(dir, pdf, printer string, o Options) error {
	exe, err := sumatraPath(dir)
	if err != nil {
		return fmt.Errorf("PDF motoru açılamadı: %w", err)
	}
	set := []string{}
	if o.Pages != "" {
		set = append(set, o.Pages)
	}
	color := "color"
	if o.Mono {
		color = "monochrome"
	}
	scale := "fit"
	if o.Exact {
		scale = "noscale"
	}
	set = append(set, fmt.Sprintf("%dx", o.Copies), color, scale, "paper="+o.Paper.name)
	if o.Duplex {
		set = append(set, "duplexlong")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, err := hidden(ctx, exe, "-print-to", printer, "-print-settings", strings.Join(set, ","), "-silent", pdf).CombinedOutput()
	if ctx.Err() != nil {
		return errTimeout
	}
	if err != nil {
		log.Printf("sumatra: %v %s", err, out)
		return errors.New("Yazıcıya gönderilemedi. Yazıcı açık mı, kablo takılı mı bak.")
	}
	return nil
}

const wordScript = `$ErrorActionPreference='Stop'
$w=New-Object -ComObject Word.Application
try{
 $w.Visible=$false;$w.DisplayAlerts=0;$w.AutomationSecurity=3
 $d=$w.Documents.Open($env:YZ_GIRIS,$false,$true,$false)
 $d.ExportAsFixedFormat($env:YZ_CIKIS,17)
 $d.Close(0)
}finally{$w.Quit(0)}`

func officeToPDF(in, out string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if k, err := registry.OpenKey(registry.CLASSES_ROOT, `Word.Application\CLSID`, registry.QUERY_VALUE); err == nil {
		k.Close()
		c := hidden(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", wordScript)
		c.Env = append(os.Environ(), "YZ_GIRIS="+in, "YZ_CIKIS="+out)
		msg, err := c.CombinedOutput()
		if err == nil {
			if _, err = os.Stat(out); err == nil {
				return nil
			}
		}
		log.Printf("word: %v %s", err, msg)
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		so := filepath.Join(os.Getenv(env), "LibreOffice", "program", "soffice.exe")
		if _, err := os.Stat(so); err != nil {
			continue
		}
		msg, err := hidden(ctx, so, "--headless", "--convert-to", "pdf", "--outdir", filepath.Dir(in), in).CombinedOutput()
		made := strings.TrimSuffix(in, filepath.Ext(in)) + ".pdf"
		if err == nil {
			if err = os.Rename(made, out); err == nil {
				return nil
			}
		}
		log.Printf("libreoffice: %v %s", err, msg)
	}
	return errors.New("Word dosyası açılamadı. Bilgisayarda Word ya da LibreOffice kurulu olmalı. Dosyayı PDF olarak da gönderebilirsin.")
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func autostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue("TelefondanYazdir")
	return err == nil
}

// setAutostart programı kalıcı bir yere kopyalar ki indirilen dosya silinse de açılışta çalışsın.
func setAutostart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue("TelefondanYazdir"); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dst := filepath.Join(base, "TelefondanYazdir", "TelefondanYazdir.exe")
	if !strings.EqualFold(self, dst) {
		if err := copyFile(self, dst); err != nil {
			return fmt.Errorf("Program kopyalanamadı: %w", err)
		}
	}
	return k.SetStringValue("TelefondanYazdir", `"`+dst+`" --arka`)
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(dst); err == nil && bytes.Equal(old, b) {
		return nil
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err = io.Copy(f, bytes.NewReader(b)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// openFirewall yönetici onayı (UAC) isteyip sadece yerel ağa izin veren bir kural ekler.
func openFirewall(port int) error {
	netsh := filepath.Join(os.Getenv("SystemRoot"), "System32", "netsh.exe")
	const name = "Telefondan Yazdir"
	cmds := []string{fmt.Sprintf(`%s advfirewall firewall delete rule name="%s"`, netsh, name)}
	// Kullanıcı ilk uyarıda "İptal" dediyse Windows engelleme kuralı ekler; engel izni ezer, o yüzden sil.
	if self, err := os.Executable(); err == nil && !strings.ContainsAny(self, `"%&^|<>`) {
		cmds = append(cmds, fmt.Sprintf(`%s advfirewall firewall delete rule name=all dir=in program="%s"`, netsh, self))
	}
	cmds = append(cmds, fmt.Sprintf(`%s advfirewall firewall add rule name="%s" dir=in action=allow protocol=TCP localport=%d remoteip=localsubnet profile=any`, netsh, name, port))
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	args, err := windows.UTF16PtrFromString(`/c "` + strings.Join(cmds, " & ") + `"`)
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, file, args, nil, windows.SW_HIDE); err != nil {
		return errors.New("İzin verilmedi. Çıkan pencerede Evet demen lazım.")
	}
	return nil
}

func openBrowser(url string) {
	u, _ := windows.UTF16PtrFromString(url)
	open, _ := windows.UTF16PtrFromString("open")
	if err := windows.ShellExecute(0, open, u, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		log.Print(err)
	}
}

func fatal(msg string) {
	t, _ := windows.UTF16PtrFromString(msg)
	c, _ := windows.UTF16PtrFromString(appName)
	windows.MessageBox(0, t, c, windows.MB_ICONERROR)
}

func runUI(panel string) {
	systray.Run(func() {
		systray.SetIcon(iconICO)
		systray.SetTooltip(appName)
		open := systray.AddMenuItem("Paneli aç", "")
		quit := systray.AddMenuItem("Çıkış", "")
		go func() {
			for {
				select {
				case <-open.ClickedCh:
					openBrowser(panel)
				case <-quit.ClickedCh:
					systray.Quit()
					return
				}
			}
		}()
	}, func() {})
}
