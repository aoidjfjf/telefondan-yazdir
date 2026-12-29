package main

// İnternetten yazdırma: telefon ile bu bilgisayar, kendi sunucumuz (sunucu/) üzerinden şifreli kutular alıp verir.
// O kapalıysa yedek yol olan ntfy.sh kullanılır; bilgisayar ikisini birden dinler.
// Aradaki sunucu sadece rastgele görünen bir kanal adı ve AES-256-GCM ile şifrelenmiş veri görür.

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	relayURL  = "https://ntfy.sh"
	maxChunks = 40
	maxAge    = 4 * time.Hour
)

// ownURL kendi sunucumuz; testte YZ_SUNUCU ile değişir.
var ownURL = cmp.Or(os.Getenv("YZ_SUNUCU"), "https://yazdir.ovelioapp.com")

func derive(secret, what string) []byte {
	s := sha256.Sum256([]byte("telefondan-yazdir|" + what + "|" + secret))
	return s[:]
}

func topic(secret, what string) string { return "yz" + hex.EncodeToString(derive(secret, what))[:40] }

func gcm(secret string) cipher.AEAD {
	b, _ := aes.NewCipher(derive(secret, "sifre"))
	g, _ := cipher.NewGCM(b)
	return g
}

func seal(secret, kind string, plain []byte) []byte {
	g := gcm(secret)
	nonce := make([]byte, g.NonceSize())
	rand.Read(nonce)
	return g.Seal(nonce, nonce, plain, []byte(kind))
}

func unseal(secret, kind string, box []byte) ([]byte, error) {
	g := gcm(secret)
	if len(box) < g.NonceSize() {
		return nil, errors.New("kısa kutu")
	}
	return g.Open(nil, box[:g.NonceSize()], box[g.NonceSize():], []byte(kind))
}

type reply struct {
	ID    string `json:"id"`
	State string `json:"durum"` // alindi, tamam, hata
	Error string `json:"hata,omitempty"`
}

// acceptBox çözülmüş işi alır ve durumunu bildirir; tamam ya da hata olunca döner.
func (a *App) acceptBox(plain []byte, tell func(reply)) {
	h, data, err := parseHeader(plain)
	if err != nil {
		tell(reply{h.ID, "hata", err.Error()})
		return
	}
	if d := time.Since(time.UnixMilli(h.Time)); d > maxAge || d < -maxAge {
		tell(reply{h.ID, "hata", "İş çok eski ya da telefonla bilgisayarın saati farklı."})
		return
	}
	j, err := a.submit(h, data)
	if errors.Is(err, errDuplicate) {
		return
	}
	if err != nil {
		tell(reply{h.ID, "hata", err.Error()})
		return
	}
	a.mu.Lock()
	for id, t := range a.cfg.Seen {
		if time.Since(time.Unix(t, 0)) > 6*maxAge {
			delete(a.cfg.Seen, id)
		}
	}
	a.cfg.Seen[h.ID] = time.Now().Unix()
	a.save()
	a.mu.Unlock()
	tell(reply{h.ID, "alindi", ""})
	<-j.done
	a.mu.Lock()
	r := reply{h.ID, j.State, j.Error}
	a.mu.Unlock()
	tell(r)
}

// handleBox aynı şifreli kutuyu ev ağından doğrudan alır.
func (a *App) handleBox(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	secret := a.cfg.Secret
	a.mu.Unlock()
	box, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUpload))
	if err != nil {
		w.WriteHeader(413)
		return
	}
	plain, err := unseal(secret, "istek", box)
	if err != nil {
		w.WriteHeader(403)
		return
	}
	f, _ := w.(http.Flusher)
	a.acceptBox(plain, func(p reply) {
		b, _ := json.Marshal(p)
		fmt.Fprintln(w, base64.StdEncoding.EncodeToString(seal(secret, "cevap", b)))
		if f != nil {
			f.Flush()
		}
	})
}

