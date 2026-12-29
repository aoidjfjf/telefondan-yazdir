import CryptoKit
import Foundation
import Network

/// İşi şifreler; önce ev ağından, olmazsa internetten bilgisayara yollar. (Android'deki Gonderici ile aynı kurallar.)
final class Gonderici: NSObject, URLSessionTaskDelegate {
    typealias Olay = (_ tur: String, _ mesaj: String) -> Void
    struct Hata: Error {
        let mesaj: String, ulasilamadi: Bool
        init(_ m: String, ulasilamadi u: Bool = false) { mesaj = m; ulasilamadi = u }
        static func buyuk(_ mb: Int) -> Hata { Hata("Dosya internetten göndermek için çok büyük (en fazla \(mb) MB). Evde WiFi'dan gönder ya da daha az sayfa seç.") }
    }
    private struct Durum { let durum, hata: String }

    /// Kendi sunucumuz; ulaşılamazsa ya da bilgisayardaki program eskiyse yedek kullanılır.
    static var sunucu = "https://yazdir.ovelioapp.com"
    static let yedek = "https://ntfy.sh", parca = 1_900_000, enCok = 60_000_000, yedekEnCok = 18_000_000
    private let adres, sir, id: String
    private let olay: Olay
    private let kilit = NSLock()
    private var gelen: [Durum] = []
    private var yuzde = (yazi: "", once: 0, toplam: 1, eski: -1)

    init(adres: String, sir: String, id: String, olay: @escaping Olay) { self.adres = adres; self.sir = sir; self.id = id; self.olay = olay }

    static func turet(_ sir: String, _ ne: String) -> Data { Data(SHA256.hash(data: Data("telefondan-yazdir|\(ne)|\(sir)".utf8))) }
    static func kanal(_ sir: String, _ ne: String) -> String { "yz" + turet(sir, ne).prefix(20).map { String(format: "%02x", $0) }.joined() }
    static func kilitle(_ sir: String, _ tur: String, _ d: Data) throws -> Data {
        guard let k = try AES.GCM.seal(d, using: SymmetricKey(data: turet(sir, "sifre")), authenticating: Data(tur.utf8)).combined else { throw Hata("Dosya şifrelenemedi.") }
        return k
    }
    static func ac(_ sir: String, _ tur: String, _ k: Data) throws -> Data {
        try AES.GCM.open(AES.GCM.SealedBox(combined: k), using: SymmetricKey(data: turet(sir, "sifre")), authenticating: Data(tur.utf8))
    }

    /// Sonunda tam bir kez "tamam", "beklemede" ya da "hata" olayı verir.
    func gonder(_ d: Data) async {
        do {
            let kutu = try Self.kilitle(sir, "istek", d)
            if try await evden(kutu) { return }
            if kutu.count > Self.enCok { throw Hata.buyuk(60) }
            olay("ilerleme", "İnternete bağlanılıyor…")
            if await hazir() {
                do { try await internetten(Self.sunucu, kutu); return }
                catch let h as Hata where h.ulasilamadi { }   // yedekten denenir; aynı kimlikli iş iki kez basılmaz
            }
            if kutu.count > Self.yedekEnCok { throw Hata.buyuk(18) }
            try await internetten(Self.yedek, kutu)
        } catch let h as Hata {
            olay("hata", h.mesaj)
        } catch {
            olay("hata", "Gönderilemedi. İnternet bağlantını kontrol et.")
        }
    }

    private func coz(_ satir: String) -> Durum? {
        guard let k = Data(base64Encoded: satir.trimmingCharacters(in: .whitespacesAndNewlines)), let d = try? Self.ac(sir, "cevap", k),
              let j = try? JSONSerialization.jsonObject(with: d) as? [String: Any], j["id"] as? String == id else { return nil }
        return Durum(durum: j["durum"] as? String ?? "", hata: j["hata"] as? String ?? "")
    }

