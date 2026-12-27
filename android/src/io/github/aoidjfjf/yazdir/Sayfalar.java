package io.github.aoidjfjf.yazdir;

import android.content.Context;
import android.os.ParcelFileDescriptor;
import android.print.PdfYaz;
import android.print.PrintAttributes;
import android.webkit.WebView;
import java.io.File;
import java.io.IOException;

/** WebView'i PDF dosyasına çeviren ortak kısım. */
final class Sayfalar {
    interface Son { void bitti(File f, String hata); }

    private Sayfalar() { }

    static File klasor(Context c) {
        File k = new File(c.getCacheDir(), "uretilen");
        k.mkdirs();
        return k;
    }

    static void temizle(Context c) {
        File[] l = klasor(c).listFiles();
        if (l != null) for (File f : l) f.delete();
    }

    private static int mil(double mm) { return (int) Math.round(mm / 25.4 * 1000); }

    /** Ölçüler milimetre. Boşluklar sayfanın kendi @page kuralından gelir: PrintAttributes boşluklarını WebView sürümleri farklı yorumluyor. */
    static void pdf(WebView w, double en, double boy, Son son) {
        PrintAttributes o = new PrintAttributes.Builder()
            .setMediaSize(new PrintAttributes.MediaSize("kagit", "kagit", mil(en), mil(boy)))
            .setResolution(new PrintAttributes.Resolution("r", "r", 300, 300))
            .setColorMode(PrintAttributes.COLOR_MODE_COLOR)
            .setMinMargins(PrintAttributes.Margins.NO_MARGINS).build();
        try {
            File f = File.createTempFile("belge", ".pdf", klasor(w.getContext()));
            ParcelFileDescriptor d = ParcelFileDescriptor.open(f, ParcelFileDescriptor.MODE_READ_WRITE | ParcelFileDescriptor.MODE_TRUNCATE);
            PdfYaz.yaz(w.createPrintDocumentAdapter("belge"), o, d, h -> {
                try { d.close(); } catch (IOException e) { /* yazıldı zaten */ }
                son.bitti(h == null && f.length() > 0 ? f : null, h);
            });
        } catch (IOException | RuntimeException e) {
            son.bitti(null, String.valueOf(e));
        }
    }
}
