import UIKit
import WebKit

/// Web görünümünü ve taranmış sayfaları PDF dosyasına çevirir.
enum Sayfalar {
    static let klasor: URL = {
        let k = FileManager.default.temporaryDirectory.appendingPathComponent("uretilen", isDirectory: true)
        try? FileManager.default.createDirectory(at: k, withIntermediateDirectories: true)
        return k
    }()

    static func temizle() {
        for f in (try? FileManager.default.contentsOfDirectory(at: klasor, includingPropertiesForKeys: nil)) ?? [] { try? FileManager.default.removeItem(at: f) }
    }

    /// Dosyayı saklar, arayüzün okuyacağı adresi döner.
    static func sakla(_ d: Data, _ uzanti: String) -> String? {
        let ad = UUID().uuidString.lowercased() + "." + uzanti
        do { try d.write(to: klasor.appendingPathComponent(ad)) } catch { return nil }
        return Adres.kok + "uretilen/" + ad
    }

    static func nokta(_ mm: Double) -> CGFloat { CGFloat(mm / 25.4 * 72) }

    private final class Cizer: UIPrintPageRenderer {
        let kagit: CGRect, ic: CGRect
        init(_ k: CGRect, _ i: CGRect) { kagit = k; ic = i }
        override var paperRect: CGRect { kagit }
        override var printableRect: CGRect { ic }
    }

    /// Ölçüler milimetre; kenar: üst, sağ, alt, sol. Yazdırma biçimleyicisi 1 CSS pikselini 1 nokta sayar; sayfa
    /// piksel ölçüsünde (96 dpi) dizilip çizerken 0,75 küçültülür, böylece 12 punto yazı kâğıtta 12 punto olur.
    static func pdf(_ w: WKWebView, en: Double, boy: Double, kenar k: [Double]) -> Data? {
        let o: CGFloat = 0.75
        func px(_ mm: Double) -> CGFloat { nokta(mm) / o }
        let buyuk = CGRect(x: 0, y: 0, width: px(en), height: px(boy)), kagit = CGRect(x: 0, y: 0, width: nokta(en), height: nokta(boy))
        let c = Cizer(buyuk, buyuk.inset(by: UIEdgeInsets(top: px(k[0]), left: px(k[3]), bottom: px(k[2]), right: px(k[1]))))
        c.addPrintFormatter(w.viewPrintFormatter(), startingAtPageAt: 0)
        let n = c.numberOfPages
        guard n > 0, n <= 500 else { return nil }
        c.prepare(forDrawingPages: NSRange(location: 0, length: n))
        return UIGraphicsPDFRenderer(bounds: kagit).pdfData { b in
            for i in 0..<n { b.beginPage(); b.cgContext.scaleBy(x: o, y: o); c.drawPage(at: i, in: buyuk) }
        }
    }

    static func pdf(resimler: [Data], en: Double, boy: Double) -> Data {
        let kagit = CGRect(x: 0, y: 0, width: nokta(en), height: nokta(boy))
        return UIGraphicsPDFRenderer(bounds: kagit).pdfData { b in
            for r in resimler { autoreleasepool { b.beginPage(); UIImage(data: r)?.draw(in: kagit) } }
        }
    }
}

/// Arayüz, uygulamanın içindeki dosyalardan bu adresle açılır; internetten sayfa yüklenmez.
final class Adres: NSObject, WKURLSchemeHandler {
    static let sema = "yazdir", kok = "yazdir://uygulama/"
    private static let turler = ["html": "text/html", "js": "text/javascript", "mjs": "text/javascript", "png": "image/png", "jpg": "image/jpeg", "pdf": "application/pdf"]

    func webView(_ w: WKWebView, start g: WKURLSchemeTask) {
        guard let u = g.request.url else { return }
        let p = u.pathComponents.filter { $0 != "/" }
        var f: URL?
        if !p.contains("..") {
            if p.first == "uretilen", p.count == 2 { f = Sayfalar.klasor.appendingPathComponent(p[1]) }
            else if !p.isEmpty { f = Bundle.main.resourceURL?.appendingPathComponent("www/" + p.joined(separator: "/")) }
        }
        let d = f.flatMap { try? Data(contentsOf: $0, options: .mappedIfSafe) }
        let tur = Self.turler[u.pathExtension.lowercased()] ?? "application/octet-stream"
        g.didReceive(HTTPURLResponse(url: u, statusCode: d == nil ? 404 : 200, httpVersion: "HTTP/1.1",
            headerFields: ["Content-Type": tur.hasPrefix("text") ? tur + "; charset=utf-8" : tur, "Content-Length": String(d?.count ?? 0), "Cache-Control": "no-store"])!)
        g.didReceive(d ?? Data())
        g.didFinish()
    }

    func webView(_ w: WKWebView, stop g: WKURLSchemeTask) { }
}
