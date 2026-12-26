package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
)

const (
	a4W, a4H = 595.28, 841.89
	margin   = 20.0 // yaklaşık 7 mm; çoğu yazıcı kenara kadar basamaz
)

type pdfBuf struct {
	bytes.Buffer
	offs []int
}

func (p *pdfBuf) obj(n int, body string, stream []byte) {
	for len(p.offs) <= n {
		p.offs = append(p.offs, 0)
	}
	p.offs[n] = p.Len()
	fmt.Fprintf(p, "%d 0 obj\n%s\n", n, body)
	if stream != nil {
		p.WriteString("stream\n")
		p.Write(stream)
		p.WriteString("\nendstream\n")
	}
	p.WriteString("endobj\n")
}

func (p *pdfBuf) finish() []byte {
	x := p.Len()
	fmt.Fprintf(p, "xref\n0 %d\n0000000000 65535 f \n", len(p.offs))
	for _, o := range p.offs[1:] {
		fmt.Fprintf(p, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(p, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(p.offs), x)
	return p.Bytes()
}

// imagesToPDF her fotoğrafı bir A4 sayfasına ortalar; yatay olanları sayfayı doldursun diye döndürür.
func imagesToPDF(imgs [][]byte) ([]byte, error) {
	p := &pdfBuf{}
	p.WriteString("%PDF-1.4\n")
	kids := ""
	for i := range imgs {
		kids += fmt.Sprintf("%d 0 R ", 3+i*3)
	}
	p.obj(1, "<< /Type /Catalog /Pages 2 0 R >>", nil)
	p.obj(2, fmt.Sprintf("<< /Type /Pages /Kids [ %s] /Count %d >>", kids, len(imgs)), nil)
	for i, data := range imgs {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, errors.New("Fotoğraf okunamadı, başka bir dosya dene.")
		}
		if cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > 120_000_000 {
			return nil, errors.New("Fotoğrafın boyutu çok büyük.")
		}
		if format != "jpeg" || (cfg.ColorModel != color.YCbCrModel && cfg.ColorModel != color.GrayModel) {
			if data, err = toJPEG(data); err != nil {
				return nil, errors.New("Fotoğraf okunamadı, başka bir dosya dene.")
			}
			cfg.ColorModel = color.YCbCrModel
		}
		cs := "/DeviceRGB"
		if cfg.ColorModel == color.GrayModel {
			cs = "/DeviceGray"
		}
		w, h := float64(cfg.Width), float64(cfg.Height)
		boxW, boxH := a4W-2*margin, a4H-2*margin
		var cm string
		if w > h {
			s := min(boxW/h, boxH/w)
			dw, dh := h*s, w*s // döndürülmüş boyut
			cm = fmt.Sprintf("0 %.3f %.3f 0 %.3f %.3f cm", dh, -dw, (a4W+dw)/2, (a4H-dh)/2)
		} else {
			s := min(boxW/w, boxH/h)
			cm = fmt.Sprintf("%.3f 0 0 %.3f %.3f %.3f cm", w*s, h*s, (a4W-w*s)/2, (a4H-h*s)/2)
		}
		n := 3 + i*3
		p.obj(n, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /XObject << /I %d 0 R >> >> /Contents %d 0 R >>", a4W, a4H, n+2, n+1), nil)
		c := []byte("q " + cm + " /I Do Q")
		p.obj(n+1, fmt.Sprintf("<< /Length %d >>", len(c)), c)
		p.obj(n+2, fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace %s /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>", cfg.Width, cfg.Height, cs, len(data)), data)
	}
	return p.finish(), nil
}

func toJPEG(data []byte) ([]byte, error) {
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	dst := image.NewRGBA(im.Bounds())
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), im, im.Bounds().Min, draw.Over)
	var b bytes.Buffer
	err = jpeg.Encode(&b, dst, &jpeg.Options{Quality: 92})
	return b.Bytes(), err
}

func testPDF() []byte {
	p := &pdfBuf{}
	p.WriteString("%PDF-1.4\n")
	p.obj(1, "<< /Type /Catalog /Pages 2 0 R >>", nil)
	p.obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", nil)
	p.obj(3, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /Font << /F 5 0 R >> >> /Contents 4 0 R >>", a4W, a4H), nil)
	c := []byte("BT /F 28 Tf 60 740 Td (Test tamam!) Tj /F 14 Tf 0 -34 Td (Bu sayfa ciktiysa telefondan yazdirabilirsin.) Tj ET " +
		"0.06 0.36 0.30 rg 60 640 90 40 re f 0.85 0.25 0.2 rg 160 640 90 40 re f 0.15 0.35 0.8 rg 260 640 90 40 re f")
	p.obj(4, fmt.Sprintf("<< /Length %d >>", len(c)), c)
	p.obj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>", nil)
	return p.finish()
}
