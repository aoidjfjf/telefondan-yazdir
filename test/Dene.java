package io.github.aoidjfjf.yazdir;

import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;

/** Uygulamanın gönderme kodunu masaüstünde dener: Dene adres sır dosya.pdf */
public final class Dene {
    public static void main(String[] a) throws Exception {
        byte[] pdf = Files.readAllBytes(Path.of(a[2]));
        String id = "dene" + Long.toString(System.nanoTime(), 36);
        byte[] h = ("{\"id\":\"" + id + "\",\"zaman\":" + System.currentTimeMillis() + ",\"ad\":\"dene.pdf\",\"kopya\":1,\"parcalar\":[{\"ad\":\"dene.pdf\",\"boyut\":" + pdf.length + "}]}").getBytes(StandardCharsets.UTF_8);
        if (System.getenv("YZ_SUNUCU") != null) Gonderici.sunucu = System.getenv("YZ_SUNUCU");
        String[] son = {""};
        new Gonderici(a[0], a[1], id, (t, m) -> { if (!t.equals("ilerleme") || !m.contains("%")) System.out.println("OLAY " + t + " " + m); son[0] = t; })
            .gonder(ByteBuffer.allocate(4 + h.length + pdf.length).putInt(h.length).put(h).put(pdf).array());
        System.exit(son[0].equals("tamam") ? 0 : 1);
    }
}
