package io.github.aoidjfjf.yazdir;

import java.io.BufferedOutputStream;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** WiFi'lı yazıcıya bilgisayarsız, IPP ile basar. Android'e bağlı değildir. */
final class Ipp {
    /** Sayfanın piksellerini satır satır verir (RGB). */
    interface Sayfa { void satir(int y, byte[] rgb); }
    interface Acici { Sayfa ac(byte[] jpeg, int en, int boy) throws IOException; }
    interface Dinle { void olay(String tur, String mesaj); }

    static final class Hata extends IOException { Hata(String m) { super(m); } }

    static final class Is {
        String ad = "Yazdır";
        byte[] pdf;                                  // düzenlenmemiş belge; yazıcı PDF biliyorsa aynen gider
        List<byte[]> sayfalar = new ArrayList<>();   // her biri tam A4 JPEG
        int kopya = 1;
        boolean sb, cift, kenarsiz;
        double en = 210, boy = 297;                  // milimetre
        String medya = "", tur = "";                 // yazıcı dilindeki kâğıt adı ve türü; boşsa yazıcı karar verir
        int kalite;                                  // 3 taslak, 4 normal, 5 yüksek; 0 ise yazıcı karar verir
    }

    private final String adres;                      // ipp://192.168.1.20:631/ipp/print
    private final Dinle dinle;

    Ipp(String adres, Dinle dinle) { this.adres = adres; this.dinle = dinle; }

    /* ---------- ileti biçimi ---------- */

    private static final class Istek {
        final ByteArrayOutputStream b = new ByteArrayOutputStream();
        private final DataOutputStream o = new DataOutputStream(b);

        Istek(int islem, String adres) throws IOException {
            o.writeShort(0x0101); o.writeShort(islem); o.writeInt(1);
            o.writeByte(1);
            yaz(0x47, "attributes-charset", "utf-8");
            yaz(0x48, "attributes-natural-language", "tr");
            yaz(0x45, "printer-uri", adres);
            yaz(0x42, "requesting-user-name", "yazdir");
        }
        Istek grup(int g) throws IOException { o.writeByte(g); return this; }
        Istek yaz(int tur, String ad, String v) throws IOException { return ham(tur, ad, v.getBytes(StandardCharsets.UTF_8)); }
        Istek sayi(int tur, String ad, int v) throws IOException { return ham(tur, ad, new byte[] {(byte) (v >> 24), (byte) (v >> 16), (byte) (v >> 8), (byte) v}); }
        private Istek ham(int tur, String ad, byte[] v) throws IOException {
            byte[] a = ad.getBytes(StandardCharsets.US_ASCII);
            o.writeByte(tur); o.writeShort(a.length); o.write(a); o.writeShort(v.length); o.write(v);
            return this;
        }
        /** İç içe alan: ad, sonra tür ve değer. */
        Istek uye(String ad, int tur, String v) throws IOException { yaz(0x4A, "", ad); return yaz(tur, "", v); }
        Istek uye(String ad, int v) throws IOException { yaz(0x4A, "", ad); return sayi(0x21, "", v); }
        Istek ac(String ad) throws IOException { return yaz(0x34, ad, ""); }
        Istek uyeAc(String ad) throws IOException { yaz(0x4A, "", ad); return yaz(0x34, "", ""); }
        Istek kapat() throws IOException { return yaz(0x37, "", ""); }
        byte[] bitir() throws IOException { o.writeByte(3); return b.toByteArray(); }
    }

    static final class Cevap {
        int kod;
        final Map<String, List<String>> alan = new LinkedHashMap<>();
        List<String> hepsi(String ad) { List<String> l = alan.get(ad); return l == null ? new ArrayList<>() : l; }
        String ilk(String ad, String yoksa) { List<String> l = hepsi(ad); return l.isEmpty() ? yoksa : l.get(0); }
        int sayi(String ad, int yoksa) { try { return Integer.parseInt(ilk(ad, "")); } catch (NumberFormatException e) { return yoksa; } }
    }

