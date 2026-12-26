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
import android.graphics.Color;
import android.net.Uri;
import android.os.Bundle;
import android.provider.OpenableColumns;
import android.util.Base64;
import android.util.Log;
import android.webkit.JavascriptInterface;
import android.webkit.PermissionRequest;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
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
        setContentView(web);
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
                boolean cok = p.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE;
                Intent i = new Intent(Intent.ACTION_GET_CONTENT).addCategory(Intent.CATEGORY_OPENABLE).setType(cok ? "*/*" : "image/*");
                if (cok) i.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true).putExtra(Intent.EXTRA_MIME_TYPES, new String[] {
                    "image/*", "application/pdf", "application/msword", "application/rtf", "text/rtf", "application/vnd.oasis.opendocument.text",
                    "application/vnd.openxmlformats-officedocument.wordprocessingml.document"});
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

    @Override public void onRequestPermissionsResult(int k, String[] p, int[] s) {
        if (k != 2 || kamera == null) return;
        if (s.length > 0 && s[0] == PackageManager.PERMISSION_GRANTED) kamera.grant(kamera.getResources()); else kamera.deny();
        kamera = null;
    }

    @Override protected void onActivityResult(int k, int sonuc, Intent d) {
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
        List<Uri> l = new ArrayList<>();
        if (Intent.ACTION_SEND.equals(i.getAction())) l.add(i.getParcelableExtra(Intent.EXTRA_STREAM));
        else if (Intent.ACTION_SEND_MULTIPLE.equals(i.getAction())) {
            ArrayList<Uri> x = i.getParcelableArrayListExtra(Intent.EXTRA_STREAM);
            if (x != null) l.addAll(x);
        }
        synchronized (paylasilan) { for (Uri u : l) if (u != null && "content".equals(u.getScheme())) paylasilan.add(u); }
    }

    private void paylasilaniVer() {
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

    private final class Kopru {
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