    private func bitir(_ d: Durum) {
        if d.durum == "tamam" { olay("tamam", "") } else { olay("hata", d.hata.isEmpty ? "Yazdırılamadı." : d.hata) }
    }

    func urlSession(_ s: URLSession, task: URLSessionTask, didSendBodyData n: Int64, totalBytesSent t: Int64, totalBytesExpectedToSend: Int64) {
        kilit.lock()
        let y = min(100, 100 * (yuzde.once + Int(t)) / yuzde.toplam), yeni = y != yuzde.eski, yazi = yuzde.yazi
        yuzde.eski = y
        kilit.unlock()
        if yeni { olay("ilerleme", "\(yazi)… %\(y)") }
    }

    func urlSession(_ s: URLSession, task: URLSessionTask, willPerformHTTPRedirection r: HTTPURLResponse, newRequest: URLRequest) async -> URLRequest? { nil }

    private func sayac(_ yazi: String, _ once: Int, _ toplam: Int) { kilit.lock(); yuzde = (yazi, once, max(1, toplam), -1); kilit.unlock() }

    /// Bilgisayar bu ağda mı? Değilse beklemeden internete geçilir.
    private static func ulasir(_ u: URL) async -> Bool {
        guard let h = u.host, let p = NWEndpoint.Port(rawValue: UInt16(clamping: u.port ?? 80)) else { return false }
        let c = NWConnection(host: NWEndpoint.Host(h), port: p, using: .tcp), q = DispatchQueue(label: "ulas")
        return await withCheckedContinuation { k in
            nonisolated(unsafe) var bitti = false
            @Sendable func son(_ v: Bool) { if bitti { return }; bitti = true; c.stateUpdateHandler = nil; c.cancel(); k.resume(returning: v) }
            c.stateUpdateHandler = { s in
                switch s { case .ready: son(true); case .failed, .cancelled: son(false); default: break }
            }
            c.start(queue: q)
            q.asyncAfter(deadline: .now() + 2.5) { son(false) }
        }
    }

    private func evden(_ kutu: Data) async throws -> Bool {
        guard let u = URL(string: adres + "/api/kutu"), await Self.ulasir(u) else { return false }
        var r = URLRequest(url: u, timeoutInterval: 360)
        r.httpMethod = "POST"
        r.httpBody = kutu
        sayac("WiFi'dan gönderiliyor", 0, kutu.count)
        var alindi = false
        do {
            let o = URLSession(configuration: .ephemeral)
            defer { o.invalidateAndCancel() }
            let (akis, c) = try await o.bytes(for: r, delegate: self)
            guard (c as? HTTPURLResponse)?.statusCode == 200 else { return false }
            for try await s in akis.lines {
                guard let d = coz(s) else { continue }
                if d.durum == "alindi" { alindi = true; olay("ilerleme", "Yazıcıya aktarılıyor…") } else { bitir(d); return true }
            }
        } catch {
            // aşağıda internetten denenir; aynı kimlikli iş iki kez basılmaz
        }
        if alindi { throw Hata("Dosya gitti ama sonucu öğrenemedim. Yazıcıya bak.") }
        return false
    }

    /// Bilgisayar kendi sunucumuzu dinliyor mu ya da son bir haftada dinledi mi?
    private func hazir() async -> Bool {
        guard let u = URL(string: Self.sunucu + "/" + Self.kanal(sir, "istek") + "/durum"),
              let (d, c) = try? await URLSession.shared.data(for: URLRequest(url: u, timeoutInterval: 6)), (c as? HTTPURLResponse)?.statusCode == 200,
              let j = try? JSONSerialization.jsonObject(with: d) as? [String: Any] else { return false }
        return j["acik"] as? Bool == true || Date().timeIntervalSince1970 * 1000 - (j["gordu"] as? Double ?? 0) < 7 * 86_400_000
    }