    static Cevap coz(InputStream in) throws IOException {
        DataInputStream d = new DataInputStream(in);
        Cevap c = new Cevap();
        d.readShort(); c.kod = d.readUnsignedShort(); d.readInt();
        String ad = ""; int derin = 0;
        for (;;) {
            int t = d.readUnsignedByte();
            if (t == 3) return c;
            if (t < 0x10) { ad = ""; continue; }
            byte[] a = new byte[d.readUnsignedShort()]; d.readFully(a);
            byte[] v = new byte[d.readUnsignedShort()]; d.readFully(v);
            if (t == 0x37) { derin--; continue; }
            if (derin == 0 && a.length > 0) ad = new String(a, StandardCharsets.US_ASCII);
            if (t == 0x34) { derin++; continue; }
            if (derin > 0) continue;
            String s;
            if (t == 0x21 || t == 0x23) s = v.length == 4 ? String.valueOf(int32(v, 0)) : "";
            else if (t == 0x22) s = v.length == 1 && v[0] != 0 ? "true" : "false";
            else if (t == 0x33) s = v.length == 8 ? int32(v, 0) + "-" + int32(v, 4) : "";
            else if (t == 0x32) s = v.length == 9 ? String.valueOf(v[8] == 4 ? Math.round(int32(v, 0) * 2.54f) : int32(v, 0)) : "";
            else if (t >= 0x40) s = new String(v, StandardCharsets.UTF_8);
            else continue;
            c.alan.computeIfAbsent(ad, k -> new ArrayList<>()).add(s);
        }
    }

    private static int int32(byte[] v, int i) { return (v[i] & 255) << 24 | (v[i + 1] & 255) << 16 | (v[i + 2] & 255) << 8 | v[i + 3] & 255; }

    private interface Govde { void yaz(OutputStream o) throws IOException; }

    private Cevap gonder(byte[] istek, Govde govde) throws IOException {
        HttpURLConnection c = (HttpURLConnection) new URL(adres.replaceFirst("^ipp:", "http:")).openConnection();
        try {
            c.setConnectTimeout(5000);
            c.setReadTimeout(govde == null ? 15_000 : 120_000);
            c.setInstanceFollowRedirects(false);
            c.setRequestMethod("POST");
            c.setDoOutput(true);
            c.setRequestProperty("Content-Type", "application/ipp");
            if (govde == null) c.setFixedLengthStreamingMode(istek.length); else c.setChunkedStreamingMode(32768);
            try (OutputStream o = new BufferedOutputStream(c.getOutputStream(), 32768)) {
                o.write(istek);
                if (govde != null) govde.yaz(o);
            }
            int k = c.getResponseCode();
            if (k == 401 || k == 403) throw new Hata("Yazıcı izin vermedi, şifreyle korunuyor olabilir.");
            if (k == 426) throw new Hata("Bu yazıcı sadece şifreli bağlantı kabul ediyor, şimdilik desteklenmiyor.");
            if (k != 200) throw new Hata("Yazıcı bu yolla baskı kabul etmiyor (" + k + ").");
            return coz(c.getInputStream());
        } catch (EOFException e) {
            throw new Hata("Yazıcıdan anlaşılmayan cevap geldi.");
        } finally {
            c.disconnect();
        }
    }

    /* ---------- yazıcı ---------- */

    Cevap sor() throws IOException {
        Istek i = new Istek(0x000B, adres);
        String[] ne = {"printer-name", "printer-make-and-model", "printer-info", "printer-state", "printer-state-reasons", "printer-is-accepting-jobs",
            "document-format-supported", "color-supported", "sides-supported", "copies-supported", "print-scaling-supported", "print-color-mode-supported",
            "media-supported", "pwg-raster-document-resolution-supported", "pwg-raster-document-type-supported", "pwg-raster-document-sheet-back",
            "print-quality-supported", "media-type-supported", "media-col-supported", "media-top-margin-supported", "media-bottom-margin-supported", "media-left-margin-supported", "media-right-margin-supported"};
        for (int k = 0; k < ne.length; k++) i.yaz(0x44, k == 0 ? "requested-attributes" : "", ne[k]);
        Cevap c = gonder(i.bitir(), null);
        if (c.kod >= 0x0400) throw new Hata("Yazıcı bilgisi alınamadı (" + Integer.toHexString(c.kod) + ").");
        return c;
    }

    static boolean colVar(Cevap y) { return y.hepsi("media-col-supported").contains("media-type") && y.hepsi("media-col-supported").contains("media-size"); }

    static boolean kenarsiz(Cevap y) {
        for (String k : new String[] {"top", "bottom", "left", "right"}) if (!y.hepsi("media-" + k + "-margin-supported").contains("0") || !y.hepsi("media-col-supported").contains("media-" + k + "-margin")) return false;
        return true;
    }

