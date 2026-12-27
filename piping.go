package main

// iPhone sayfasının yolu: ppng.io (Piping Server) dosyayı saklamaz, gönderenle bekleyeni birbirine bağlar.
// Bu bilgisayar gizli bir adreste bekler; sayfa şifreli kutuyu oraya yollar, durumlar da aynı yolla döner.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

const pipeURL = "https://ppng.io"

// Uyku ya da ağ değişiminde ölü bağlantıda beklememek için HTTP/2 ping açık.
var pipeClient = &http.Client{Transport: &http.Transport{
	Proxy:             http.ProxyFromEnvironment,
	ForceAttemptHTTP2: true,
	IdleConnTimeout:   90 * time.Second,
	HTTP2:             &http.HTTP2Config{SendPingTimeout: 30 * time.Second, PingTimeout: 15 * time.Second},
}}

func (r *relay) runPipe() {
	wait := 3 * time.Second
	for r.ctx.Err() == nil {
		box, err := r.pipeGet()
		if r.ctx.Err() != nil {
			return
		}
		if err == errRefresh {
			continue
		}
		if err != nil {
			log.Printf("sayfa yolu: %v", err)
			select {
			case <-r.ctx.Done():
			case <-time.After(wait):
			}
			wait = min(wait*2, 2*time.Minute)
			continue
		}
		wait = 3 * time.Second
		plain, err := unseal(r.secret, "istek", box)
		if err != nil {
			log.Print("sayfa yolu: eksik ya da yabancı veri")
			continue
		}
		n := 0
		go r.app.acceptBox(plain, func(p reply) {
			if idRe.MatchString(p.ID) {
				n++
				r.pipeTell(p, n)
			}
		})
	}
}

var errRefresh = errors.New("tazele")

func (r *relay) pipeGet() ([]byte, error) {
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()
	// Sunucu yeniden başlarsa bekleyen bağlantı sessizce ölü kalabiliyor; iş gelmedikçe iki dakikada bir tazelenir.
	fresh := time.AfterFunc(2*time.Minute, cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", pipeURL+"/"+topic(r.secret, "sayfa"), nil)
	res, err := pipeClient.Do(req)
	if !fresh.Stop() && r.ctx.Err() == nil {
		if err == nil {
			res.Body.Close()
		}
		return nil, errRefresh
	}
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("sunucu %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, maxUpload))
}

// pipeTell sayfa gelip okuyana kadar bekler; kimse gelmezse vazgeçer.
func (r *relay) pipeTell(p reply, n int) {
	b, _ := json.Marshal(p)
	ctx, cancel := context.WithTimeout(r.ctx, 90*time.Second)
	defer cancel()
	url := fmt.Sprintf("%s/%s-%s-%d", pipeURL, topic(r.secret, "sayfa-cevap"), p.ID, n)
	for try := range 3 {
		if try > 0 {
			time.Sleep(2 * time.Second)
		}
		req, _ := http.NewRequestWithContext(ctx, "PUT", url, strings.NewReader(string(seal(r.secret, "cevap", b))))
		req.Header.Set("Content-Type", "application/octet-stream")
		res, err := pipeClient.Do(req)
		if err == nil {
			_, err = io.Copy(io.Discard, res.Body)
			res.Body.Close()
			if err == nil && res.StatusCode == 200 {
				return
			}
			err = fmt.Errorf("sunucu %d %v", res.StatusCode, err)
		}
		if ctx.Err() != nil {
			return
		}
		log.Printf("sayfaya durum bildirilemedi: %v", err)
	}
}
