//go:build !windows

package main

// Sadece geliştirme/test içindir: yazdırmak yerine PDF'leri YZ_TEST_CIKTI klasörüne kopyalar.

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

func listPrinters() ([]Printer, error) {
	return []Printer{{Name: "Test Yazıcı", Default: true}, {Name: "Eski Yazıcı", Offline: true}}, nil
}

func printPDF(dir, pdf, printer string, o Options) error {
	b, err := os.ReadFile(pdf)
	if err != nil {
		return err
	}
	log.Printf("yazdır %s %+v", printer, o)
	return os.WriteFile(filepath.Join(os.Getenv("YZ_TEST_CIKTI"), fmt.Sprintf("%d.pdf", time.Now().UnixNano())), b, 0o600)
}

func officeToPDF(in, out string) error { return errors.New("Word dosyası açılamadı.") }
func autostartEnabled() bool           { return false }
func setAutostart(bool) error          { return nil }
func openFirewall(int) error           { return nil }
func openBrowser(string)               {}
func fatal(m string)                   { log.Fatal(m) }
func runUI(string)                     { select {} }