    static String bicim(Cevap y) {
        List<String> f = y.hepsi("document-format-supported");
        for (String s : new String[] {"application/pdf", "image/pwg-raster", "image/jpeg"}) if (f.contains(s)) return s;
        return "";
    }

    static String sebep(List<String> l) {
        for (String s : l) {
            if (s.startsWith("media-empty") || s.startsWith("media-needed")) return "Yazıcıda kâğıt yok, kâğıt koy.";
            if (s.startsWith("media-jam")) return "Kâğıt sıkışmış, yazıcıya bak.";
            if (s.startsWith("door-open") || s.startsWith("cover-open") || s.startsWith("interlock-open")) return "Yazıcının kapağı açık.";
            if (s.startsWith("toner-empty") || s.startsWith("marker-supply-empty")) return "Yazıcının mürekkebi ya da toneri bitmiş.";
        }
        return "";
    }

    /** Sonunda tam bir kez "tamam" ya da "hata" olayı verir. */
    void yazdir(Is is, Acici acici) {
        try {
            dinle.olay("ilerleme", "Yazıcıya bağlanılıyor…");
            Cevap y = sor();
            if (y.ilk("printer-is-accepting-jobs", "true").equals("false")) throw new Hata("Yazıcı şu an iş kabul etmiyor.");
            String b = bicim(y);
            boolean hamPdf = is.pdf != null && b.equals("application/pdf");
            if (b.isEmpty()) throw new Hata("Bu yazıcı bilgisayarsız basmayı desteklemiyor. Bilgisayar yolunu kullan.");
            if (!hamPdf && is.sayfalar.isEmpty()) throw new Hata("Basılacak sayfa yok.");
            boolean renkVar = !y.ilk("color-supported", "true").equals("false");
            String kopya = y.ilk("copies-supported", "1-1");
            int enCok = 1;
            try { enCok = Integer.parseInt(kopya.substring(kopya.indexOf('-') + 1)); } catch (NumberFormatException e) { /* 1 kalsın */ }
            boolean cift = is.cift && y.hepsi("sides-supported").contains("two-sided-long-edge");

            List<Integer> isler = new ArrayList<>();
            if (b.equals("image/jpeg")) {
                int n = is.sayfalar.size() * is.kopya, k = 0;
                for (int t = 0; t < is.kopya; t++) for (byte[] s : is.sayfalar) {
                    dinle.olay("ilerleme", "Yazıcıya gönderiliyor… " + ++k + "/" + n);
                    isler.add(tek(y, is, b, 1, false, is.kenarsiz ? "fill" : "fit", o -> o.write(s)));
                }
            } else if (b.equals("image/pwg-raster")) {
                List<String> tur = y.hepsi("pwg-raster-document-type-supported");
                boolean gri = tur.contains("sgray_8") && (is.sb || !renkVar || !tur.contains("srgb_8"));
                int dpi = 0;
                for (String s : y.hepsi("pwg-raster-document-resolution-supported")) {
                    int v = s.isEmpty() ? 0 : Integer.parseInt(s);
                    if (v >= 150 && (dpi == 0 || Math.abs(v - 300) < Math.abs(dpi - 300))) dpi = v;
                }
                int d = dpi == 0 ? 300 : dpi;
                String arka = cift ? y.ilk("pwg-raster-document-sheet-back", "normal") : "normal";
                isler.add(tek(y, is, b, 1, cift, "none", o -> raster(o, is, d, gri, cift, arka, acici)));
            } else {
                byte[] belge = hamPdf ? is.pdf : pdf(is.sayfalar, is.en, is.boy);
                int kac = enCok >= is.kopya ? 1 : is.kopya;
                for (int t = 0; t < kac; t++) isler.add(tek(y, is, b, is.kopya / kac, cift, hamPdf ? "fit" : "none", o -> akit(o, belge)));
            }
            for (int no : isler) bekle(no);
            dinle.olay("tamam", "");
        } catch (Hata e) {
            dinle.olay("hata", e.getMessage());
        } catch (IOException e) {
            dinle.olay("hata", "Yazıcıya ulaşılamadı. Açık mı, telefonla aynı WiFi'da mı bak.");
        } catch (InterruptedException e) {
            dinle.olay("hata", "Gönderme durduruldu.");
        } catch (RuntimeException | OutOfMemoryError e) {
            dinle.olay("hata", "Beklenmeyen bir hata oldu, daha az sayfayla dene.");
        }
    }

