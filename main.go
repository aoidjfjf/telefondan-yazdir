// Telefondan Yazdır: USB yazıcıyı ev ağındaki telefonlara açan küçük köprü programı.
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"
)

const (
	appName   = "Telefondan Yazdır"
	version   = "0.1.0"
	basePort  = 8631
	maxUpload = 200 << 20
)

//go:embed web/phone.html
var phoneHTML []byte

//go:embed web/pc.html
var pcHTML []byte

//go:embed web/icon.png
var iconPNG []byte

type Config struct {
	Key     string `json:"key"`
	Printer string `json:"printer"`
}

type Printer struct {
	Name    string `json:"name"`
	Default bool   `json:"default"`
	Offline bool   `json:"offline"`
}

type Options struct {
	Copies int
	Mono   bool
	Pages  string
}

type Job struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"` // sirada, basiliyor, tamam, hata
	Error string `json:"error,omitempty"`
	Time  string `json:"time"`

	paths   []string
	dir     string
	opt     Options
	printer string
}

type App struct {
	mu    sync.Mutex
	cfg   Config
	dir   string
	port  int
	jobs  []*Job
	queue chan *Job
	fails map[string]*failInfo
}

type failInfo struct {
	n     int
	until time.Time
}

const keyAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

func randString(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	for i := range b {
		b[i] = keyAlphabet[int(b[i])%len(keyAlphabet)]
	}
	return string(b)
}

func newApp(dir string) (*App, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	a := &App{dir: dir, queue: make(chan *Job, 100), fails: map[string]*failInfo{}}
	if b, err := os.ReadFile(filepath.Join(dir, "ayarlar.json")); err == nil {
		json.Unmarshal(b, &a.cfg)
	}
	if len(a.cfg.Key) < 8 {
		a.cfg.Key = randString(8)
		if err := a.save(); err != nil {
			return nil, err
		}
	}
	os.RemoveAll(filepath.Join(dir, "isler")) // yarım kalan eski dosyalar
	go a.worker()
	return a, nil
}

func (a *App) save() error {
	b, _ := json.MarshalIndent(a.cfg, "", "  ")
	return os.WriteFile(filepath.Join(a.dir, "ayarlar.json"), b, 0o600)
}

// pickPrinter seçili yazıcıyı, o yoksa Windows varsayılanını verir.
func (a *App) pickPrinter() (Printer, error) {
	ps, err := listPrinters()
	if err != nil {
		return Printer{}, err
	}
	a.mu.Lock()
	want := a.cfg.Printer
	a.mu.Unlock()
	if want != "" {
		for _, p := range ps {
			if p.Name == want {
				return p, nil
			}
		}
		return Printer{}, errors.New("Seçili yazıcı bulunamadı: " + want + ". Bilgisayardaki panelden yeniden seç.")
	}
	for _, p := range ps {
		if p.Default {
			return p, nil
		}
	}
	return Printer{}, errors.New("Yazıcı seçilmemiş. Bilgisayardaki panelden yazıcı seç.")
}

func (a *App) setState(j *Job, state, msg string) {
	a.mu.Lock()
	j.State, j.Error = state, msg
	a.mu.Unlock()
}

func (a *App) worker() {
	for j := range a.queue {
		a.setState(j, "basiliyor", "")
		err := a.process(j)
		os.RemoveAll(j.dir)
		if err != nil {
			log.Printf("iş %s hata: %v", j.ID, err)
			a.setState(j, "hata", err.Error())
		} else {
			a.setState(j, "tamam", "")
		}
	}
}

func (a *App) process(j *Job) error {
	for _, p := range j.paths {
		pdf := p
		if strings.ToLower(filepath.Ext(p)) != ".pdf" {
			pdf = p + ".pdf"
			if err := officeToPDF(p, pdf); err != nil {
				return err
			}
		}
		if err := printPDF(a.dir, pdf, j.printer, j.opt); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) enqueue(j *Job) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	select {
	case a.queue <- j:
	default:
		return errors.New("Sırada çok fazla iş var, biraz bekle.")
	}
	a.jobs = append(a.jobs, j)
	if len(a.jobs) > 150 {
		a.jobs = a.jobs[len(a.jobs)-150:]
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func remoteIP(r *http.Request) string {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return h
}

// phoneAuth telefon isteklerinde eşleşme kodunu ister; çok yanlış denemede kısa süre kilitler.
func (a *App) phoneAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := remoteIP(r)
		a.mu.Lock()
		f := a.fails[ip]
		if f != nil && time.Now().Before(f.until) {
			a.mu.Unlock()
			fail(w, 429, "Çok fazla yanlış kod girildi. 1 dakika sonra tekrar dene.")
			return
		}
		ok := subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Kod")), []byte(a.cfg.Key)) == 1
		if ok {
			delete(a.fails, ip)
		} else {
			if f == nil {
				if len(a.fails) > 1000 {
					a.fails = map[string]*failInfo{}
				}
				f = &failInfo{}
				a.fails[ip] = f
			}
			f.n++
			if f.n >= 10 {
				f.n, f.until = 0, time.Now().Add(time.Minute)
			}
		}
		a.mu.Unlock()
		if !ok {
			fail(w, 401, "Eşleşme kodu yanlış.")
			return
		}
		next(w, r)
	}
}

