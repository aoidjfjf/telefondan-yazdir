package dene.paylas;

import android.app.Activity;
import android.net.nsd.*;
import android.os.Bundle;

/** WiFi yazıcı gibi _ipp._tcp duyurusu yapar. */
public final class Duyur extends Activity {
    private static final NsdManager.RegistrationListener L = new NsdManager.RegistrationListener() {
        @Override public void onRegistrationFailed(NsdServiceInfo s, int k) { }
        @Override public void onUnregistrationFailed(NsdServiceInfo s, int k) { }
        @Override public void onServiceRegistered(NsdServiceInfo s) { }
        @Override public void onServiceUnregistered(NsdServiceInfo s) { }
    };
    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        NsdServiceInfo s = new NsdServiceInfo();
        s.setServiceName("Deneme Yazıcısı 2720"); s.setServiceType("_ipp._tcp"); s.setPort(8631); s.setAttribute("rp", "ipp/print");
        ((NsdManager) getApplicationContext().getSystemService(NSD_SERVICE)).registerService(s, NsdManager.PROTOCOL_DNS_SD, L);
    }
}
