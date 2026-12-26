package dene.paylas;

import android.app.Activity;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;

/** WhatsApp gibi davranır: kapalı bir depodaki PDF'i geçici izinle Yazdır'a paylaşır. */
public final class Paylas extends Activity {
    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        startActivity(new Intent(Intent.ACTION_SEND).setType("application/pdf").setPackage("io.github.aoidjfjf.yazdir")
            .putExtra(Intent.EXTRA_STREAM, Uri.parse("content://dene.paylas/1")).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION));
        finish();
    }
}