    private void akit(OutputStream o, byte[] b) throws IOException {
        int eski = -1;
        for (int i = 0; i < b.length; ) {
            int n = Math.min(32768, b.length - i);
            o.write(b, i, n); i += n;
            int y = (int) (100L * i / b.length);
            if (y != eski) dinle.olay("ilerleme", "Yazıcıya gönderiliyor… %" + (eski = y));
        }
    }

    private int tek(Cevap y, Is is, String bicim, int kopya, boolean cift, String olcek, Govde g) throws IOException, InterruptedException {
        Istek i = new Istek(0x0002, adres);
        i.yaz(0x42, "job-name", is.ad.length() > 60 ? is.ad.substring(0, 60) : is.ad).yaz(0x49, "document-format", bicim).grup(2);
        if (kopya > 1) i.sayi(0x21, "copies", kopya);
        boolean tur = !is.tur.isEmpty() && colVar(y) && y.hepsi("media-type-supported").contains(is.tur), kenar = is.kenarsiz && kenarsiz(y);
        if (tur || kenar) {
            i.ac("media-col").uyeAc("media-size").uye("x-dimension", (int) Math.round(is.en * 100)).uye("y-dimension", (int) Math.round(is.boy * 100)).kapat();
            if (tur) i.uye("media-type", 0x44, is.tur);
            if (kenar) for (String k : new String[] {"top", "bottom", "left", "right"}) i.uye("media-" + k + "-margin", 0);
            i.kapat();
        } else if (!is.medya.isEmpty() && y.hepsi("media-supported").contains(is.medya)) i.yaz(0x44, "media", is.medya);
        if (is.kalite > 0 && y.hepsi("print-quality-supported").contains(String.valueOf(is.kalite))) i.sayi(0x23, "print-quality", is.kalite);
        if (y.hepsi("sides-supported").contains("one-sided")) i.yaz(0x44, "sides", cift ? "two-sided-long-edge" : "one-sided");
        if (y.hepsi("print-scaling-supported").contains(olcek)) i.yaz(0x44, "print-scaling", olcek);
        String renk = is.sb ? "monochrome" : "color";
        if (y.hepsi("print-color-mode-supported").contains(renk)) i.yaz(0x44, "print-color-mode", renk);
        byte[] istek = i.bitir();
        Cevap c;
        for (int deneme = 0; (c = gonder(istek, g)).kod == 0x0507; deneme++) { // tek iş alan yazıcılar öncekini bitirsin
            if (deneme >= 40) throw new Hata("Yazıcı meşgul, biraz sonra tekrar dene.");
            dinle.olay("ilerleme", "Yazıcının önceki işi bitirmesi bekleniyor…");
            Thread.sleep(3000);
        }
        if (c.kod >= 0x0400) throw new Hata("Yazıcı işi kabul etmedi (" + Integer.toHexString(c.kod) + ").");
        return c.sayi("job-id", 0);
    }

    private void bekle(int no) throws IOException, InterruptedException {
        if (no <= 0) return;
        long son = System.nanoTime() + 180_000_000_000L;
        int hata = 0;
        while (System.nanoTime() < son) {
            Cevap c;
            try {
                c = gonder(new Istek(0x0009, adres).sayi(0x21, "job-id", no).bitir(), null);
            } catch (IOException e) {
                if (++hata > 4) return; // iş yazıcıda; durumu öğrenilemedi
                Thread.sleep(2000);
                continue;
            }
            int s = c.sayi("job-state", 9);
            if (c.kod >= 0x0400 || s == 9) return;
            if (s == 7) throw new Hata("Baskı yazıcıdan iptal edildi.");
            if (s == 8) throw new Hata("Yazıcı baskıyı yarıda kesti.");
            String m = "";
            if (s == 6 || s == 5 || s == 3) {
                try { m = sebep(sor().hepsi("printer-state-reasons")); } catch (IOException e) { /* durum şart değil */ }
            }
            dinle.olay("ilerleme", m.isEmpty() ? "Basılıyor…" : m);
            Thread.sleep(1500);
        }
    }

    /* ---------- belge biçimleri ---------- */

