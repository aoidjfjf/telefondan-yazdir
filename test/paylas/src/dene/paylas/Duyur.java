package dene.paylas;

import android.app.Activity;
import android.net.nsd.*;
import android.os.Bundle;

/** WiFi yazıcı gibi _ipp._tcp duyurusu yapar. */
public final class Duyur extends Activity {
    private static final class L implements NsdManager.RegistrationListener {
        @Override public void onRegistrationFailed(NsdServiceInfo s, int k) { }
        @Override public void onUnregistrationFailed(NsdServiceInfo s, int k) { }
        @Override public void onServiceRegistered(NsdServiceInfo s) { android.util.Log.i("Yazdir", "duyuruldu " + s.getServiceName()); }
        @Override public void onServiceUnregistered(NsdServiceInfo s) { }
    }
    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        for (String ad : new String[] {"Deneme Yazıcısı 2720", "Ofis L3250"}) {
        NsdServiceInfo s = new NsdServiceInfo();
        s.setServiceName(ad); s.setServiceType("_ipp._tcp"); s.setPort(ad.startsWith("Ofis") ? 8632 : 8631); s.setAttribute("rp", "ipp/print");
        ((NsdManager) getApplicationContext().getSystemService(NSD_SERVICE)).registerService(s, NsdManager.PROTOCOL_DNS_SD, new L());
        }
    }
}
