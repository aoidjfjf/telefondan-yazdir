// Telefondan Yazdır: USB yazıcıyı ev ağındaki telefonlara açan küçük köprü programı.
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"
)

const (
	appName   = "Telefondan Yazdır"
	version   = "1.0.0"
	basePort  = 8631
	maxUpload = 200 << 20
)

//go:embed web/phone.html
var phoneHTML []byte

//go:embed web/pc.html
var pcHTML []byte

//go:embed web/icon.png
var iconPNG []byte

//go:embed web/lib
var libFS embed.FS

type Config struct {
	Key     string           `json:"key"`    // ev ağındaki tarayıcı için
	Secret  string           `json:"secret"` // uygulamanın şifreleme anahtarı buradan türetilir
	Printer string           `json:"printer"`
	Offline bool             `json:"offline"` // internetten yazdırma kapalı
	Seen    map[string]int64 `json:"seen"`    // basılmış işler; aynı iş iki kez basılmasın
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
	Duplex bool
	Paper  paper
	Exact  bool // sayfayı ölçeklemeden, verilen santimlerle bas
}

type part struct {
	path string
	opt  Options
}

type Job struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"` // sirada, basiliyor, tamam, hata
	Error string `json:"error,omitempty"`
	Time  string `json:"time"`

	parts   []part
	dir     string
	printer string
	done    chan struct{}
}

type App struct {
	mu    sync.Mutex
	cfg   Config
	dir   string
	port  int
	jobs  []*Job
	queue chan *Job
	fails map[string]*failInfo

	relayStop  func()
	relayState string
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
	if a.cfg.Seen == nil {
		a.cfg.Seen = map[string]int64{}
	}
	if len(a.cfg.Key) < 8 || len(a.cfg.Secret) < 26 {
		a.cfg.Key, a.cfg.Secret = randString(8), randString(26)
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
		close(j.done)
	}
}

