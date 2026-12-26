package dene.paylas;

import android.content.*;
import android.content.res.AssetFileDescriptor;
import android.database.*;
import android.net.Uri;
import java.io.*;

public final class Depo extends ContentProvider {
    @Override public boolean onCreate() { return true; }
    @Override public String getType(Uri u) { return "application/pdf"; }
    @Override public Cursor query(Uri u, String[] p, String s, String[] a, String o) {
        MatrixCursor c = new MatrixCursor(new String[] {"_display_name"});
        c.addRow(new Object[] {"Ödev çıktısı.pdf"});
        return c;
    }
    @Override public AssetFileDescriptor openAssetFile(Uri u, String m) throws FileNotFoundException {
        try { return getContext().getAssets().openFd("p.pdf"); } catch (IOException e) { throw new FileNotFoundException(e.toString()); }
    }
    @Override public Uri insert(Uri u, ContentValues v) { return null; }
    @Override public int delete(Uri u, String s, String[] a) { return 0; }
    @Override public int update(Uri u, ContentValues v, String s, String[] a) { return 0; }
}