// startRelay a.mu kilitliyken çağrılır.
func (a *App) startRelay() {
	if a.relayStop != nil {
		a.relayStop()
		a.relayStop = nil
	}
	if a.cfg.Offline {
		a.relayState = "kapali"
		return
	}
	a.relayState = "baglaniyor"
	ctx, cancel := context.WithCancel(context.Background())
	a.relayStop = cancel
	st := map[string]string{}
	for _, u := range []string{ownURL, relayURL} {
		r := &relay{app: a, ctx: ctx, secret: a.cfg.Secret, base: u, since: "3h", parts: map[string]*parts{}, states: st}
		if u == ownURL {
			go r.run(r.listenOwn)
		} else {
			go r.run(r.listen)
			go r.runPipe()
		}
	}
}

type relay struct {
	app    *App
	ctx    context.Context
	secret string
	base   string
	since  string
	parts  map[string]*parts
	states map[string]string // yol başına durum; app.mu korur
	ws     *wsConn
}

type parts struct {
	data [][]byte
	ids  []string
}

func (r *relay) state(s string) {
	r.app.mu.Lock()
	defer r.app.mu.Unlock()
	if r.ctx.Err() != nil {
		return
	}
	// Yollardan biri bağlıysa dışarıdan yazdırılabilir.
	r.states[r.base] = s
	r.app.relayState = s
	for _, v := range r.states {
		if v == "bagli" {
			r.app.relayState = v
		}
	}
}

func (r *relay) run(listen func() error) {
	wait := 5 * time.Second
	for r.ctx.Err() == nil {
		start := time.Now()
		err := listen()
		if r.ctx.Err() != nil {
			return
		}
		log.Printf("aktarma koptu (%s): %v", r.base, err)
		r.state("kopuk")
		if time.Since(start) > time.Minute {
			wait = 5 * time.Second
		}
		select {
		case <-r.ctx.Done():
		case <-time.After(wait):
		}
		wait = min(wait*2, 2*time.Minute)
	}
}

