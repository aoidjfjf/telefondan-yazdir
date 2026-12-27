import AVFoundation
import UIKit

/// Bilgisayardaki kare kodu okur.
final class KodOkuyucu: UIViewController, AVCaptureMetadataOutputObjectsDelegate {
    private let oturum = AVCaptureSession(), son: (String) -> Void
    private var katman: AVCaptureVideoPreviewLayer?
    private var bitti = false

    init(son: @escaping (String) -> Void) { self.son = son; super.init(nibName: nil, bundle: nil) }
    required init?(coder: NSCoder) { nil }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black
        let y = UILabel()
        y.text = "Bilgisayardaki kare kodu göster"
        y.textColor = .white
        y.font = .preferredFont(forTextStyle: .headline)
        y.numberOfLines = 0
        y.textAlignment = .center
        let k = UIButton(type: .system, primaryAction: UIAction(title: "Kapat") { [weak self] _ in self?.dismiss(animated: true) })
        k.tintColor = .white
        k.titleLabel?.font = .preferredFont(forTextStyle: .headline)
        for v in [y, k] as [UIView] { v.translatesAutoresizingMaskIntoConstraints = false; view.addSubview(v) }
        let s = view.safeAreaLayoutGuide
        NSLayoutConstraint.activate([
            y.topAnchor.constraint(equalTo: s.topAnchor, constant: 24), y.leadingAnchor.constraint(equalTo: s.leadingAnchor, constant: 24), y.trailingAnchor.constraint(equalTo: s.trailingAnchor, constant: -24),
            k.bottomAnchor.constraint(equalTo: s.bottomAnchor, constant: -16), k.centerXAnchor.constraint(equalTo: s.centerXAnchor), k.heightAnchor.constraint(greaterThanOrEqualToConstant: 48),
        ])
        let c = AVCaptureMetadataOutput()
        guard let d = AVCaptureDevice.default(for: .video), let g = try? AVCaptureDeviceInput(device: d), oturum.canAddInput(g), oturum.canAddOutput(c) else { y.text = "Kamera açılamadı."; return }
        oturum.addInput(g)
        oturum.addOutput(c)
        c.setMetadataObjectsDelegate(self, queue: .main)
        c.metadataObjectTypes = [.qr]
        let l = AVCaptureVideoPreviewLayer(session: oturum)
        l.videoGravity = .resizeAspectFill
        view.layer.insertSublayer(l, at: 0)
        katman = l
        DispatchQueue.global(qos: .userInitiated).async { self.oturum.startRunning() }
    }

    override func viewDidLayoutSubviews() { super.viewDidLayoutSubviews(); katman?.frame = view.bounds }
    override func viewDidDisappear(_ a: Bool) { super.viewDidDisappear(a); DispatchQueue.global().async { self.oturum.stopRunning() } }

    func metadataOutput(_ o: AVCaptureMetadataOutput, didOutput l: [AVMetadataObject], from c: AVCaptureConnection) {
        guard !bitti, let t = (l.first as? AVMetadataMachineReadableCodeObject)?.stringValue else { return }
        bitti = true
        dismiss(animated: true) { self.son(t) }
    }
}