func (a *App) process(j *Job) error {
	for _, p := range j.parts {
		pdf := p.path
		if filepath.Ext(pdf) != ".pdf" {
			pdf += ".pdf"
			if err := officeToPDF(p.path, pdf); err != nil {
				return err
			}
		}
		if err := printPDF(a.dir, pdf, j.printer, p.opt); err != nil {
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

var rawExt = map[string]bool{".pdf": true, ".doc": true, ".docx": true, ".odt": true, ".rtf": true}

// jobHeader telefondan gelen işin başlığıdır. Paket: 4 bayt uzunluk + bu JSON + dosyalar peş peşe.
type jobHeader struct {
	ID     string `json:"id"`
	Time   int64  `json:"zaman"`
	Name   string `json:"ad"`
	Copies int    `json:"kopya"`
	Mono   bool   `json:"sb"`
	Duplex bool   `json:"cift"`
	Paper  string `json:"kagit"`
	Parts  []struct {
		// ham: dosyanın kendisi
		Name  string `json:"ad"`
		Size  int    `json:"boyut"`
		Pages string `json:"sayfa"`
		Same  int    `json:"ayni"` // 0 değilse: daha önce gelen kaçıncı ham dosya
		// düzenlenmiş A4 sayfası; ölçüler milimetre, sol üstten
		Landscape bool        `json:"yatay"`
		Images    []placement `json:"resimler"`
	} `json:"parcalar"`
}

var idRe = regexp.MustCompile(`^[a-z0-9]{8,32}$`)

func parseHeader(b []byte) (h jobHeader, data []byte, err error) {
	bad := errors.New("Dosya eksik ya da bozuk geldi, tekrar gönder.")
	if len(b) < 4 {
		return h, nil, bad
	}
	n := binary.BigEndian.Uint32(b)
	if n > 1<<20 || int(n) > len(b)-4 {
		return h, nil, bad
	}
	if json.Unmarshal(b[4:4+n], &h) != nil || !idRe.MatchString(h.ID) || len(h.Parts) == 0 || len(h.Parts) > 500 {
		return h, nil, bad
	}
	return h, b[4+n:], nil
}

// submit işi doğrular, diske yazar ve sıraya koyar. Aynı kimlikle ikinci kez gelen iş yeniden basılmaz.
func (a *App) submit(h jobHeader, data []byte) (*Job, error) {
	a.mu.Lock()
	for _, j := range a.jobs {
		if j.ID == h.ID {
			a.mu.Unlock()
			return j, nil
		}
	}
	_, seen := a.cfg.Seen[h.ID]
	a.mu.Unlock()
	if seen {
		return nil, errDuplicate
	}
	printer, err := a.pickPrinter()
	if err != nil {
		return nil, err
	}
	name := []rune(h.Name)
	if len(name) > 80 {
		name = name[:80]
	}
	j := a.newJob(h.ID, string(name), printer.Name)
	if err := os.MkdirAll(j.dir, 0o700); err != nil {
		return nil, fmt.Errorf("Geçici klasör açılamadı: %w", err)
	}
	if err := j.addParts(h, data); err != nil {
		os.RemoveAll(j.dir)
		return nil, err
	}
	if err := a.enqueue(j); err != nil {
		os.RemoveAll(j.dir)
		return nil, err
	}
	return j, nil
}

var errDuplicate = errors.New("Bu iş daha önce alınmış.")

func (a *App) newJob(id, name, printer string) *Job {
	return &Job{ID: id, Name: name, State: "sirada", Time: time.Now().Format("15:04"), printer: printer,
		dir: filepath.Join(a.dir, "isler", id), done: make(chan struct{})}
}

func (j *Job) addParts(h jobHeader, data []byte) error {
	short := errors.New("Dosya eksik geldi, tekrar gönder.")
	take := func(n int) ([]byte, error) {
		if n <= 0 || n > len(data) {
			return nil, short
		}
		b := data[:n]
		data = data[n:]
		return b, nil
	}
	base := Options{Copies: min(max(h.Copies, 1), 50), Mono: h.Mono, Duplex: h.Duplex, Paper: paperOf(h.Paper)}
	write := func(ext string, b []byte, opt Options) error {
		p := filepath.Join(j.dir, fmt.Sprintf("%d%s", len(j.parts), ext))
		j.parts = append(j.parts, part{p, opt})
		return os.WriteFile(p, b, 0o600)
	}
	var pages []pageSpec
	var raws []string
	flush := func() error {
		if len(pages) == 0 {
			return nil
		}
		b, err := buildPDF(pages, base.Paper)
		if err != nil {
			return err
		}
		pages = nil
		opt := base
		opt.Exact = true
		return write(".pdf", b, opt)
	}
	for _, p := range h.Parts {
		if len(p.Images) > 0 {
			sp := pageSpec{landscape: p.Landscape}
			for _, im := range p.Images {
				b, err := take(im.Size)
				if err != nil {
					return err
				}
				im.data = b
				sp.images = append(sp.images, im)
			}
			pages = append(pages, sp)
			continue
		}
		if err := flush(); err != nil {
			return err
		}
		ext := strings.ToLower(filepath.Ext(p.Name))
		if !rawExt[ext] {
			return errors.New("Bu dosya türü desteklenmiyor: " + p.Name)
		}
		var b []byte
		if p.Same == 0 {
			var err error
			if b, err = take(p.Size); err != nil {
				return err
			}
		} else if p.Same < 0 || p.Same > len(raws) || filepath.Ext(raws[p.Same-1]) != ext {
			return short
		}
		if p.Same == 0 && ext == ".pdf" && !bytes.Contains(b[:min(len(b), 1024)], []byte("%PDF-")) {
			return errors.New("Bu PDF bozuk görünüyor: " + p.Name)
		}
		opt := base
		if p.Pages != "" {
			if len(p.Pages) > 4000 || !pagesRe.MatchString(p.Pages) {
				return errors.New("Sayfa aralığı anlaşılmadı.")
			}
			opt.Pages = p.Pages
		}
		if p.Same > 0 {
			j.parts = append(j.parts, part{raws[p.Same-1], opt})
			continue
		}
		if err := write(ext, b, opt); err != nil {
			return err
		}
		raws = append(raws, j.parts[len(j.parts)-1].path)
	}
	return flush()
}

func (a *App) handlePrint(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUpload))
	if err != nil {
		fail(w, 413, "Dosya alınamadı ya da çok büyük (en fazla 200 MB).")
		return
	}
	h, data, err := parseHeader(b)
	if err == nil {
		_, err = a.submit(h, data)
	}
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"id": h.ID})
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
	m.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, pingText) })
	sub, _ := fs.Sub(libFS, "web")
	files := http.FileServerFS(sub)
	m.HandleFunc("GET /lib/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".mjs") || strings.HasSuffix(r.URL.Path, ".js") {
			w.Header().Set("Content-Type", "text/javascript") // Windows kayıt defteri bazen yanlış tür verir
		}
		w.Header().Set("Cache-Control", "max-age=86400")
		files.ServeHTTP(w, r)
	})
	m.HandleFunc("POST /api/kutu", a.handleBox)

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
			"internet": !a.cfg.Offline, "relay": a.relayState,
		})
	}))
	m.HandleFunc("GET /pc/qr.png", a.pcOnly(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		u := a.phoneURL() + "#" + a.cfg.Key + "." + a.cfg.Secret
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
		a.cfg.Key, a.cfg.Secret = randString(8), randString(26)
		a.startRelay()
		return a.save()
	})
	post("/pc/internet", func(v string) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cfg.Offline = v != "1"
		a.startRelay()
		return a.save()
	})
	post("/pc/otomatik", func(v string) error { return setAutostart(v == "1") })
	post("/pc/guvenlik-duvari", func(string) error { return openFirewall(a.port) })
	post("/pc/test", func(string) error {
		p, err := a.pickPrinter()
		if err != nil {
			return err
		}
		j := a.newJob(randString(12), "Test sayfası", p.Name)
		if err := os.MkdirAll(j.dir, 0o700); err != nil {
			return err
		}
		f := filepath.Join(j.dir, "0.pdf")
		j.parts = []part{{f, Options{Copies: 1, Paper: paperOf("")}}}
		if err := os.WriteFile(f, testPDF(), 0o600); err != nil {
			return err
		}
		return a.enqueue(j)
	})
	return m
}

