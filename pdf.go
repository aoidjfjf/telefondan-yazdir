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

const a4W, a4H = 595.28, 841.89

// paper yazdırma motorunun bildiği kâğıtlardan biri; ölçüler milimetre.
type paper struct {
	name string
	w, h float64
}

func paperOf(name string) paper {
	switch name {
	case "A3":
		return paper{"A3", 297, 420}
	case "A5":
		return paper{"A5", 148, 210}
	case "A6":
		return paper{"A6", 105, 148}
	case "Letter":
		return paper{"letter", 215.9, 279.4}
	}
	return paper{"A4", 210, 297}
}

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

type placement struct {
	Size int     `json:"boyut"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
	data []byte
}

type pageSpec struct {
	landscape bool
	images    []placement
}

// buildPDF telefonda dizilen sayfaları birebir ölçüde PDF yapar. Yatay sayfa, dik kağıda döndürülerek yazılır.
func buildPDF(pages []pageSpec, kg paper) ([]byte, error) {
	const pt = 72 / 25.4
	pw, ph := kg.w*pt, kg.h*pt
	p := &pdfBuf{}
	p.WriteString("%PDF-1.4\n")
	n, kids := 3, ""
	for _, pg := range pages {
		kids += fmt.Sprintf("%d 0 R ", n)
		n += 2 + len(pg.images)
	}
	p.obj(1, "<< /Type /Catalog /Pages 2 0 R >>", nil)
	p.obj(2, fmt.Sprintf("<< /Type /Pages /Kids [ %s] /Count %d >>", kids, len(pages)), nil)
	n = 3
	for _, pg := range pages {
		c, res, height := "", "", ph
		if pg.landscape {
			c, height = fmt.Sprintf("0 1 -1 0 %.2f 0 cm\n", pw), pw
		}
		for i, im := range pg.images {
			if !(im.W > 0 && im.H > 0 && im.W < 5000 && im.H < 5000 && im.X > -5000 && im.X < 5000 && im.Y > -5000 && im.Y < 5000) {
				return nil, errors.New("Fotoğrafın boyutu hatalı.")
			}
			cfg, format, err := image.DecodeConfig(bytes.NewReader(im.data))
			if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > 120_000_000 {
				return nil, errors.New("Fotoğraf okunamadı, başka bir dosya dene.")
			}
			data := im.data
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
			c += fmt.Sprintf("q %.3f 0 0 %.3f %.3f %.3f cm /I%d Do Q\n", im.W*pt, im.H*pt, im.X*pt, height-(im.Y+im.H)*pt, i)
			res += fmt.Sprintf("/I%d %d 0 R ", i, n+2+i)
			p.obj(n+2+i, fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace %s /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>", cfg.Width, cfg.Height, cs, len(data)), data)
		}
		p.obj(n, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /XObject << %s>> >> /Contents %d 0 R >>", pw, ph, res, n+1), nil)
		p.obj(n+1, fmt.Sprintf("<< /Length %d >>", len(c)), []byte(c))
		n += 2 + len(pg.images)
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
