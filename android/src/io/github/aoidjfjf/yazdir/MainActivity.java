package io.github.aoidjfjf.yazdir;

import android.Manifest;
import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.ApplicationInfo;
import android.content.pm.PackageManager;
import android.database.Cursor;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.Color;
import android.graphics.Insets;
import android.net.Uri;
import android.net.nsd.NsdManager;
import android.net.nsd.NsdServiceInfo;
import android.os.Build;
import android.os.Bundle;
import android.provider.OpenableColumns;
import android.util.Base64;
import android.util.Log;
import android.view.View;
import android.view.WindowInsets;
import android.webkit.JavascriptInterface;
import android.webkit.PermissionRequest;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

public final class MainActivity extends Activity {
    private static final String KOK = "https://yazdir.yerel/";
    private static final Pattern KOD = Pattern.compile("(http://(?:\\d{1,3}\\.){3}\\d{1,3}:\\d{1,5})/#[a-z0-9]{8}\\.([a-z0-9]{26})");

    private WebView web;
    private SharedPreferences ayar;
    private ValueCallback<Uri[]> secici;
    private PermissionRequest kamera;
    private boolean hazir;
    private final List<Uri> paylasilan = new ArrayList<>();
    private int verilen;

    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        ayar = getSharedPreferences("ayar", MODE_PRIVATE);
        web = new WebView(this);
        web.setBackgroundColor(Color.TRANSPARENT);
        setContentView(kenarli(this, web));
        geriTusu(this, this::geri);
        if (b == null) Sayfalar.temizle(this);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setTextZoom(100);
        s.setMediaPlaybackRequiresUserGesture(false);
        WebView.setWebContentsDebuggingEnabled((getApplicationInfo().flags & ApplicationInfo.FLAG_DEBUGGABLE) != 0);
        web.addJavascriptInterface(new Kopru(), "Yerel");
        web.setWebViewClient(new WebViewClient() {
            @Override public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest r) {
                return r.getUrl().toString().startsWith(KOK) ? dosya(r.getUrl().getPath()) : bos(403);
            }
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                if (r.getUrl().toString().startsWith(KOK)) return false;
                try { startActivity(new Intent(Intent.ACTION_VIEW, r.getUrl())); } catch (ActivityNotFoundException e) { /* tarayıcı yok */ }
                return true;
            }
        });
        web.setWebChromeClient(new WebChromeClient() {
            @Override public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> cb, FileChooserParams p) {
                if (secici != null) secici.onReceiveValue(null);
                secici = cb;
                boolean cok = p.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE, foto = false, belge = false;
                for (String t : p.getAcceptTypes()) { if (t.startsWith("image/")) foto = true; else if (!t.isEmpty()) belge = true; }
                Intent i = new Intent(Intent.ACTION_GET_CONTENT).addCategory(Intent.CATEGORY_OPENABLE).setType(belge ? "*/*" : "image/*").putExtra(Intent.EXTRA_ALLOW_MULTIPLE, cok);
                if (belge) i.putExtra(Intent.EXTRA_MIME_TYPES, new String[] {
                    foto ? "image/*" : "application/pdf", "application/pdf", "application/msword", "application/rtf", "text/rtf", "application/vnd.oasis.opendocument.text",
                    "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "application/vnd.ms-excel",
                    "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "text/csv", "text/comma-separated-values", "text/plain"});
                try { startActivityForResult(i, 1); }
                catch (ActivityNotFoundException e) { secici = null; return false; }
                return true;
            }
            @Override public void onPermissionRequest(PermissionRequest r) {
                String[] ne = r.getResources();
                if (!KOK.startsWith(r.getOrigin().toString()) || ne.length != 1 || !ne[0].equals(PermissionRequest.RESOURCE_VIDEO_CAPTURE)) { r.deny(); return; }
                if (checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) { r.grant(ne); return; }
                kamera = r;
                requestPermissions(new String[] {Manifest.permission.CAMERA}, 2);
            }
        });
        if (b == null) al(getIntent());
        web.loadUrl(KOK);
    }

    @SuppressWarnings("deprecation")
    @Override public void onBackPressed() {
        geri();
    }

    private void geri() {
        web.evaluateJavascript("window.geri?geri():false", v -> { if (!"true".equals(v)) finish(); });
    }

    /** Android 13 ve sonrasında geri tuşu bu yolla geliyor. */
    static void geriTusu(Activity a, Runnable r) {
        if (Build.VERSION.SDK_INT >= 33) a.getOnBackInvokedDispatcher().registerOnBackInvokedCallback(android.window.OnBackInvokedDispatcher.PRIORITY_DEFAULT, r::run);
    }

    /** Android 15 ve sonrasında uygulama ekranın kenarına kadar çiziliyor; içerik durum çubuğunun ve klavyenin altında kalmasın. */
    static View kenarli(Activity a, View v) {
        FrameLayout f = new FrameLayout(a);
        f.setBackgroundColor(a.getColor(a.getResources().getIdentifier("zemin", "color", a.getPackageName())));
        f.addView(v);
        if (Build.VERSION.SDK_INT >= 35) f.setOnApplyWindowInsetsListener((k, i) -> {
            Insets b = i.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
            k.setPadding(b.left, b.top, b.right, b.bottom);
            return WindowInsets.CONSUMED;
        });
        return f;
    }

    @Override protected void onPause() { super.onPause(); araDur(); }

    @Override public void onRequestPermissionsResult(int k, String[] p, int[] s) {
        if (k != 2 || kamera == null) return;
        if (s.length > 0 && s[0] == PackageManager.PERMISSION_GRANTED) kamera.grant(kamera.getResources()); else kamera.deny();
        kamera = null;
    }

    @Override protected void onActivityResult(int k, int sonuc, Intent d) {
        if (k == 3 && sonuc == RESULT_OK && d != null) {
            try {
                js("dosyaGeldi", new JSONArray().put(new JSONObject().put("ad", d.getStringExtra("ad")).put("tur", "application/pdf").put("url", KOK + "uretilen/" + d.getStringExtra("dosya"))));
            } catch (JSONException e) { throw new IllegalStateException(e); }
            return;
        }
        if (k != 1 || secici == null) return;
        Uri[] u = null;
        if (sonuc == RESULT_OK && d != null) {
            ClipData c = d.getClipData();
            if (c != null) {
                u = new Uri[c.getItemCount()];
                for (int i = 0; i < u.length; i++) u[i] = c.getItemAt(i).getUri();
            } else if (d.getData() != null) u = new Uri[] {d.getData()};
        }
        secici.onReceiveValue(u);
        secici = null;
    }

    @Override protected void onNewIntent(Intent i) {
        super.onNewIntent(i);
        setIntent(i);
        al(i);
        if (hazir) paylasilaniVer();
    }

    /** Başka uygulamadan "Paylaş" ile gelen dosyalar; sadece content:// kabul edilir. */
    private void al(Intent i) {
        if (i == null) return;
        String t = i.getStringExtra(Intent.EXTRA_TEXT);
        if (Intent.ACTION_SEND.equals(i.getAction()) && t != null && !i.hasExtra(Intent.EXTRA_STREAM)) {
            i.removeExtra(Intent.EXTRA_TEXT);
            // Tarayıcıdan paylaşılan bağlantı küçük tarayıcıda açılır, düz metin "Metin yaz" penceresine düşer.
            Matcher m = Pattern.compile("(?s)(?:.*\\s)?(https?://\\S+)\\s*").matcher(t);
            if (m.matches()) startActivityForResult(new Intent(this, Tarayici.class).putExtra("adres", m.group(1)), 3);
            else metin = t.length() > 100_000 ? t.substring(0, 100_000) : t;
            return;
        }
        List<Uri> l = new ArrayList<>();
        if (Intent.ACTION_SEND.equals(i.getAction())) l.add(i.getParcelableExtra(Intent.EXTRA_STREAM));
        else if (Intent.ACTION_SEND_MULTIPLE.equals(i.getAction())) {
            ArrayList<Uri> x = i.getParcelableArrayListExtra(Intent.EXTRA_STREAM);
            if (x != null) l.addAll(x);
        }
        synchronized (paylasilan) { for (Uri u : l) if (u != null && "content".equals(u.getScheme())) paylasilan.add(u); }
    }

    private String metin;

    private void paylasilaniVer() {
        if (metin != null) { js("metinGeldi", metin); metin = null; }
        JSONArray a = new JSONArray();
        synchronized (paylasilan) {
            for (; verilen < paylasilan.size(); verilen++) {
                Uri u = paylasilan.get(verilen);
                try {
                    String tur = getContentResolver().getType(u);
                    a.put(new JSONObject().put("ad", ad(u, tur)).put("tur", tur == null ? "" : tur).put("url", KOK + "paylasilan/" + verilen));
                } catch (JSONException e) { throw new IllegalStateException(e); }
            }
        }
        if (a.length() > 0) web.evaluateJavascript("dosyaGeldi(" + a + ")", null);
    }

    private String ad(Uri u, String tur) {
        try (Cursor c = getContentResolver().query(u, new String[] {OpenableColumns.DISPLAY_NAME}, null, null, null)) {
            if (c != null && c.moveToFirst() && c.getString(0) != null) return c.getString(0);
        } catch (RuntimeException e) { /* bazı uygulamalar ad vermez */ }
        if ("application/vnd.openxmlformats-officedocument.wordprocessingml.document".equals(tur)) return "belge.docx";
        if ("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet".equals(tur)) return "tablo.xlsx";
        if ("text/plain".equals(tur)) return "metin.txt";
        return "application/pdf".equals(tur) ? "belge.pdf" : tur != null && tur.startsWith("image/") ? "foto.jpg" : "belge";
    }

    private static WebResourceResponse bos(int kod) {
        return new WebResourceResponse("text/plain", "utf-8", kod, "Yok", null, new ByteArrayInputStream(new byte[0]));
    }

    private WebResourceResponse dosya(String yol) {
        try {
            if (yol.startsWith("/paylasilan/")) {
                Uri u;
                synchronized (paylasilan) { u = paylasilan.get(Integer.parseInt(yol.substring(12))); }
                InputStream in = getContentResolver().openInputStream(u);
                return in == null ? bos(404) : new WebResourceResponse("application/octet-stream", null, in);
            }
            if (yol.startsWith("/uretilen/")) {
                String ad = yol.substring(10);
                if (!ad.matches("belge[0-9]+\\.pdf")) return bos(404);
                return new WebResourceResponse("application/pdf", null, new FileInputStream(new File(Sayfalar.klasor(this), ad)));
            }
            if (yol.equals("/")) yol = "/phone.html";
            String tur = yol.endsWith(".html") ? "text/html" : yol.endsWith("js") ? "text/javascript" : yol.endsWith(".png") ? "image/png" : "application/octet-stream";
            return new WebResourceResponse(tur, "utf-8", getAssets().open("www" + yol));
        } catch (IOException | RuntimeException e) {
            Log.w("Yazdir", "açılamadı: " + yol, e);
            return bos(404);
        }
    }

    private void olay(String tur, String mesaj) {
        runOnUiThread(() -> web.evaluateJavascript("window.yerelOlay&&yerelOlay(" + JSONObject.quote(tur) + "," + JSONObject.quote(mesaj) + ")", null));
    }

    private void js(String f, Object... a) {
        StringBuilder b = new StringBuilder("window." + f + "&&" + f + "(");
        for (int i = 0; i < a.length; i++) b.append(i > 0 ? "," : "").append(a[i] instanceof String ? JSONObject.quote((String) a[i]) : a[i]);
        runOnUiThread(() -> web.evaluateJavascript(b + ")", null));
    }

    /* ---------- WiFi yazıcı arama: yazıcılar kendini _ipp._tcp adıyla duyurur ---------- */

    private NsdManager.DiscoveryListener arama;
    private final ArrayDeque<NsdServiceInfo> bakilacak = new ArrayDeque<>();
    private boolean bakiliyor;

    private NsdManager nsd() { return (NsdManager) getSystemService(NSD_SERVICE); }

    private void ara() {
        araDur();
        arama = new NsdManager.DiscoveryListener() {
            @Override public void onServiceFound(NsdServiceInfo s) { Log.i("Yazdir", "duyuldu " + s.getServiceName()); runOnUiThread(() -> { if (arama == this) { bakilacak.add(s); siradaki(); } }); }
            @Override public void onServiceLost(NsdServiceInfo s) { }
            @Override public void onDiscoveryStarted(String t) { }
            @Override public void onDiscoveryStopped(String t) { }
            @Override public void onStartDiscoveryFailed(String t, int k) { Log.w("Yazdir", "arama başlamadı " + k); runOnUiThread(() -> { if (arama == this) arama = null; }); }
            @Override public void onStopDiscoveryFailed(String t, int k) { }
        };
        nsd().discoverServices("_ipp._tcp", NsdManager.PROTOCOL_DNS_SD, arama);
    }

    private void araDur() {
        if (arama == null) return;
        try { nsd().stopServiceDiscovery(arama); } catch (IllegalArgumentException e) { /* zaten durmuş */ }
        arama = null;
        bakilacak.clear();
        if (Build.VERSION.SDK_INT >= 34) for (NsdManager.ServiceInfoCallback c : izlenen) {
            try { nsd().unregisterServiceInfoCallback(c); } catch (IllegalArgumentException e) { /* kayıt olmamış */ }
        }
        izlenen.clear();
    }

    private final List<NsdManager.ServiceInfoCallback> izlenen = new ArrayList<>();
    private int sira;

    /** Android 14 öncesi aynı anda tek adres çözebiliyor; cevap vermeyen yazıcı sırayı tıkamasın diye 5 saniye sınırı var. */
    @SuppressWarnings("deprecation")
    private void siradaki() {
        if (Build.VERSION.SDK_INT >= 34) {
            for (NsdServiceInfo s; (s = bakilacak.poll()) != null; ) izle(s);
            return;
        }
        if (bakiliyor || bakilacak.isEmpty()) return;
        bakiliyor = true;
        int no = ++sira;
        Runnable devam = () -> { if (sira == no && bakiliyor) { bakiliyor = false; siradaki(); } };
        web.postDelayed(devam, 5000);
        nsd().resolveService(bakilacak.poll(), new NsdManager.ResolveListener() {
            @Override public void onResolveFailed(NsdServiceInfo s, int k) { Log.w("Yazdir", "çözülemedi " + k + " " + s.getServiceName()); runOnUiThread(devam); }
            @Override public void onServiceResolved(NsdServiceInfo s) { bulundu(s); runOnUiThread(devam); }
        });
    }

    @android.annotation.TargetApi(34)
    private void izle(NsdServiceInfo s) {
        NsdManager.ServiceInfoCallback c = new NsdManager.ServiceInfoCallback() {
            @Override public void onServiceInfoCallbackRegistrationFailed(int k) { Log.w("Yazdir", "izlenemedi " + k); }
            @Override public void onServiceUpdated(NsdServiceInfo s) { bulundu(s); }
            @Override public void onServiceLost() { }
            @Override public void onServiceInfoCallbackUnregistered() { }
        };
        izlenen.add(c);
        nsd().registerServiceInfoCallback(s, getMainExecutor(), c);
    }

    private void bulundu(NsdServiceInfo s) {
        InetAddress ev = ipv4(s);
        byte[] rp = s.getAttributes().get("rp");
        String yol = rp == null ? "ipp/print" : new String(rp, StandardCharsets.UTF_8);
        Log.i("Yazdir", "bulundu " + s.getServiceName() + " " + ev + " " + s.getPort());
        if (ev == null || !yol.matches("[A-Za-z0-9._~/%-]{0,120}")) return;
        try {
            js("yaziciBulundu", new JSONObject().put("ad", s.getServiceName()).put("adres", "ipp://" + ev.getHostAddress() + ":" + s.getPort() + "/" + yol));
        } catch (JSONException e) { throw new IllegalStateException(e); }
    }

    /** Yazıcı hem IPv6 hem IPv4 duyurabilir; IPv4 olanı seçer. */
    @SuppressWarnings("deprecation")
    private static InetAddress ipv4(NsdServiceInfo s) {
        if (Build.VERSION.SDK_INT >= 34) for (InetAddress a : s.getHostAddresses()) if (a instanceof Inet4Address) return a;
        return s.getHost() instanceof Inet4Address ? s.getHost() : null;
    }

    private static Ipp.Sayfa ac(byte[] j, int en, int boy) throws IOException {
        Bitmap b = BitmapFactory.decodeByteArray(j, 0, j.length);
        if (b == null) throw new IOException("resim");
        Bitmap k = b.getWidth() == en && b.getHeight() == boy ? b : Bitmap.createScaledBitmap(b, en, boy, true);
        int[] p = new int[en];
        return (y, r) -> {
            k.getPixels(p, 0, en, 0, y, en, 1);
            for (int x = 0, i = 0; x < en; x++) { r[i++] = (byte) (p[x] >> 16); r[i++] = (byte) (p[x] >> 8); r[i++] = (byte) p[x]; }
        };
    }

    /** Word, Excel ve metin: betik çalışmayan, internete çıkamayan ayrı bir sayfada dizilip PDF olur. */
    private void htmlPdf(String html, double en, double boy) {
        WebView g = new WebView(this);
        g.getSettings().setJavaScriptEnabled(false);
        g.getSettings().setAllowFileAccess(false);
        g.getSettings().setAllowContentAccess(false);
        g.getSettings().setBlockNetworkLoads(true);
        g.layout(0, 0, (int) (en * 4), (int) (boy * 4));
        boolean[] oldu = {false};
        Sayfalar.Son son = (f, h) -> {
            if (oldu[0]) return;
            oldu[0] = true;
            if (f == null) Log.w("Yazdir", "çevrilemedi " + h);
            js("pdfHazir", f == null ? "" : KOK + "uretilen/" + f.getName(), f == null ? "Belge çevrilemedi, tekrar dene." : "");
            web.post(g::destroy);
        };
        g.setWebViewClient(new WebViewClient() {
            @Override public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest r) { return "data".equals(r.getUrl().getScheme()) ? null : bos(403); }
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) { return true; }
            @Override public void onPageFinished(WebView v, String u) { if (!oldu[0]) web.postDelayed(() -> Sayfalar.pdf(g, en, boy, son), 300); }
        });
        g.loadDataWithBaseURL(null, html, "text/html", "utf-8", null);
        web.postDelayed(() -> son.bitti(null, "süre doldu"), 60_000);
    }

    private static final Pattern YAZICI = Pattern.compile("ipp://(?:\\d{1,3}\\.){3}\\d{1,3}:\\d{1,5}/[A-Za-z0-9._~/%-]{0,120}");

    private final class Kopru {
        private Ipp.Is is;

        @JavascriptInterface public void yaziciAra() { runOnUiThread(MainActivity.this::ara); }
        @JavascriptInterface public void yaziciAraDur() { runOnUiThread(MainActivity.this::araDur); }

        @JavascriptInterface public void yaziciSor(String a) {
            new Thread(() -> {
                JSONObject o = new JSONObject();
                try {
                    try {
                        if (!YAZICI.matcher(a).matches()) throw new Ipp.Hata("Yazıcının adresi hatalı.");
                        Ipp.Cevap c = new Ipp(a, null).sor();
                        o.put("ad", c.ilk("printer-make-and-model", c.ilk("printer-info", ""))).put("renk", !c.ilk("color-supported", "true").equals("false"))
                            .put("cift", c.hepsi("sides-supported").contains("two-sided-long-edge")).put("bicim", Ipp.bicim(c))
                            .put("kagitlar", new JSONArray(c.hepsi("media-supported"))).put("turler", new JSONArray(Ipp.colVar(c) ? c.hepsi("media-type-supported") : new ArrayList<>()))
                            .put("kaliteler", new JSONArray(c.hepsi("print-quality-supported"))).put("kenarsiz", Ipp.kenarsiz(c));
                    } catch (Ipp.Hata e) {
                        o.put("hata", e.getMessage());
                    } catch (IOException e) {
                        o.put("hata", "Yazıcıya ulaşılamadı. Açık mı, telefonla aynı WiFi'da mı bak.");
                    }
                } catch (JSONException e) { throw new IllegalStateException(e); }
                js("yaziciBilgi", a, o);
            }).start();
        }

        @JavascriptInterface public void wBasla(String j) throws JSONException {
            JSONObject o = new JSONObject(j);
            is = new Ipp.Is();
            is.ad = o.getString("ad"); is.kopya = Math.max(1, Math.min(50, o.getInt("kopya"))); is.sb = o.getBoolean("sb"); is.cift = o.getBoolean("cift");
            is.en = o.getDouble("en"); is.boy = o.getDouble("boy"); is.medya = o.getString("medya"); is.tur = o.getString("tur"); is.kalite = o.getInt("kalite"); is.kenarsiz = o.getBoolean("kenarsiz");
            veri = new ByteArrayOutputStream();
        }

        @JavascriptInterface public void wBitir(String tur) {
            if (tur.equals("pdf")) is.pdf = veri.toByteArray(); else is.sayfalar.add(veri.toByteArray());
            veri = new ByteArrayOutputStream();
        }

        @JavascriptInterface public void wGonder(String a) {
            Ipp.Is i = is;
            is = null; veri = null;
            if (!YAZICI.matcher(a).matches()) { olay("hata", "Yazıcının adresi hatalı."); return; }
            runOnUiThread(() -> web.setKeepScreenOn(true));
            new Thread(() -> {
                new Ipp(a, MainActivity.this::olay).yazdir(i, MainActivity::ac);
                runOnUiThread(() -> web.setKeepScreenOn(false));
            }).start();
        }

        @JavascriptInterface public void web() {
            runOnUiThread(() -> startActivityForResult(new Intent(MainActivity.this, Tarayici.class), 3));
        }

        @JavascriptInterface public void hBasla() { veri = new ByteArrayOutputStream(); }

        @JavascriptInterface public void hBitir(String j) throws JSONException {
            JSONObject o = new JSONObject(j);
            double en = o.getDouble("en"), boy = o.getDouble("boy");
            String html = new String(veri.toByteArray(), StandardCharsets.UTF_8);
            veri = null;
            runOnUiThread(() -> htmlPdf(html, en, boy));
        }

        private String id;
        private ByteArrayOutputStream veri;

        @JavascriptInterface public boolean eslesik() { return ayar.contains("sir"); }
        @JavascriptInterface public void coz() { ayar.edit().clear().apply(); }
        @JavascriptInterface public void hazir() { runOnUiThread(() -> { hazir = true; paylasilaniVer(); }); }

        @JavascriptInterface public boolean esles(String t) {
            Matcher m = KOD.matcher(t);
            if (!m.matches()) return false;
            ayar.edit().putString("adres", m.group(1)).putString("sir", m.group(2)).apply();
            return true;
        }

        @JavascriptInterface public void basla(String i) { id = i; veri = new ByteArrayOutputStream(); }
        @JavascriptInterface public void ekle(String b) { byte[] d = Base64.decode(b, Base64.DEFAULT); veri.write(d, 0, d.length); }

        @JavascriptInterface public void gonder() {
            String adres = ayar.getString("adres", ""), sir = ayar.getString("sir", ""), kimlik = id;
            byte[] d = veri.toByteArray();
            veri = null;
            runOnUiThread(() -> web.setKeepScreenOn(true));
            new Thread(() -> {
                new Gonderici(adres, sir, kimlik, MainActivity.this::olay).gonder(d);
                runOnUiThread(() -> web.setKeepScreenOn(false));
            }).start();
        }
    }
}