// pcOnly paneli sadece bu bilgisayarın kendi tarayıcısına açar.
func (a *App) pcOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := net.ParseIP(remoteIP(r))
		host, _, _ := net.SplitHostPort(r.Host)
		if ip == nil || !ip.IsLoopback() || (host != "localhost" && host != "127.0.0.1") {
			fail(w, 403, "Bu panel sadece yazıcının bağlı olduğu bilgisayarda açılır.")
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("X-Panel") != "1" {
			fail(w, 403, "İzin yok.")
			return
		}
		next(w, r)
	}
}

var pagesRe = regexp.MustCompile(`^\d{1,4}(-\d{1,4})?(,\d{1,4}(-\d{1,4})?)*$`)

var allowedExt = map[string]bool{
	".pdf": true, ".jpg": true, ".jpeg": true, ".png": true,
	".doc": true, ".docx": true, ".odt": true, ".rtf": true,
}

func (a *App) handlePrint(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, 413, "Dosyalar çok büyük (en fazla 200 MB).")
			return
		}
		fail(w, 400, "Dosya alınamadı, tekrar dene.")
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["dosya"]
	if len(files) == 0 {
		fail(w, 400, "Dosya seçilmedi.")
		return
	}
	opt := Options{Copies: 1, Mono: r.FormValue("renk") == "sb"}
	if n, err := strconv.Atoi(r.FormValue("kopya")); err == nil && n >= 1 && n <= 50 {
		opt.Copies = n
	}
	if p := strings.ReplaceAll(r.FormValue("sayfa"), " ", ""); p != "" {
		if len(p) > 200 || !pagesRe.MatchString(p) {
			fail(w, 400, "Sayfa aralığını 1-3 ya da 2,5 gibi yaz.")
			return
		}
		opt.Pages = p
	}
	printer, err := a.pickPrinter()
	if err != nil {
		fail(w, 409, err.Error())
		return
	}
	j := &Job{ID: randString(12), State: "sirada", Time: time.Now().Format("15:04"), opt: opt, printer: printer.Name}
	j.dir = filepath.Join(a.dir, "isler", j.ID)
	if err := os.MkdirAll(j.dir, 0o700); err != nil {
		fail(w, 500, "Geçici klasör açılamadı: "+err.Error())
		return
	}
	if err := j.addFiles(files); err != nil {
		os.RemoveAll(j.dir)
		fail(w, 400, err.Error())
		return
	}
	if err := a.enqueue(j); err != nil {
		os.RemoveAll(j.dir)
		fail(w, 503, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"id": j.ID})
}

// addFiles dosyaları sabit adlarla kaydeder; peş peşe gelen fotoğrafları tek PDF yapar.
func (j *Job) addFiles(files []*multipart.FileHeader) error {
	var images [][]byte
	flush := func() error {
		if len(images) == 0 {
			return nil
		}
		b, err := imagesToPDF(images)
		if err != nil {
			return err
		}
		images = nil
		p := filepath.Join(j.dir, fmt.Sprintf("%d.pdf", len(j.paths)))
		j.paths = append(j.paths, p)
		return os.WriteFile(p, b, 0o600)
	}
	for _, fh := range files {
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		if !allowedExt[ext] {
			return errors.New("Bu dosya türü desteklenmiyor: " + fh.Filename)
		}
		f, err := fh.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			return err
		}
		if ext == ".jpg" || ext == ".jpeg" || ext == ".png" {
			images = append(images, data)
			continue
		}
		if ext == ".pdf" && !bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")) {
			return errors.New("Bu PDF bozuk görünüyor: " + fh.Filename)
		}
		if err := flush(); err != nil {
			return err
		}
		p := filepath.Join(j.dir, fmt.Sprintf("%d%s", len(j.paths), ext))
		if err := os.WriteFile(p, data, 0o600); err != nil {
			return err
		}
		j.paths = append(j.paths, p)
	}
	j.Name = filepath.Base(files[0].Filename)
	if len(files) > 1 {
		j.Name += fmt.Sprintf(" ve %d dosya daha", len(files)-1)
	}
	return flush()
}

func (a *App) phoneURL() string {
	return fmt.Sprintf("http://%s:%d/", lanIP(), a.port)
}

func lanIP() string {
	// UDP "bağlantısı" paket göndermez, sadece hangi ağ kartının kullanılacağını söyler.
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		defer c.Close()
		if u, ok := c.LocalAddr().(*net.UDPAddr); ok && u.IP.IsPrivate() {
			return u.IP.String()
		}
	}
	addrs, _ := net.InterfaceAddrs()
	for _, ad := range addrs {
		if n, ok := ad.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	return "127.0.0.1"
}

func page(b []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Write(b)
	}
}