const pingText = "telefondan-yazdir " + version

// listen boş port bulur. Program zaten açıksa already o sürümün ping yazısıdır.
func (a *App) listen() (l net.Listener, already string, err error) {
	c := http.Client{Timeout: time.Second}
	for p := basePort; p < basePort+5; p++ {
		if r, e := c.Get(fmt.Sprintf("http://127.0.0.1:%d/ping", p)); e == nil {
			b, _ := io.ReadAll(io.LimitReader(r.Body, 64))
			r.Body.Close()
			if strings.HasPrefix(string(b), "telefondan-yazdir") {
				a.port = p
				return nil, string(b), nil
			}
			continue
		}
		if l, err = net.Listen("tcp4", fmt.Sprintf(":%d", p)); err == nil {
			a.port = p
			return l, "", nil
		}
	}
	return nil, "", err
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
	if already != "" {
		if already != pingText {
			fatal("Programın başka bir sürümü zaten açık.\n\nSaatin yanındaki yeşil yazıcı simgesine sağ tıkla, Çıkış de, sonra bunu tekrar aç.")
			return
		}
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
	if autostartEnabled() {
		if err := setAutostart(true); err != nil { // açılışta da yeni sürüm başlasın
			log.Print(err)
		}
	}
	a.mu.Lock()
	a.startRelay()
	a.mu.Unlock()
	log.Printf("sürüm %s, port %d", version, port)
	if !background {
		openBrowser(panel)
	}
	runUI(panel)
}
