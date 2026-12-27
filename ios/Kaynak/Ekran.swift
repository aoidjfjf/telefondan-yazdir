import AVFoundation
import UIKit
import UniformTypeIdentifiers
import VisionKit
import WebKit

final class Ekran: UIViewController, WKScriptMessageHandler, WKUIDelegate, WKNavigationDelegate, UIPrintInteractionControllerDelegate, VNDocumentCameraViewControllerDelegate {
    private struct Is { var ad = "Belge", sb = false, cift = false, en = 210.0, boy = 297.0, pdf: Data?, resimler: [Data] = [] }

    private(set) var web: WKWebView!
    private var cevirici: Cevirici?
    private var hazir = false, bekleyen: [[String: String]] = []
    private var is_ = Is(), veri = Data(), id = ""
    private let ayar = UserDefaults.standard
    /// Testte yazdırma penceresi açılmaz, hazırlanan dosya buraya düşer.
    var denemeBaski: ((Data) -> Void)?

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = UIColor(named: "Zemin")
        Sayfalar.temizle()
        let a = WKWebViewConfiguration()
        a.setURLSchemeHandler(Adres(), forURLScheme: Adres.sema)
        a.allowsInlineMediaPlayback = true
        let betik = Bundle.main.url(forResource: "Kopru", withExtension: "js").flatMap { try? String(contentsOf: $0, encoding: .utf8) } ?? ""
        a.userContentController.addUserScript(WKUserScript(source: betik.replacingOccurrences(of: "ESLESIK", with: ayar.string(forKey: "sir") == nil ? "false" : "true"), injectionTime: .atDocumentStart, forMainFrameOnly: true))
        a.userContentController.add(self, name: "yerel")
        web = WKWebView(frame: .zero, configuration: a)
        web.uiDelegate = self
        web.navigationDelegate = self
        web.isOpaque = false
        web.backgroundColor = view.backgroundColor
        web.scrollView.backgroundColor = view.backgroundColor
        web.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(web)
        let s = view.safeAreaLayoutGuide
        NSLayoutConstraint.activate([web.topAnchor.constraint(equalTo: s.topAnchor), web.bottomAnchor.constraint(equalTo: s.bottomAnchor), web.leadingAnchor.constraint(equalTo: s.leadingAnchor), web.trailingAnchor.constraint(equalTo: s.trailingAnchor)])
        web.load(URLRequest(url: URL(string: Adres.kok + "phone.html")!))
    }

    private func js(_ f: String, _ a: Any...) {
        guard let d = try? JSONSerialization.data(withJSONObject: a), let j = String(data: d, encoding: .utf8) else { return }
        DispatchQueue.main.async { self.web.evaluateJavaScript("window.\(f)(...\(j))") }
    }

    private func olay(_ tur: String, _ mesaj: String) { js("yerelOlay", tur, mesaj) }

    /// "Şununla aç" / Paylaş ile gelen dosyalar.
    func al(_ l: [URL]) {
        for u in l where u.isFileURL {
            let izin = u.startAccessingSecurityScopedResource()
            defer { if izin { u.stopAccessingSecurityScopedResource() } }
            guard let d = try? Data(contentsOf: u), let y = Sayfalar.sakla(d, u.pathExtension.isEmpty ? "bin" : u.pathExtension) else { continue }
            bekleyen.append(["ad": u.lastPathComponent, "tur": UTType(filenameExtension: u.pathExtension)?.preferredMIMEType ?? "", "url": y])
        }
        ver()
    }

    private func ver() {
        guard hazir, !bekleyen.isEmpty else { return }
        js("dosyaGeldi", bekleyen)
        bekleyen = []
    }

    // MARK: - Arayüzden gelen istekler

    func userContentController(_ c: WKUserContentController, didReceive m: WKScriptMessage) {
        guard m.frameInfo.isMainFrame, m.frameInfo.securityOrigin.protocol == Adres.sema, let a = m.body as? [Any], let ne = a.first as? String else { return }
        let s = a.count > 1 ? a[1] as? String ?? "" : ""
        let j = (s.hasPrefix("{") ? try? JSONSerialization.jsonObject(with: Data(s.utf8)) as? [String: Any] : nil) ?? [:]
        func mm(_ k: String, _ v: Double) -> Double { min(1200, max(20, j[k] as? Double ?? v)) }
        switch ne {
        case "hazir": hazir = true; ver()
        case "coz": ayar.removeObject(forKey: "adres"); ayar.removeObject(forKey: "sir")
        case "esles":
            let p = s.components(separatedBy: "/#")
            if p.count == 2, let k = p[1].split(separator: ".").last { ayar.set(p[0], forKey: "adres"); ayar.set(String(k), forKey: "sir") }
        case "basla": id = s; veri = Data()
        case "ekle": if let d = Data(base64Encoded: s) { veri.append(d) }
        case "gonder": gonder()
        case "wBasla":
            is_ = Is(ad: j["ad"] as? String ?? "Belge", sb: j["sb"] as? Bool ?? false, cift: j["cift"] as? Bool ?? false, en: mm("en", 210), boy: mm("boy", 297))
            veri = Data()
        case "wBitir": if s == "pdf" { is_.pdf = veri } else { is_.resimler.append(veri) }; veri = Data()
        case "wGonder": yazdir()
        case "hBasla": veri = Data()
        case "hBitir":
            let html = String(decoding: veri, as: UTF8.self)
            veri = Data()
            cevirici = Cevirici(view, html, en: mm("en", 210), boy: mm("boy", 297), kenar: (j["kenar"] as? [Double]).flatMap { $0.count == 4 ? $0 : nil } ?? [10, 10, 10, 10]) { [weak self] d in
                self?.cevirici = nil
                let u = d.flatMap { Sayfalar.sakla($0, "pdf") }
                self?.js("pdfHazir", u ?? "", u == nil ? "Belge çevrilemedi, tekrar dene." : "")
            }
        case "web":
            let t = Tarayici { [weak self] d, ad in
                if let u = Sayfalar.sakla(d, "pdf") { self?.js("dosyaGeldi", [["ad": ad, "tur": "application/pdf", "url": u]]) }
            }
            t.modalPresentationStyle = .fullScreen
            present(t, animated: true)
        case "tara": tara()
        case "qr": qr()
        default: break
        }
    }

    private func gonder() {
        guard let adres = ayar.string(forKey: "adres"), let sir = ayar.string(forKey: "sir") else { return olay("hata", "Önce bilgisayarla eşleştir.") }
        let d = veri, g = Gonderici(adres: adres, sir: sir, id: id) { [weak self] t, m in self?.olay(t, m) }
        veri = Data()
        UIApplication.shared.isIdleTimerDisabled = true
        var arka = UIBackgroundTaskIdentifier.invalid
        arka = UIApplication.shared.beginBackgroundTask { UIApplication.shared.endBackgroundTask(arka); arka = .invalid }
        Task {
            await g.gonder(d)
            UIApplication.shared.isIdleTimerDisabled = false
            if arka != .invalid { UIApplication.shared.endBackgroundTask(arka) }
        }
    }

    // MARK: - AirPrint

    private func yazdir() {
        let i = is_, d = i.pdf ?? Sayfalar.pdf(resimler: i.resimler, en: i.en, boy: i.boy)
        is_.pdf = nil
        is_.resimler = []
        if let t = denemeBaski { t(d); return olay("tamam", "") }
        guard UIPrintInteractionController.isPrintingAvailable, UIPrintInteractionController.canPrint(d) else { return olay("hata", "Bu telefonda yazdırma kapalı.") }
        let k = UIPrintInteractionController.shared, b = UIPrintInfo(dictionary: nil)
        b.jobName = i.ad
        b.outputType = min(i.en, i.boy) < 130 && !i.sb ? .photo : i.sb ? .grayscale : .general
        b.duplex = i.cift ? .longEdge : .none
        k.printInfo = b
        k.delegate = self
        k.printingItem = d
        let son: UIPrintInteractionController.CompletionHandler = { [weak self] _, tamam, hata in
            if tamam { self?.olay("tamam", "") } else { self?.olay("hata", hata == nil ? "Yazdırma iptal edildi." : "Yazdırılamadı: " + hata!.localizedDescription) }
        }
        let oldu = traitCollection.userInterfaceIdiom == .pad
            ? k.present(from: CGRect(x: view.bounds.midX, y: view.bounds.maxY - 60, width: 1, height: 1), in: view, animated: true, completionHandler: son)
            : k.present(animated: true, completionHandler: son)
        if !oldu { olay("hata", "Yazdırma penceresi açılamadı, tekrar dene.") }
    }

    func printInteractionController(_ c: UIPrintInteractionController, choosePaper l: [UIPrintPaper]) -> UIPrintPaper {
        UIPrintPaper.bestPaper(forPageSize: CGSize(width: Sayfalar.nokta(is_.en), height: Sayfalar.nokta(is_.boy)), withPapersFrom: l)
    }

    // MARK: - Kamera

    private func uyar(_ t: String) {
        let u = UIAlertController(title: nil, message: t, preferredStyle: .alert)
        u.addAction(UIAlertAction(title: "Tamam", style: .default))
        present(u, animated: true)
    }

    private func kamera(_ f: @escaping () -> Void) {
        AVCaptureDevice.requestAccess(for: .video) { v in
            DispatchQueue.main.async { if v { f() } else { self.uyar("Kamera izni kapalı. Ayarlar > Yazdır > Kamera'dan aç.") } }
        }
    }

    private func tara() {
        guard VNDocumentCameraViewController.isSupported else { return uyar("Bu cihazda belge tarama yok.") }
        kamera {
            let t = VNDocumentCameraViewController()
            t.delegate = self
            self.present(t, animated: true)
        }
    }

    func documentCameraViewController(_ c: VNDocumentCameraViewController, didFinishWith s: VNDocumentCameraScan) {
        c.dismiss(animated: true)
        var l: [String] = []
        for i in 0..<s.pageCount { autoreleasepool { if let d = s.imageOfPage(at: i).jpegData(compressionQuality: 0.9), let u = Sayfalar.sakla(d, "jpg") { l.append(u) } } }
        js("taramaGeldi", l)
    }
    func documentCameraViewControllerDidCancel(_ c: VNDocumentCameraViewController) { c.dismiss(animated: true) }
    func documentCameraViewController(_ c: VNDocumentCameraViewController, didFailWithError e: Error) { c.dismiss(animated: true) { self.uyar("Tarama açılamadı, tekrar dene.") } }

    private func qr() {
        kamera {
            let o = KodOkuyucu { [weak self] t in self?.js("qrGeldi", t) }
            self.present(o, animated: true)
        }
    }

    // MARK: - Web görünümü

    func webView(_ w: WKWebView, decidePolicyFor a: WKNavigationAction) async -> WKNavigationActionPolicy {
        a.request.url?.scheme == Adres.sema ? .allow : .cancel
    }

    func webViewWebContentProcessDidTerminate(_ w: WKWebView) { hazir = false; w.reload() }

    func webView(_ w: WKWebView, runJavaScriptConfirmPanelWithMessage m: String, initiatedByFrame f: WKFrameInfo) async -> Bool {
        await withCheckedContinuation { k in
            let u = UIAlertController(title: nil, message: m, preferredStyle: .alert)
            u.addAction(UIAlertAction(title: "Vazgeç", style: .cancel) { _ in k.resume(returning: false) })
            u.addAction(UIAlertAction(title: "Evet", style: .default) { _ in k.resume(returning: true) })
            present(u, animated: true)
        }
    }
}