func (a *App) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", page(phoneHTML))
	m.HandleFunc("GET /icon.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(iconPNG)
	})
	m.HandleFunc("GET /manifest.json", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{
			"name": appName, "short_name": "Yazdır", "start_url": "/", "display": "standalone",
			"background_color": "#f4f6f5", "theme_color": "#0f5c4d",
			"icons": []map[string]string{{"src": "/icon.png", "sizes": "256x256", "type": "image/png"}},
		})
	})
	m.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "telefondan-yazdir") })

	m.HandleFunc("GET /api/durum", a.phoneAuth(func(w http.ResponseWriter, r *http.Request) {
		p, err := a.pickPrinter()
		if err != nil {
			writeJSON(w, 200, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"printer": p.Name, "offline": p.Offline})
	}))
	m.HandleFunc("POST /api/yazdir", a.phoneAuth(a.handlePrint))
	m.HandleFunc("GET /api/is/{id}", a.phoneAuth(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		for _, j := range a.jobs {
			if j.ID == r.PathValue("id") {
				writeJSON(w, 200, j)
				return
			}
		}
		fail(w, 404, "İş bulunamadı.")
	}))

	m.HandleFunc("GET /pc", a.pcOnly(page(pcHTML)))
	m.HandleFunc("GET /pc/durum", a.pcOnly(func(w http.ResponseWriter, r *http.Request) {
		ps, err := listPrinters()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		if ps == nil {
			ps = []Printer{}
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		recent := []*Job{}
		for i := len(a.jobs) - 1; i >= 0 && len(recent) < 8; i-- {
			recent = append(recent, a.jobs[i])
		}
		writeJSON(w, 200, map[string]any{
			"url": a.phoneURL(), "key": a.cfg.Key, "printers": ps, "selected": a.cfg.Printer,
			"printerError": msg, "jobs": recent, "autostart": autostartEnabled(), "version": version,
		})
	}))
	m.HandleFunc("GET /pc/qr.png", a.pcOnly(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		u := a.phoneURL() + "#" + a.cfg.Key
		a.mu.Unlock()
		b, err := qrcode.Encode(u, qrcode.Medium, 560)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	}))
	post := func(path string, fn func(v string) error) {
		m.HandleFunc("POST "+path, a.pcOnly(func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Value string `json:"value"`
			}
			json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
			if err := fn(in.Value); err != nil {
				fail(w, 400, err.Error())
				return
			}
			writeJSON(w, 200, map[string]bool{"ok": true})
		}))
	}
	post("/pc/yazici", func(v string) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cfg.Printer = v
		return a.save()
	})
	post("/pc/kod", func(string) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cfg.Key = randString(8)
		return a.save()
	})
	post("/pc/otomatik", func(v string) error { return setAutostart(v == "1") })
	post("/pc/guvenlik-duvari", func(string) error { return openFirewall(a.port) })
	post("/pc/test", func(string) error {
		p, err := a.pickPrinter()
		if err != nil {
			return err
		}
		j := &Job{ID: randString(12), Name: "Test sayfası", State: "sirada", Time: time.Now().Format("15:04"), opt: Options{Copies: 1}, printer: p.Name}
		j.dir = filepath.Join(a.dir, "isler", j.ID)
		if err := os.MkdirAll(j.dir, 0o700); err != nil {
			return err
		}
		f := filepath.Join(j.dir, "0.pdf")
		j.paths = []string{f}
		if err := os.WriteFile(f, testPDF(), 0o600); err != nil {
			return err
		}
		return a.enqueue(j)
	})
	return m
}

// listen boş port bulur. Program zaten açıksa already=true döner.
func (a *App) listen() (l net.Listener, already bool, err error) {
	c := http.Client{Timeout: time.Second}
	for p := basePort; p < basePort+5; p++ {
		if r, e := c.Get(fmt.Sprintf("http://127.0.0.1:%d/ping", p)); e == nil {
			b, _ := io.ReadAll(io.LimitReader(r.Body, 64))
			r.Body.Close()
			if string(b) == "telefondan-yazdir" {
				a.port = p
				return nil, true, nil
			}
			continue
		}
		if l, err = net.Listen("tcp4", fmt.Sprintf(":%d", p)); err == nil {
			a.port = p
			return l, false, nil
		}
	}
	return nil, false, err
}

func main() {
	background := len(os.Args) > 1 && os.Args[1] == "--arka"
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "TelefondanYazdir")
	os.MkdirAll(dir, 0o700)
	if f, err := os.Create(filepath.Join(dir, "kayit.log")); err == nil {
		log.SetOutput(f)
	}
	a := &App{}
	l, already, err := a.listen()
	panel := fmt.Sprintf("http://localhost:%d/pc", a.port)
	if already {
		openBrowser(panel)
		return
	}
	if l == nil {
		fatal(fmt.Sprintf("Program ağa bağlanamadı: %v", err))
		return
	}
	port := a.port
	if a, err = newApp(dir); err != nil {
		fatal("Ayar klasörü açılamadı: " + err.Error())
		return
	}
	a.port = port
	srv := &http.Server{Handler: a.routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(l); err != nil {
			log.Print(err)
		}
	}()
	log.Printf("sürüm %s, port %d", version, port)
	if !background {
		openBrowser(panel)
	}
	runUI(panel)
}
