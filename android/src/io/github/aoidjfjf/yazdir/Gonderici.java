package io.github.aoidjfjf.yazdir;

import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.util.Base64;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.TimeUnit;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import javax.crypto.Cipher;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;

/** İşi şifreler; önce ev ağından, olmazsa internetten bilgisayara yollar. Android'e bağlı değildir. */
final class Gonderici {
    interface Dinle { void olay(String tur, String mesaj); }

    static final String AKTARMA = "https://ntfy.sh";
    static final int PARCA = 1_900_000, EN_COK = 18_000_000;

    private final String adres, sir, id;
    private final Dinle dinle;

    Gonderici(String adres, String sir, String id, Dinle dinle) {
        this.adres = adres; this.sir = sir; this.id = id; this.dinle = dinle;
    }

    private static final class Hata extends IOException { Hata(String m) { super(m); } }

    static byte[] turet(String sir, String ne) throws GeneralSecurityException {
        return MessageDigest.getInstance("SHA-256").digest(("telefondan-yazdir|" + ne + "|" + sir).getBytes(StandardCharsets.UTF_8));
    }

    static String kanal(String sir, String ne) throws GeneralSecurityException {
        StringBuilder b = new StringBuilder("yz");
        byte[] h = turet(sir, ne);
        for (int i = 0; i < 20; i++) b.append(String.format("%02x", h[i] & 255));
        return b.toString();
    }