/// Belgeyi, betik çalıştırmayan ve internete çıkamayan gizli bir görünümde PDF yapar.
final class Cevirici: NSObject, WKNavigationDelegate {
    private var web: WKWebView?
    private var son: ((Data?) -> Void)?
    private let en, boy: Double, kenar: [Double]
    private static let kapali = "[" + ["https?", "wss?", "ftp", "file"].map { "{\"trigger\":{\"url-filter\":\"^\($0):\"},\"action\":{\"type\":\"block\"}}" }.joined(separator: ",") + "]"

    init(_ ust: UIView, _ html: String, en: Double, boy: Double, kenar: [Double], son: @escaping (Data?) -> Void) {
        self.en = en; self.boy = boy; self.kenar = kenar; self.son = son
        super.init()
        WKContentRuleListStore.default().compileContentRuleList(forIdentifier: "kapali", encodedContentRuleList: Self.kapali) { [weak self, weak ust] l, h in
            guard let self, let ust, let l else { NSLog("Yazdir kural: %@", String(describing: h)); self?.bit(nil); return }
            let a = WKWebViewConfiguration()
            a.websiteDataStore = .nonPersistent()
            a.defaultWebpagePreferences.allowsContentJavaScript = false
            a.userContentController.add(l)
            let w = WKWebView(frame: CGRect(x: 0, y: 0, width: Sayfalar.nokta(en), height: Sayfalar.nokta(boy)), configuration: a)
            w.navigationDelegate = self
            w.isUserInteractionEnabled = false
            ust.insertSubview(w, at: 0)
            self.web = w
            w.loadHTMLString(html, baseURL: nil)
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 60) { [weak self] in self?.bit(nil) }
    }

    private func bit(_ d: Data?) { web?.removeFromSuperview(); web = nil; let s = son; son = nil; s?(d) }

    func webView(_ w: WKWebView, didFinish n: WKNavigation!) {
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) { [weak self] in
            guard let self, let w = self.web else { return }
            self.bit(Sayfalar.pdf(w, en: self.en, boy: self.boy, kenar: self.kenar))
        }
    }
    func webView(_ w: WKWebView, didFail n: WKNavigation!, withError e: Error) { bit(nil) }
    func webView(_ w: WKWebView, didFailProvisionalNavigation n: WKNavigation!, withError e: Error) { bit(nil) }
}
