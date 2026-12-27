package io.github.aoidjfjf.yazdir;

import java.awt.*;
import java.awt.image.BufferedImage;
import java.io.*;
import java.nio.file.*;
import javax.imageio.ImageIO;

/** IppDene ipp://localhost:8501/ipp/print kopya sb cift [belge.pdf] */
public final class IppDene {
    static byte[] sayfa(int no) throws IOException {
        BufferedImage b = new BufferedImage(2480, 3508, BufferedImage.TYPE_INT_RGB);
        Graphics2D g = b.createGraphics();
        g.setColor(Color.WHITE); g.fillRect(0, 0, 2480, 3508);
        g.setPaint(new GradientPaint(0, 300, Color.RED, 2480, 1500, Color.BLUE)); g.fillRect(236, 354, 1181, 1772); // 20,30 mm -> 100x150 mm
        g.setColor(Color.BLACK); for (int i = 0; i < no; i++) g.fillOval(300 + i * 300, 2500, 200, 200);
        ByteArrayOutputStream o = new ByteArrayOutputStream(); ImageIO.write(b, "jpg", o); return o.toByteArray();
    }
    public static void main(String[] a) throws Exception {
        Ipp.Is is = new Ipp.Is();
        is.kopya = Integer.parseInt(a[1]); is.sb = a[2].equals("1"); is.cift = a[3].equals("1");
        for (int i = 1; i <= 3; i++) is.sayfalar.add(sayfa(i));
        if (a.length > 4) is.pdf = Files.readAllBytes(Path.of(a[4]));
        String[] son = {""};
        new Ipp(a[0], (t, m) -> { if (!m.contains("%")) System.out.println("OLAY " + t + " " + m); son[0] = t; }).yazdir(is, (j, en, boy) -> {
            BufferedImage k = ImageIO.read(new ByteArrayInputStream(j)), b = new BufferedImage(en, boy, BufferedImage.TYPE_INT_RGB);
            b.createGraphics().drawImage(k, 0, 0, en, boy, null);
            int[] p = new int[en];
            return (y, r) -> { b.getRGB(0, y, en, 1, p, 0, en); for (int x = 0; x < en; x++) { r[3 * x] = (byte) (p[x] >> 16); r[3 * x + 1] = (byte) (p[x] >> 8); r[3 * x + 2] = (byte) p[x]; } };
        });
        System.exit(son[0].equals("tamam") ? 0 : 1);
    }
}
