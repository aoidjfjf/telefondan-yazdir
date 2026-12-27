package android.print;

import android.os.Bundle;
import android.os.CancellationSignal;
import android.os.ParcelFileDescriptor;

/** WebView içeriğini, yazdırma penceresi açmadan dosyaya PDF olarak yazar. (Geri çağrı sınıfları bu pakette kurulabiliyor.) */
public final class PdfYaz {
    public interface Son { void bitti(String hata); }

    private PdfYaz() { }

    public static void yaz(PrintDocumentAdapter a, PrintAttributes o, ParcelFileDescriptor f, Son son) {
        a.onStart();
        a.onLayout(null, o, new CancellationSignal(), new PrintDocumentAdapter.LayoutResultCallback() {
            @Override public void onLayoutFinished(PrintDocumentInfo i, boolean d) {
                a.onWrite(new PageRange[] {PageRange.ALL_PAGES}, f, new CancellationSignal(), new PrintDocumentAdapter.WriteResultCallback() {
                    @Override public void onWriteFinished(PageRange[] p) { a.onFinish(); son.bitti(p.length > 0 ? null : "boş"); }
                    @Override public void onWriteFailed(CharSequence h) { a.onFinish(); son.bitti(String.valueOf(h)); }
                    @Override public void onWriteCancelled() { a.onFinish(); son.bitti("iptal"); }
                });
            }
            @Override public void onLayoutFailed(CharSequence h) { a.onFinish(); son.bitti(String.valueOf(h)); }
            @Override public void onLayoutCancelled() { a.onFinish(); son.bitti("iptal"); }
        }, new Bundle());
    }
}
