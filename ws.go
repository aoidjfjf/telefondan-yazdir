package main

// Kendi sunucumuzdan haber bekleyen küçük WebSocket istemcisi: metin alır, metin ve ping yollar.

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
)

const wsMax = 1 << 16

// WebSocket yükseltmesi HTTP/1.1 ister.
var wsClient = &http.Client{Transport: &http.Transport{
	Proxy:        http.ProxyFromEnvironment,
	TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{},
}}

type wsConn struct {
	rw io.ReadWriteCloser
	br *bufio.Reader
	mu sync.Mutex
}

func wsDial(ctx context.Context, url string) (*wsConn, error) {
	b := make([]byte, 16)
	rand.Read(b)
	key := base64.StdEncoding.EncodeToString(b)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", key)
	res, err := wsClient.Do(req)
	if err != nil {
		return nil, err
	}
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	rw, ok := res.Body.(io.ReadWriteCloser)
	if res.StatusCode != 101 || !ok || res.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(sum[:]) {
		res.Body.Close()
		return nil, fmt.Errorf("sunucu %d", res.StatusCode)
	}
	return &wsConn{rw: rw, br: bufio.NewReader(rw)}, nil
}

func (c *wsConn) close() { c.rw.Close() }

// send istemci çerçevesi yazar (op: 1 metin, 8 kapat, 9 ping, 10 pong).
func (c *wsConn) send(op byte, p []byte) error {
	if len(p) > 65535 {
		return errors.New("uzun mesaj")
	}
	f := []byte{0x80 | op}
	if len(p) < 126 {
		f = append(f, 0x80|byte(len(p)))
	} else {
		f = binary.BigEndian.AppendUint16(append(f, 0x80|126), uint16(len(p)))
	}
	var mask [4]byte
	rand.Read(mask[:])
	f = append(f, mask[:]...)
	for i, b := range p {
		f = append(f, b^mask[i&3])
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := c.rw.Write(f)
	return err
}

// read bir sonraki metni döner; ping ve pong gelince alive çağrılır.
func (c *wsConn) read(alive func()) ([]byte, error) {
	var msg []byte
	for {
		var h [2]byte
		if _, err := io.ReadFull(c.br, h[:]); err != nil {
			return nil, err
		}
		n := uint64(h[1] & 127)
		switch n {
		case 126:
			var l [2]byte
			if _, err := io.ReadFull(c.br, l[:]); err != nil {
				return nil, err
			}
			n = uint64(binary.BigEndian.Uint16(l[:]))
		case 127:
			var l [8]byte
			if _, err := io.ReadFull(c.br, l[:]); err != nil {
				return nil, err
			}
			n = binary.BigEndian.Uint64(l[:])
		}
		if h[1]&128 != 0 || n > wsMax || len(msg)+int(n) > wsMax {
			return nil, errors.New("beklenmeyen çerçeve")
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(c.br, p); err != nil {
			return nil, err
		}
		alive()
		switch h[0] & 15 {
		case 0, 1, 2:
			msg = append(msg, p...)
			if h[0]&128 != 0 {
				return msg, nil
			}
		case 8:
			c.send(8, p)
			return nil, io.EOF
		case 9:
			if err := c.send(10, p); err != nil {
				return nil, err
			}
		}
	}
}