type ntfyMsg struct {
	ID         string `json:"id"`
	Event      string `json:"event"`
	Attachment *struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"attachment"`
}

// listenOwn kendi sunucumuzda WebSocket ile bekler; boşta sunucu uyur, haber anında gelir.
func (r *relay) listenOwn() error {
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()
	dog := time.AfterFunc(30*time.Second, cancel)
	defer dog.Stop()
	c, err := wsDial(ctx, r.base+"/"+topic(r.secret, "istek")+"/ws?since="+r.since)
	if err != nil {
		return err
	}
	defer c.close()
	context.AfterFunc(ctx, c.close)
	r.app.mu.Lock()
	r.ws = c
	r.app.mu.Unlock()
	alive := func() { dog.Reset(100 * time.Second) }
	alive()
	go func() {
		t := time.NewTicker(40 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				c.send(9, nil)
			}
		}
	}()
	r.state("bagli")
	for {
		b, err := c.read(alive)
		if err != nil {
			return err
		}
		dog.Stop() // indirme uzun sürebilir
		r.message(b)
		alive()
	}
}

func (r *relay) message(b []byte) {
	var m ntfyMsg
	if json.Unmarshal(b, &m) != nil || m.Event != "message" {
		return
	}
	if m.Attachment != nil {
		if err := r.chunk(m.ID, m.Attachment.Name, m.Attachment.URL); err != nil {
			log.Printf("parça alınamadı: %v", err)
		}
	}
	r.since = m.ID
}

// drop alınan parçaları sunucudan hemen sildirir (yalnız kendi sunucumuz bilir).
func (r *relay) drop(ids ...string) {
	r.app.mu.Lock()
	c := r.ws
	r.app.mu.Unlock()
	if c != nil {
		c.send(1, []byte("sil "+strings.Join(ids, " ")))
	}
}

func (r *relay) listen() error {
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", r.base+"/"+topic(r.secret, "istek")+"/json?since="+r.since, nil)
	// Sunucu 45 saniyede bir canlılık satırı yollar; 2 dakika sessizlik kopukluk demektir (uyku sonrası gibi).
	dog := time.AfterFunc(2*time.Minute, cancel)
	defer dog.Stop()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("sunucu %d", res.StatusCode)
	}
	r.state("bagli")
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		dog.Reset(2 * time.Minute)
		r.message(sc.Bytes())
		dog.Reset(2 * time.Minute)
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return io.EOF
}

var chunkRe = regexp.MustCompile(`^([a-z0-9]{8,32})-(\d{1,2})-(\d{1,2})\.bin$`)

func (r *relay) chunk(msg, name, url string) error {
	m := chunkRe.FindStringSubmatch(name)
	if m == nil || !strings.HasPrefix(url, r.base+"/") || !strings.Contains(url, "/file/") {
		return errors.New("beklenmeyen dosya")
	}
	id := m[1]
	i, _ := strconv.Atoi(m[2])
	n, _ := strconv.Atoi(m[3])
	if n < 1 || n > maxChunks || i >= n {
		return errors.New("hatalı parça sayısı")
	}
	r.app.mu.Lock()
	_, seen := r.app.cfg.Seen[id]
	var known *reply
	for _, j := range r.app.jobs {
		if j.ID == id {
			known = &reply{id, j.State, j.Error}
		}
	}
	r.app.mu.Unlock()
	if seen || known != nil { // ev ağından zaten gelmiş olabilir
		if known != nil && i == 0 {
			if known.State != "hata" {
				known.State = "tamam"
			}
			r.tell(*known)
		}
		r.drop(msg)
		return nil
	}
	b, err := r.download(url)
	if err != nil {
		return err
	}
	ps := r.parts[id]
	if ps == nil {
		if len(r.parts) > 20 {
			clear(r.parts)
		}
		ps = &parts{data: make([][]byte, n)}
		r.parts[id] = ps
	}
	if len(ps.data) != n {
		return errors.New("parça sayısı uyuşmuyor")
	}
	ps.data[i] = b
	ps.ids = append(ps.ids, msg)
	for _, p := range ps.data {
		if p == nil {
			return nil
		}
	}
	delete(r.parts, id)
	plain, err := unseal(r.secret, "istek", bytes.Join(ps.data, nil))
	if err != nil {
		return errors.New("şifre çözülemedi")
	}
	dropped := false
	go r.app.acceptBox(plain, func(p reply) { // iş sıraya girince parçalar silinir
		if !dropped {
			dropped = true
			r.drop(ps.ids...)
		}
		r.tell(p)
	})
	return nil
}

func (r *relay) download(url string) ([]byte, error) {
	var last error
	for try := range 3 {
		if try > 0 {
			time.Sleep(3 * time.Second)
		}
		ctx, cancel := context.WithTimeout(r.ctx, 90*time.Second)
		req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			var b []byte
			b, err = io.ReadAll(io.LimitReader(res.Body, 4<<20))
			res.Body.Close()
			if err == nil && res.StatusCode != 200 {
				err = fmt.Errorf("sunucu %d", res.StatusCode)
			}
			if err == nil {
				cancel()
				return b, nil
			}
		}
		cancel()
		last = err
	}
	return nil, last
}

func (r *relay) tell(p reply) {
	b, _ := json.Marshal(p)
	body := base64.StdEncoding.EncodeToString(seal(r.secret, "cevap", b))
	for try := range 3 {
		if try > 0 {
			time.Sleep(4 * time.Second)
		}
		ctx, cancel := context.WithTimeout(r.ctx, 20*time.Second)
		req, _ := http.NewRequestWithContext(ctx, "POST", r.base+"/"+topic(r.secret, "cevap"), strings.NewReader(body))
		req.Header.Set("X-Firebase", "no")
		res, err := http.DefaultClient.Do(req)
		cancel()
		if err == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				return
			}
			err = fmt.Errorf("sunucu %d", res.StatusCode)
		}
		log.Printf("durum bildirilemedi: %v", err)
	}
}
