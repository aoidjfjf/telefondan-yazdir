package io.github.aoidjfjf.yazdir;

import android.app.Activity;
import android.content.Intent;
import android.graphics.Bitmap;
import android.os.Bundle;
import android.text.InputType;
import android.view.Gravity;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputMethodManager;
import android.webkit.WebResourceRequest;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.Toast;
import java.net.URLEncoder;
import java.util.regex.Pattern;

/** Web sayfası basmak için küçük tarayıcı. Uygulamanın köprüsü bu sayfalara verilmez. */
public final class Tarayici extends Activity {
    private static final Pattern ADRES = Pattern.compile("(?i)(https?://)?[\\p{L}\\p{N}-]+(\\.[\\p{L}\\p{N}-]+)+(:\\d+)?([/?#].*)?");
    private static final String BOSLUK = "try{const s=new CSSStyleSheet();s.replaceSync('@page{margin:10mm}');document.adoptedStyleSheets=[...document.adoptedStyleSheets,s]}catch(e){}";
    private WebView web;
    private EditText adres;
    private Button bas;
    private ProgressBar cubuk;

    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        float d = getResources().getDisplayMetrics().density;
        int p = Math.round(8 * d);
        LinearLayout ust = new LinearLayout(this);
        ust.setGravity(Gravity.CENTER_VERTICAL);
        ust.setPadding(p, p, p, p / 2);
        Button kapat = new Button(this, null, android.R.attr.buttonBarButtonStyle);
        kapat.setText("Kapat");
        kapat.setOnClickListener(v -> finish());
        adres = new EditText(this);
        adres.setHint("Site adresi ya da arama");
        adres.setSingleLine(true);
        adres.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        adres.setImeOptions(EditorInfo.IME_ACTION_GO);
        adres.setSelectAllOnFocus(true);
        adres.setOnEditorActionListener((v, i, e) -> { git(adres.getText().toString().trim()); return true; });
        ust.addView(kapat);
        ust.addView(adres, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1));
        cubuk = new ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal);
        cubuk.setVisibility(ProgressBar.INVISIBLE);
        cubuk.setIndeterminate(true);
        web = new WebView(this);
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setDomStorageEnabled(true);
        web.getSettings().setAllowFileAccess(false);
        web.getSettings().setAllowContentAccess(false);
        web.getSettings().setBuiltInZoomControls(true);
        web.getSettings().setDisplayZoomControls(false);
        web.getSettings().setUseWideViewPort(true);
        web.getSettings().setLoadWithOverviewMode(true);
        web.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                String s = r.getUrl().getScheme();
                return !"https".equals(s) && !"http".equals(s);
            }
            @Override public void onPageStarted(WebView v, String u, Bitmap f) { adres.setText(u); cubuk.setVisibility(ProgressBar.VISIBLE); bas.setEnabled(false); }
            @Override public void onPageFinished(WebView v, String u) { cubuk.setVisibility(ProgressBar.INVISIBLE); bas.setEnabled(u != null && u.startsWith("http")); }
        });
        bas = new Button(this);
        bas.setText("Bu sayfayı yazdır");
        int[][] dal = {{android.R.attr.state_enabled}, {}};
        bas.setBackgroundTintList(new android.content.res.ColorStateList(dal, new int[] {0xff0f5c4d, 0x33808080}));
        bas.setTextColor(new android.content.res.ColorStateList(dal, new int[] {0xffffffff, 0xff808080}));
        bas.setAllCaps(false);
        bas.setEnabled(false);
        bas.setOnClickListener(v -> yazdir());
        LinearLayout hepsi = new LinearLayout(this);
        hepsi.setOrientation(LinearLayout.VERTICAL);
        hepsi.addView(ust);
        hepsi.addView(cubuk, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, Math.round(4 * d)));
        hepsi.addView(web, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1));
        LinearLayout.LayoutParams alt = new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, Math.round(56 * d));
        alt.setMargins(p, p / 2, p, p / 2);
        hepsi.addView(bas, alt);
        setContentView(MainActivity.kenarli(this, hepsi));
        MainActivity.geriTusu(this, this::geri);
        String u = getIntent().getStringExtra("adres");
        if (u != null) git(u); else adres.requestFocus();
    }

    private void git(String s) {
        if (s.isEmpty()) return;
        try {
            if (!ADRES.matcher(s).matches()) s = "https://www.google.com/search?q=" + URLEncoder.encode(s, "UTF-8");
            else if (!s.matches("(?i)https?://.*")) s = "https://" + s;
        } catch (java.io.UnsupportedEncodingException e) { throw new IllegalStateException(e); }
        ((InputMethodManager) getSystemService(INPUT_METHOD_SERVICE)).hideSoftInputFromWindow(adres.getWindowToken(), 0);
        web.requestFocus();
        web.loadUrl(s);
    }

    private void yazdir() {
        bas.setEnabled(false);
        cubuk.setVisibility(ProgressBar.VISIBLE);
        String ad = web.getTitle() == null || web.getTitle().isEmpty() ? "Web sayfası" : web.getTitle();
        web.evaluateJavascript(BOSLUK, x -> Sayfalar.pdf(web, 210, 297, (f, h) -> {
            if (f == null) {
                bas.setEnabled(true);
                cubuk.setVisibility(ProgressBar.INVISIBLE);
                Toast.makeText(this, "Bu sayfa çevrilemedi, tekrar dene.", Toast.LENGTH_LONG).show();
                return;
            }
            setResult(RESULT_OK, new Intent().putExtra("dosya", f.getName()).putExtra("ad", ad.length() > 80 ? ad.substring(0, 80) : ad));
            finish();
        }));
    }

    private void geri() { if (web.canGoBack()) web.goBack(); else finish(); }

    @SuppressWarnings("deprecation")
    @Override public void onBackPressed() { geri(); }

    @Override protected void onDestroy() { super.onDestroy(); web.destroy(); }
}
