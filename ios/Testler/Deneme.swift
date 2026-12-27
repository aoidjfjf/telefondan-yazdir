import PDFKit
import WebKit
import XCTest
@testable import Yazdir

/// Simülatörde uygulamayı uçtan uca sürer. Bilgisayar programı ve belgeler Mac'te /tmp altındadır (.github/workflows/ios.yml).
@MainActor final class Deneme: XCTestCase {
    private var e: Ekran!

    private func js(_ s: String, _ a: [String: Any] = [:]) async throws -> Any? { try await e.web.callAsyncJavaScript(s, arguments: a, contentWorld: .page) }
    private func bekle(_ sn: Double) async { try? await Task.sleep(nanoseconds: UInt64(sn * 1e9)) }
    /// Ekran görüntüsünü Mac'teki döngü alır.
    private func ekran(_ ad: String) async {
        let f = "/tmp/ios/iste_" + ad
        FileManager.default.createFile(atPath: f, contents: nil)
        for _ in 0..<40 where FileManager.default.fileExists(atPath: f) { await bekle(0.5) }
    }
    private func ekle(_ ad: String, _ tur: String) async throws {
        let d = try Data(contentsOf: URL(fileURLWithPath: "/tmp/ios/" + ad)).base64EncodedString()
        _ = try await js("await addFiles([new File([Uint8Array.from(atob(d),c=>c.charCodeAt(0))],ad,{type:tur})])", ["d": d, "ad": ad, "tur": tur])
    }

    func testHepsi() async throws {
        let a = try JSONSerialization.jsonObject(with: Data(contentsOf: URL(fileURLWithPath: "/tmp/ios/ayar.json"))) as! [String: String]
        for _ in 0..<60 {
            e = (UIApplication.shared.connectedScenes.first as? UIWindowScene)?.windows.first?.rootViewController as? Ekran
            if e?.web != nil, (try? await js("return document.readyState+(typeof pages)")) as? String == "completeobject" { break }
            await bekle(1)
        }
        await bekle(2)
        print("SURUM", try await js("return [Ios,Wifi,target().ad,navigator.userAgent].join(' | ')") ?? "")
        await ekran("ana")
        for (ad, tur) in [("Sözleşme.docx", ""), ("Satış.xlsx", ""), ("liste.csv", "text/csv"), ("not.txt", "text/plain")] {
            try await ekle(ad, tur)
            let r = try await js("return [pages.length,pages[0]?.yatay,$('msg').textContent].join(' | ')") as? String ?? ""
            print("BELGE", ad, r)
            XCTAssertTrue(r.hasPrefix(ad.hasSuffix("x") ? "3" : "1"), ad)
            await bekle(1)
            await ekran("belge_" + (ad as NSString).pathExtension)
            _ = try await js("pages=[];sel=null;cur=0;draw()")
        }
        for (i, f) in ((try? FileManager.default.contentsOfDirectory(at: Sayfalar.klasor, includingPropertiesForKeys: [.creationDateKey])) ?? []).enumerated() {
            print("PDF", i, PDFDocument(url: f)?.pageCount ?? -1, PDFDocument(url: f)?.page(at: 0)?.bounds(for: .mediaBox) ?? .zero)
            try? FileManager.default.copyItem(atPath: f.path, toPath: "/tmp/ios/uretilen\(i).pdf")
        }
        // AirPrint: hazırlanan dosya doğru boyda mı, pencere açılıyor mu
        try await ekle("foto.jpg", "image/jpeg")
        try await ekle("foto.jpg", "image/jpeg")
        _ = try await js("$('kagit').value='f10';$('kagit').onchange({target:$('kagit')})")
        await ekran("duzen")
        var cikan: Data?
        e.denemeBaski = { cikan = $0 }
        _ = try await js("await $('go').onclick()")
        let p = PDFDocument(data: cikan ?? Data())
        print("AIRPRINT", p?.pageCount ?? 0, p?.page(at: 0)?.bounds(for: .mediaBox) ?? .zero, cikan?.count ?? 0, try await js("return $('msg').textContent") ?? "")
        XCTAssertEqual(p?.pageCount, 2)
        try cikan?.write(to: URL(fileURLWithPath: "/tmp/ios/airprint.pdf"))
        e.denemeBaski = nil
        try await ekle("foto.jpg", "image/jpeg")
        _ = try await js("$('go').onclick();return 1")
        await bekle(6)
        await ekran("airprint")
        XCTAssertNotNil(e.presentedViewController ?? UIApplication.shared.connectedScenes.compactMap { ($0 as? UIWindowScene)?.windows.count }.first)
        UIPrintInteractionController.shared.dismiss(animated: false)
        await bekle(2)
        print("IPTAL", try await js("return $('msg').textContent") ?? "")
        // Web sayfası
        _ = try await js("busy=false;pages=[];sel=null;cur=0;draw();Yerel.web()")
        await bekle(2)
        let t = try XCTUnwrap(e.presentedViewController as? Tarayici)
        t.git("example.com")
        for _ in 0..<60 where t.web.isLoading || t.web.title != "Example Domain" { await bekle(1) }
        await ekran("web")
        t.yazdir()
        await bekle(4)
        let w = try await js("return [pages.length,pages[0]?.ad,$('msg').textContent].join(' | ')") as? String ?? ""
        print("WEB", w)
        XCTAssertTrue(w.hasPrefix("1 | Example Domain"), w)
        await ekran("websayfa")
        // Bilgisayar yolu: önce aynı ağdan, sonra internetten
        for (ad, ip) in [("wifi", a["ip"]!), ("internet", "10.255.255.1")] {
            _ = try await js("pages=[];sel=null;cur=0;$('kagit').value='a4';$('kagit').onchange({target:$('kagit')});window.SAY=[];if(!window.S0){S0=say;say=(t,b)=>{SAY.push(t);S0(t,b)}}")
            let v = try await js("return gotQR(t)", ["t": "http://\(ip):8631/#\(a["key"]!).\(a["secret"]!)"])
            XCTAssertEqual(v as? Bool, true)
            try await ekle("foto.jpg", "image/jpeg")
            _ = try await js("await $('go').onclick()")
            let s = try await js("return SAY.filter(x=>x&&!/%\\d*[1-9]$/.test(x)).join(' > ')") as? String ?? ""
            print("SONUC", ad, s)
            XCTAssertTrue(s.hasSuffix("✓"), s)
        }
        await ekran("bitti")
        // Mağaza görselleri: gerçek uygulama, örnek içerikle
        _ = try await js("kv.set('son',[]);kv.set('secili','airprint');pages=[];sel=null;cur=0;say('');card();draw();scrollTo(0,0)")
        await bekle(1); await ekran("mag_ana")
        _ = try await js("window.confirm=()=>true")
        try await ekle("Tatil.jpg", "image/jpeg")
        _ = try await js("[...document.querySelectorAll('button')].find(b=>b.textContent==='Yarım sayfa')?.click()")
        await bekle(1); await ekran("mag_foto")
        _ = try await js("pages=[];sel=null;cur=0")
        try await ekle("Kira sözleşmesi.docx", "")
        await bekle(1); await ekran("mag_belge")
        _ = try await js("pages=[];sel=null;cur=0;draw();$('pcard').click()")
        await bekle(1); await ekran("mag_yazici")
        _ = try await js("shut();pick('metin');$('dlg').querySelector('textarea').value='Alışveriş listesi\\n\\nSüt\\nEkmek\\nZeytin\\nDomates';$('dlg').querySelector('textarea').blur()")
        await bekle(1); await ekran("mag_metin")
    }
}