    /** Tam sayfa JPEG'leri verilen ölçüde (mm) PDF yapar. */
    static byte[] pdf(List<byte[]> s, double en, double boy) throws IOException {
        String ew = String.format(java.util.Locale.ROOT, "%.2f", en * 72 / 25.4), bh = String.format(java.util.Locale.ROOT, "%.2f", boy * 72 / 25.4);
        ByteArrayOutputStream b = new ByteArrayOutputStream();
        List<Integer> yer = new ArrayList<>();
        yaz(b, "%PDF-1.4\n");
        StringBuilder k = new StringBuilder();
        for (int i = 0; i < s.size(); i++) k.append(3 + 3 * i).append(" 0 R ");
        nesne(b, yer, "<< /Type /Catalog /Pages 2 0 R >>", null);
        nesne(b, yer, "<< /Type /Pages /Kids [ " + k + "] /Count " + s.size() + " >>", null);
        for (int i = 0; i < s.size(); i++) {
            int n = 3 + 3 * i;
            int[] o = olcu(s.get(i));
            byte[] c = ("q " + ew + " 0 0 " + bh + " 0 0 cm /I Do Q").getBytes(StandardCharsets.US_ASCII);
            nesne(b, yer, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 " + ew + " " + bh + "] /Resources << /XObject << /I " + (n + 2) + " 0 R >> >> /Contents " + (n + 1) + " 0 R >>", null);
            nesne(b, yer, "<< /Length " + c.length + " >>", c);
            nesne(b, yer, "<< /Type /XObject /Subtype /Image /Width " + o[0] + " /Height " + o[1] + " /ColorSpace " + (o[2] == 1 ? "/DeviceGray" : "/DeviceRGB")
                + " /BitsPerComponent 8 /Filter /DCTDecode /Length " + s.get(i).length + " >>", s.get(i));
        }
        int x = b.size();
        yaz(b, "xref\n0 " + (yer.size() + 1) + "\n0000000000 65535 f \n");
        for (int y : yer) yaz(b, String.format(java.util.Locale.ROOT, "%010d 00000 n \n", y));
        yaz(b, "trailer\n<< /Size " + (yer.size() + 1) + " /Root 1 0 R >>\nstartxref\n" + x + "\n%%EOF\n");
        return b.toByteArray();
    }

    private static void yaz(OutputStream o, String s) throws IOException { o.write(s.getBytes(StandardCharsets.US_ASCII)); }

    private static void nesne(ByteArrayOutputStream b, List<Integer> yer, String s, byte[] akis) throws IOException {
        yer.add(b.size());
        yaz(b, yer.size() + " 0 obj\n" + s + "\n");
        if (akis != null) { yaz(b, "stream\n"); b.write(akis); yaz(b, "\nendstream\n"); }
        yaz(b, "endobj\n");
    }

    /** JPEG başlığından en, boy ve renk kanalı sayısı. */
    static int[] olcu(byte[] j) throws IOException {
        DataInputStream d = new DataInputStream(new ByteArrayInputStream(j));
        if (d.readUnsignedShort() != 0xFFD8) throw new IOException("JPEG değil");
        for (;;) {
            int m = d.readUnsignedShort(), n = d.readUnsignedShort();
            if (m >= 0xFFC0 && m <= 0xFFCF && m != 0xFFC4 && m != 0xFFC8 && m != 0xFFCC) {
                d.readByte();
                int boy = d.readUnsignedShort(), en = d.readUnsignedShort();
                return new int[] {en, boy, d.readUnsignedByte()};
            }
            if (d.skipBytes(n - 2) != n - 2) throw new EOFException();
        }
    }

