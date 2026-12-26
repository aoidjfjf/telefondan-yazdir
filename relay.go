package main

// İnternetten yazdırma: telefon ile bu bilgisayar, ntfy.sh üzerinden şifreli kutular alıp verir.
// Aradaki sunucu sadece rastgele görünen bir kanal adı ve AES-256-GCM ile şifrelenmiş veri görür.

import (
	"bufio"
	"bytes"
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
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	relayURL  = "https://ntfy.sh"
	maxChunks = 12
	maxAge    = 4 * time.Hour
)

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
	r := &relay{app: a, ctx: ctx, secret: a.cfg.Secret, since: "3h", parts: map[string][][]byte{}}
	go r.run()
	go r.runPipe()
}

type relay struct {
	app    *App
	ctx    context.Context
	secret string
	since  string
	parts  map[string][][]byte
}

func (r *relay) state(s string) {
	r.app.mu.Lock()
	defer r.app.mu.Unlock()
	if r.ctx.Err() == nil {
		r.app.relayState = s
	}
}

func (r *relay) run() {
	wait := 5 * time.Second
	for r.ctx.Err() == nil {
		start := time.Now()
		err := r.listen()
		if r.ctx.Err() != nil {
			return
		}
		log.Printf("aktarma koptu: %v", err)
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

func (r *relay) listen() error {
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", relayURL+"/"+topic(r.secret, "istek")+"/json?since="+r.since, nil)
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
		var m ntfyMsg
		if json.Unmarshal(sc.Bytes(), &m) != nil || m.Event != "message" {
			continue
		}
		if m.Attachment != nil {
			if err := r.chunk(m.Attachment.Name, m.Attachment.URL); err != nil {
				log.Printf("parça alınamadı: %v", err)
			}
			dog.Reset(2 * time.Minute)
		}
		r.since = m.ID
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return io.EOF
}

var chunkRe = regexp.MustCompile(`^([a-z0-9]{8,32})-(\d{1,2})-(\d{1,2})\.bin$`)

func (r *relay) chunk(name, url string) error {
	m := chunkRe.FindStringSubmatch(name)
	if m == nil || !strings.HasPrefix(url, relayURL+"/file/") {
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
		ps = make([][]byte, n)
		r.parts[id] = ps
	}
	if len(ps) != n {
		return errors.New("parça sayısı uyuşmuyor")
	}
	ps[i] = b
	for _, p := range ps {
		if p == nil {
			return nil
		}
	}
	delete(r.parts, id)
	plain, err := unseal(r.secret, "istek", bytes.Join(ps, nil))
	if err != nil {
		return errors.New("şifre çözülemedi")
	}
	go r.app.acceptBox(plain, r.tell)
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
		req, _ := http.NewRequestWithContext(ctx, "POST", relayURL+"/"+topic(r.secret, "cevap"), strings.NewReader(body))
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