    static byte[] kilitle(String sir, String tur, byte[] veri) throws GeneralSecurityException {
        byte[] n = new byte[12];
        new SecureRandom().nextBytes(n);
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.ENCRYPT_MODE, new SecretKeySpec(turet(sir, "sifre"), "AES"), new GCMParameterSpec(128, n));
        c.updateAAD(tur.getBytes(StandardCharsets.UTF_8));
        byte[] out = new byte[12 + c.getOutputSize(veri.length)];
        System.arraycopy(n, 0, out, 0, 12);
        c.doFinal(veri, 0, veri.length, out, 12);
        return out;
    }

    static byte[] ac(String sir, String tur, byte[] kutu) throws GeneralSecurityException {
        if (kutu.length < 28) throw new GeneralSecurityException("kısa");
        Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
        c.init(Cipher.DECRYPT_MODE, new SecretKeySpec(turet(sir, "sifre"), "AES"), new GCMParameterSpec(128, kutu, 0, 12));
        c.updateAAD(tur.getBytes(StandardCharsets.UTF_8));
        return c.doFinal(kutu, 12, kutu.length - 12);
    }

    /** Sonunda tam bir kez "tamam", "beklemede" ya da "hata" olayı verir. */
    void gonder(byte[] veri) {
        try {
            byte[] kutu = kilitle(sir, "istek", veri);
            if (evdenGonder(kutu)) return;
            if (kutu.length > EN_COK)
                throw new Hata("Dosya internetten göndermek için çok büyük (en fazla 18 MB). Evde WiFi'dan gönder ya da daha az sayfa seç.");
            internettenGonder(kutu);
        } catch (Hata e) {
            dinle.olay("hata", e.getMessage());
        } catch (IOException e) {
            dinle.olay("hata", "Gönderilemedi. İnternet bağlantını kontrol et.");
        } catch (GeneralSecurityException | RuntimeException e) {
            dinle.olay("hata", "Beklenmeyen bir hata oldu, tekrar dene.");
        } catch (InterruptedException e) {
            dinle.olay("hata", "Gönderme durduruldu.");
        }
    }

    /** Bilgisayardan gelen şifreli durum satırını çözer: {durum, hata}; bizim işimiz değilse null. */
    private String[] durum(String satir) {
        try {
            String j = new String(ac(sir, "cevap", Base64.getDecoder().decode(satir.trim())), StandardCharsets.UTF_8);
            if (!id.equals(alan(j, "id"))) return null;
            return new String[] {alan(j, "durum"), alan(j, "hata")};
        } catch (GeneralSecurityException | IllegalArgumentException e) {
            return null;
        }
    }

    private static final Pattern KACIS = Pattern.compile("\\\\(?:u([0-9a-fA-F]{4})|(.))");

    /** Tek katlı JSON'dan metin alanı okur (org.json masaüstü testinde olmadığı için). */
    static String alan(String j, String ad) {
        Matcher m = Pattern.compile("\"" + ad + "\"\\s*:\\s*\"((?:[^\"\\\\]|\\\\.)*)\"").matcher(j);
        if (!m.find()) return "";
        Matcher k = KACIS.matcher(m.group(1));
        StringBuffer b = new StringBuffer();
        while (k.find()) {
            String r = k.group(1) != null ? String.valueOf((char) Integer.parseInt(k.group(1), 16)) : k.group(2).equals("n") ? "\n" : k.group(2);
            k.appendReplacement(b, Matcher.quoteReplacement(r));
        }
        return k.appendTail(b).toString();
    }

    private boolean evdenGonder(byte[] kutu) throws IOException {
        HttpURLConnection c = null;
        boolean alindi = false;
        try {
            c = (HttpURLConnection) new URL(adres + "/api/kutu").openConnection();
            c.setConnectTimeout(1500);
            c.setReadTimeout(30_000);
            c.setInstanceFollowRedirects(false);
            c.setRequestMethod("POST");
            c.setDoOutput(true);
            c.setFixedLengthStreamingMode(kutu.length);
            c.connect();
            yaz(c.getOutputStream(), kutu, 0, kutu.length, 0, kutu.length, "WiFi'dan gönderiliyor… %");
            if (c.getResponseCode() != 200) return false;
            BufferedReader r = new BufferedReader(new InputStreamReader(c.getInputStream(), StandardCharsets.UTF_8));
            for (String s; (s = r.readLine()) != null; ) {
                String[] d = durum(s);
                if (d == null) continue;
                if (d[0].equals("alindi")) { alindi = true; c.setReadTimeout(360_000); dinle.olay("ilerleme", "Yazıcıya aktarılıyor…"); }
                else { bitir(d); return true; }
            }
        } catch (IOException e) {
            // aşağıda internetten denenir; aynı kimlikli iş iki kez basılmaz
        } finally {
            if (c != null) c.disconnect();
        }
        if (alindi) throw new Hata("Dosya gitti ama sonucu öğrenemedim. Yazıcıya bak.");
        return false;
    }

    private void bitir(String[] d) {
        if (d[0].equals("tamam")) dinle.olay("tamam", "");
        else dinle.olay("hata", d[1].isEmpty() ? "Yazdırılamadı." : d[1]);
    }

    private void yaz(OutputStream o, byte[] b, int bas, int son, int once, int toplam, String yazi) throws IOException {
        try (OutputStream out = o) {
            int eski = -1;
            for (int i = bas; i < son; ) {
                int n = Math.min(65536, son - i);
                out.write(b, i, n);
                i += n;
                int y = (int) (100L * (once + i - bas) / toplam);
                if (y != eski) dinle.olay("ilerleme", yazi + (eski = y));
            }
        }
    }

    private void internettenGonder(byte[] kutu) throws IOException, GeneralSecurityException, InterruptedException {
        dinle.olay("ilerleme", "İnternete bağlanılıyor…");
        LinkedBlockingQueue<String[]> gelen = new LinkedBlockingQueue<>();
        boolean[] dur = {false};
        String cevap = AKTARMA + "/" + kanal(sir, "cevap") + "/json?since=10m";
        Thread t = new Thread(() -> dinleCevap(cevap, gelen, dur));
        t.setDaemon(true);
        t.start();
        try {
            int n = (kutu.length + PARCA - 1) / PARCA;
            String hedef = AKTARMA + "/" + kanal(sir, "istek");
            for (int i = 0; i < n; i++) {
                int bas = i * PARCA, son = Math.min(kutu.length, bas + PARCA);
                for (int deneme = 0; ; deneme++) {
                    int kod = -1;
                    try { kod = parca(hedef, id + "-" + i + "-" + n + ".bin", kutu, bas, son); }
                    catch (IOException e) { if (deneme >= 2) throw e; }
                    if (kod == 200) break;
                    if (kod == 413 || kod == 429 && deneme >= 2) throw new Hata("Aradaki sunucunun ücretsiz sınırı doldu. Biraz sonra dene ya da evde WiFi'dan gönder.");
                    if (deneme >= 2) throw new Hata("Aradaki sunucu cevap vermiyor (" + kod + "). Biraz sonra tekrar dene.");
                    Thread.sleep(kod == 429 ? 6000 : 2000);
                }
            }
            dinle.olay("ilerleme", "Bilgisayarın alması bekleniyor…");
            String[] d = gelen.poll(40, TimeUnit.SECONDS);
            if (d != null && d[0].equals("alindi")) {
                dinle.olay("ilerleme", "Yazıcıya aktarılıyor…");
                d = gelen.poll(6, TimeUnit.MINUTES);
                if (d == null) throw new Hata("Dosya gitti ama sonucu öğrenemedim. Yazıcıya bak.");
            }
            if (d == null) dinle.olay("beklemede", "Gönderildi ama bilgisayar cevap vermiyor. 3 saat içinde açılırsa basılır, tekrar gönderme.");
            else bitir(d);
        } finally {
            dur[0] = true;
            t.interrupt();
        }
    }

    private int parca(String hedef, String ad, byte[] kutu, int bas, int son) throws IOException {
        HttpURLConnection c = (HttpURLConnection) new URL(hedef).openConnection();
        try {
            c.setConnectTimeout(15_000);
            c.setReadTimeout(60_000);
            c.setRequestMethod("PUT");
            c.setDoOutput(true);
            c.setRequestProperty("Filename", ad);
            c.setRequestProperty("X-Firebase", "no");
            c.setRequestProperty("Content-Type", "application/octet-stream");
            c.setFixedLengthStreamingMode(son - bas);
            yaz(c.getOutputStream(), kutu, bas, son, bas, kutu.length, "İnternetten gönderiliyor… %");
            return c.getResponseCode();
        } finally {
            c.disconnect();
        }
    }

    private void dinleCevap(String url, LinkedBlockingQueue<String[]> gelen, boolean[] dur) {
        String son = "";
        while (!dur[0]) {
            HttpURLConnection c = null;
            try {
                c = (HttpURLConnection) new URL(url).openConnection();
                c.setConnectTimeout(15_000);
                c.setReadTimeout(70_000);
                if (c.getResponseCode() == 200) {
                    InputStream in = c.getInputStream();
                    BufferedReader r = new BufferedReader(new InputStreamReader(in, StandardCharsets.UTF_8));
                    for (String s; !dur[0] && (s = r.readLine()) != null; ) {
                        if (!"message".equals(alan(s, "event"))) continue;
                        String[] d = durum(alan(s, "message"));
                        // yeniden bağlanınca eski satırlar tekrar gelebilir
                        if (d == null || d[0].equals(son) || !son.isEmpty() && d[0].equals("alindi")) continue;
                        son = d[0];
                        gelen.add(d);
                    }
                }
            } catch (IOException e) {
                // yeniden bağlan
            } finally {
                if (c != null) c.disconnect();
            }
            try { Thread.sleep(3000); } catch (InterruptedException e) { return; }
        }
    }
}