    /** PWG 5102.4 raster: bütün WiFi yazıcıların anladığı ortak biçim. */
    private void raster(OutputStream o, Is is, int dpi, boolean gri, boolean cift, String arka, Acici acici) throws IOException {
        List<byte[]> s = is.sayfalar;
        int kopya = is.kopya, en = (int) Math.round(is.en / 25.4 * dpi), boy = (int) Math.round(is.boy / 25.4 * dpi), kanal = gri ? 1 : 3, n = s.size() * kopya, no = 0;
        int toplam = cift && s.size() % 2 == 1 ? n + kopya - 1 : n;
        yaz(o, "RaS2");
        byte[] rgb = new byte[en * 3], sat = new byte[en * kanal], once = new byte[en * kanal];
        for (int t = 0; t < kopya; t++) for (int i = 0; i < s.size(); i++) {
            // Yeni kopya, önceki kopyanın arka yüzüne basılmasın.
            boolean tersYuz = cift && i % 2 == 1, alt = tersYuz && !arka.equals("normal") && !arka.equals("manual-tumble"), ayna = alt && arka.equals("rotated");
            dinle.olay("ilerleme", "Yazıcıya gönderiliyor… " + ++no + "/" + n);
            Sayfa p = acici.ac(s.get(i), en, boy);
            sayfa(o, is, p, en, boy, dpi, gri, cift, alt, ayna, toplam, rgb, sat, once);
            if (cift && kopya > 1 && i == s.size() - 1 && s.size() % 2 == 1 && t < kopya - 1)
                sayfa(o, is, (y, r) -> java.util.Arrays.fill(r, (byte) 255), en, boy, dpi, gri, true, false, false, toplam, rgb, sat, once);
        }
    }

    private static void sayfa(OutputStream o, Is is, Sayfa p, int en, int boy, int dpi, boolean gri, boolean cift, boolean alt, boolean ayna, int n, byte[] rgb, byte[] sat, byte[] once) throws IOException {
        int kanal = gri ? 1 : 3;
        byte[] h = new byte[1796];
        metin(h, 0, "PwgRaster");
        koy(h, 272, cift ? 1 : 0); koy(h, 276, dpi); koy(h, 280, dpi);
        koy(h, 352, (int) Math.round(is.en * 72 / 25.4)); koy(h, 356, (int) Math.round(is.boy * 72 / 25.4)); koy(h, 372, en); koy(h, 376, boy);
        koy(h, 384, 8); koy(h, 388, 8 * kanal); koy(h, 392, en * kanal); koy(h, 400, gri ? 18 : 19); koy(h, 420, kanal);
        koy(h, 452, n); koy(h, 456, ayna ? -1 : 1); koy(h, 460, alt ? -1 : 1);
        metin(h, 1732, is.medya.length() < 64 ? is.medya : "");
        o.write(h);
        int tekrar = 0;
        for (int y = 0; y < boy; y++) {
            p.satir(alt ? boy - 1 - y : y, rgb);
            for (int x = 0; x < en; x++) {
                int k = 3 * (ayna ? en - 1 - x : x);
                if (gri) sat[x] = (byte) ((54 * (rgb[k] & 255) + 183 * (rgb[k + 1] & 255) + 19 * (rgb[k + 2] & 255)) >> 8);
                else { sat[3 * x] = rgb[k]; sat[3 * x + 1] = rgb[k + 1]; sat[3 * x + 2] = rgb[k + 2]; }
            }
            if (tekrar > 0 && tekrar < 256 && java.util.Arrays.equals(sat, once)) { tekrar++; continue; }
            if (tekrar > 0) satirYaz(o, once, tekrar, kanal);
            System.arraycopy(sat, 0, once, 0, sat.length);
            tekrar = 1;
        }
        satirYaz(o, once, tekrar, kanal);
    }

    private static boolean ayni(byte[] s, int a, int b, int k) {
        for (int i = 0; i < k; i++) if (s[a * k + i] != s[b * k + i]) return false;
        return true;
    }

    private static void satirYaz(OutputStream o, byte[] s, int tekrar, int k) throws IOException {
        o.write(tekrar - 1);
        int n = s.length / k;
        for (int i = 0; i < n; ) {
            int j = i + 1;
            if (j < n && ayni(s, i, j, k)) {
                while (j < n && j - i < 128 && ayni(s, i, j, k)) j++;
                o.write(j - i - 1);
                o.write(s, i * k, k);
            } else {
                while (j < n && j - i < 128 && (j + 1 >= n || !ayni(s, j, j + 1, k))) j++;
                if (j - i == 1) o.write(0); else o.write(257 - (j - i));
                o.write(s, i * k, (j - i) * k);
            }
            i = j;
        }
    }

    private static void koy(byte[] h, int i, int v) { h[i] = (byte) (v >> 24); h[i + 1] = (byte) (v >> 16); h[i + 2] = (byte) (v >> 8); h[i + 3] = (byte) v; }
    private static void metin(byte[] h, int i, String s) { byte[] b = s.getBytes(StandardCharsets.US_ASCII); System.arraycopy(b, 0, h, i, b.length); }
}
