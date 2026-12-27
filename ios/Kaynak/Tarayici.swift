import UIKit
import WebKit

/// Küçük tarayıcı: site açılır, "Bu sayfayı yazdır" onu PDF olarak düzenleyiciye verir.
final class Tarayici: UIViewController, UITextFieldDelegate, WKNavigationDelegate {
    private let son: (Data, String) -> Void
    private(set) var web: WKWebView!
    private let adres = UITextField(), bekle = UIActivityIndicatorView(style: .medium)
    private var bas: UIButton!, geri: UIButton!

    init(son: @escaping (Data, String) -> Void) { self.son = son; super.init(nibName: nil, bundle: nil) }
    required init?(coder: NSCoder) { nil }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = UIColor(named: "Zemin")
        let kapat = UIButton(type: .system, primaryAction: UIAction(title: "Kapat") { [weak self] _ in self?.dismiss(animated: true) })
        geri = UIButton(type: .system, primaryAction: UIAction(image: UIImage(systemName: "chevron.left")) { [weak self] _ in self?.web.goBack() })
        geri.accessibilityLabel = "Önceki sayfa"
        geri.isEnabled = false
        adres.placeholder = "Site adresi ya da arama"
        adres.borderStyle = .roundedRect
        adres.keyboardType = .webSearch
        adres.autocapitalizationType = .none
        adres.autocorrectionType = .no
        adres.returnKeyType = .go
        adres.clearButtonMode = .whileEditing
        adres.delegate = self
        let ust = UIStackView(arrangedSubviews: [kapat, geri, adres, bekle])
        ust.spacing = 10
        ust.alignment = .center
        for b in [kapat, geri!, bekle] as [UIView] { b.setContentHuggingPriority(.required, for: .horizontal); b.setContentCompressionResistancePriority(.required, for: .horizontal) }
        web = WKWebView()
        web.navigationDelegate = self
        web.allowsBackForwardNavigationGestures = true
        var c = UIButton.Configuration.filled()
        c.title = "Bu sayfayı yazdır"
        c.buttonSize = .large
        bas = UIButton(configuration: c, primaryAction: UIAction { [weak self] _ in self?.yazdir() })
        bas.isEnabled = false
        for v in [ust, web, bas] as [UIView] { v.translatesAutoresizingMaskIntoConstraints = false; view.addSubview(v) }
        let s = view.safeAreaLayoutGuide
        NSLayoutConstraint.activate([
            ust.topAnchor.constraint(equalTo: s.topAnchor, constant: 6), ust.leadingAnchor.constraint(equalTo: s.leadingAnchor, constant: 12), ust.trailingAnchor.constraint(equalTo: s.trailingAnchor, constant: -12), ust.heightAnchor.constraint(equalToConstant: 44),
            web.topAnchor.constraint(equalTo: ust.bottomAnchor, constant: 6), web.leadingAnchor.constraint(equalTo: s.leadingAnchor), web.trailingAnchor.constraint(equalTo: s.trailingAnchor),
            bas.topAnchor.constraint(equalTo: web.bottomAnchor, constant: 8), bas.leadingAnchor.constraint(equalTo: s.leadingAnchor, constant: 16), bas.trailingAnchor.constraint(equalTo: s.trailingAnchor, constant: -16), bas.bottomAnchor.constraint(equalTo: s.bottomAnchor, constant: -8),
        ])
        adres.becomeFirstResponder()
    }

    func textFieldShouldReturn(_ t: UITextField) -> Bool { git(t.text ?? ""); return true }

    func git(_ s: String) {
        let s = s.trimmingCharacters(in: .whitespaces)
        if s.isEmpty { return }
        adres.resignFirstResponder()
        var u: URL?
        if s.range(of: #"^(https?://)?[^\s/]+\.[^\s/]{2,}(/\S*)?$"#, options: [.regularExpression, .caseInsensitive]) != nil { u = URL(string: s.lowercased().hasPrefix("http") ? s : "https://" + s) }
        if u == nil { var k = URLComponents(string: "https://www.google.com/search")!; k.queryItems = [URLQueryItem(name: "q", value: s)]; u = k.url }
        if let u { web.load(URLRequest(url: u)) }
    }

    func yazdir() {
        guard let d = Sayfalar.pdf(web, en: 210, boy: 297, kenar: [10, 10, 10, 10]) else {
            let u = UIAlertController(title: nil, message: "Bu sayfa çevrilemedi, tekrar dene.", preferredStyle: .alert)
            u.addAction(UIAlertAction(title: "Tamam", style: .default))
            return present(u, animated: true)
        }
        let ad = web.title.flatMap { $0.isEmpty ? nil : String($0.prefix(80)) } ?? "Web sayfası"
        dismiss(animated: true) { self.son(d, ad) }
    }

    func webView(_ w: WKWebView, decidePolicyFor a: WKNavigationAction) async -> WKNavigationActionPolicy {
        ["https", "http", "about"].contains(a.request.url?.scheme ?? "") ? .allow : .cancel
    }
    func webView(_ w: WKWebView, didStartProvisionalNavigation n: WKNavigation!) { bekle.startAnimating(); bas.isEnabled = false }
    func webView(_ w: WKWebView, didCommit n: WKNavigation!) { adres.text = w.url?.absoluteString }
    func webView(_ w: WKWebView, didFinish n: WKNavigation!) { bekle.stopAnimating(); bas.isEnabled = true; geri.isEnabled = w.canGoBack }
    func webView(_ w: WKWebView, didFail n: WKNavigation!, withError e: Error) { bekle.stopAnimating(); bas.isEnabled = w.url != nil }
    func webView(_ w: WKWebView, didFailProvisionalNavigation n: WKNavigation!, withError e: Error) {
        bekle.stopAnimating()
        if (e as NSError).code == NSURLErrorCancelled { return }
        w.loadHTMLString("<meta name=viewport content='width=device-width'><p style='font:17px -apple-system;padding:20px'>Bu sayfa açılamadı. Adresi ve interneti kontrol et.</p>", baseURL: nil)
    }
}