    private func internetten(_ kok: String, _ kutu: Data) async throws {
        let dinle = Task { await self.dinleCevap(kok) }
        defer { dinle.cancel() }
        guard let hedef = URL(string: kok + "/" + Self.kanal(sir, "istek")) else { return }
        let n = (kutu.count + Self.parca - 1) / Self.parca
        for i in 0..<n {
            let bas = i * Self.parca
            var r = URLRequest(url: hedef, timeoutInterval: 60)
            r.httpMethod = "PUT"
            r.setValue("\(id)-\(i)-\(n).bin", forHTTPHeaderField: "Filename")
            r.setValue("no", forHTTPHeaderField: "X-Firebase")
            r.setValue("application/octet-stream", forHTTPHeaderField: "Content-Type")
            for deneme in 0... {
                var kod = -1
                sayac("İnternetten gönderiliyor", bas, kutu.count)
                do {
                    let (_, c) = try await URLSession.shared.upload(for: r, from: kutu.subdata(in: bas..<min(kutu.count, bas + Self.parca)), delegate: self)
                    kod = (c as? HTTPURLResponse)?.statusCode ?? -1
                } catch {
                    if deneme >= 2 { throw Hata("Gönderilemedi. İnternet bağlantını kontrol et.", ulasilamadi: true) }
                }
                if kod == 200 { break }
                if kod == 413 || kod == 429 && deneme >= 2 { throw Hata("Aradaki sunucunun ücretsiz sınırı doldu. Biraz sonra dene ya da evde WiFi'dan gönder.", ulasilamadi: true) }
                if deneme >= 2 { throw Hata("Aradaki sunucu cevap vermiyor (\(kod)). Biraz sonra tekrar dene.", ulasilamadi: true) }
                try await Task.sleep(nanoseconds: kod == 429 ? 6_000_000_000 : 2_000_000_000)
            }
        }
        olay("ilerleme", "Bilgisayarın alması bekleniyor…")
        var d = await bekle(40)
        if d?.durum == "alindi" {
            olay("ilerleme", "Yazıcıya aktarılıyor…")
            d = await bekle(360)
            if d == nil { throw Hata("Dosya gitti ama sonucu öğrenemedim. Yazıcıya bak.") }
        }
        if let d { bitir(d) } else { olay("beklemede", "Gönderildi ama bilgisayar cevap vermiyor. 3 saat içinde açılırsa basılır, tekrar gönderme.") }
    }

    private func bekle(_ sn: Double) async -> Durum? {
        let son = Date().addingTimeInterval(sn)
        while Date() < son {
            if let d = siradaki() { return d }
            try? await Task.sleep(nanoseconds: 200_000_000)
        }
        return nil
    }

    private func siradaki() -> Durum? { kilit.lock(); defer { kilit.unlock() }; return gelen.isEmpty ? nil : gelen.removeFirst() }
    private func koy(_ d: Durum) { kilit.lock(); gelen.append(d); kilit.unlock() }

    private func dinleCevap(_ kok: String) async {
        guard let u = URL(string: kok + "/" + Self.kanal(sir, "cevap") + "/json?since=10m") else { return }
        var son = ""
        while !Task.isCancelled {
            do {
                let (akis, c) = try await URLSession.shared.bytes(for: URLRequest(url: u, timeoutInterval: 70))
                if (c as? HTTPURLResponse)?.statusCode == 200 {
                    for try await s in akis.lines {
                        guard let j = try? JSONSerialization.jsonObject(with: Data(s.utf8)) as? [String: Any], j["event"] as? String == "message",
                              let d = coz(j["message"] as? String ?? "") else { continue }
                        // yeniden bağlanınca eski satırlar tekrar gelebilir
                        if d.durum == son || !son.isEmpty && d.durum == "alindi" { continue }
                        son = d.durum
                        koy(d)
                    }
                }
            } catch { }   // yeniden bağlan
            try? await Task.sleep(nanoseconds: 3_000_000_000)
        }
    }
}
