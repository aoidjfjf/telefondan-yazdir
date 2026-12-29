# Telefondan Yazdır

Telefondan WiFi'lı ya da WiFi'sız yazıcıya fotoğraf, PDF, Word, Excel, web sayfası ve metin basar. Android ve iPhone uygulaması ile, WiFi'sız yazıcı için Windows programından oluşur.

- **[Bilgisayar programını indir](https://github.com/aoidjfjf/telefondan-yazdir/raw/main/indir/TelefondanYazdir.exe)** (Windows 10/11, 64 bit)
- **[Telefon uygulamasını indir](https://github.com/aoidjfjf/telefondan-yazdir/raw/main/indir/Yazdir.apk)** (Android 10 ve üstü)
- **[iPhone sayfası](https://aoidjfjf.github.io/telefondan-yazdir/)** (Safari'de aç, Paylaş, Ana Ekrana Ekle)

**WiFi'lı yazıcı (Android, bilgisayar gerekmez):** Uygulamada yazıcı kutusuna dokun, listeden seç ya da IP adresini yaz. Yazıcının IPP desteklemesi gerekir (AirPrint/Mopria yazan çoğu model).

**WiFi'sız yazıcı (bilgisayar üzerinden):**

1. `TelefondanYazdir.exe` dosyasını yazıcının bağlı olduğu bilgisayarda aç, yazıcıyı seç, "Test sayfası bas" ile dene.
2. Telefonda yazıcı kutusuna dokun, "bilgisayarla eşleştir" de, bilgisayardaki kare kodu okut. Bir kez yeter.
3. Dosyayı seç ya da başka uygulamadan Paylaş ile gönder, sayfada boyutunu ayarla, Yazdır'a bas.

Fotoğraf, PDF, Excel, metin ve web sayfası telefonda hazırlanır. Bilgisayar yolunda Word dosyası için bilgisayarda Word ya da LibreOffice gerekir; WiFi yazıcıda gerekmez.

## Dosyalar nereden geçiyor

Telefon ev ağındaysa dosya doğrudan bilgisayara gider. Değilse `sunucu/` klasöründeki aktarma sunucusundan geçer (Cloudflare Workers, ücretsiz pakette çalışır); veri telefonda AES-256-GCM ile şifrelenir, anahtar sadece kare koddadır. Bilgisayar işi alınca sunucudaki kopya silinir, alamazsa 3 saat sonra silinir. Sınır 60 MB. Sunucuya ulaşılamazsa yedek olarak ntfy.sh (sınır 18 MB), iPhone sayfasında ppng.io kullanılır. Bu yol paneldeki kutucuktan kapatılabilir.
Uygulamasız, tarayıcıdan ev ağında yazdırma şifresiz HTTP kullanır.

## Derleme

Aktarma sunucusu: `cd sunucu && npm install && npx wrangler dev` (deneme), `npx wrangler deploy` (yayın).

    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o TelefondanYazdir.exe .

Android uygulaması: `ANDROID_HOME` ayarlıyken `android/derle.sh Yazdir.apk`; Play Store paketi için `BUNDLETOOL=bundletool.jar android/derle.sh Yazdir.aab` (ikisi de imzasız üretir).

iPhone uygulaması (Mac, Xcode 26 ve xcodegen ile): `ios/hazirla.sh`, sonra `ios/Yazdir.xcodeproj` dosyasını aç. App Store'a yükleme: `.github/workflows/ios-yayin.yml`.

Mağaza metinleri ve görselleri: `magaza/`. [Gizlilik politikası](https://aoidjfjf.github.io/telefondan-yazdir/gizlilik.html)

## Kullanılan yazılımlar

- SumatraPDF 3.4.6 (GPLv3), değiştirilmeden gömülüdür: https://github.com/sumatrapdfreader/sumatrapdf
- fyne.io/systray (Apache 2.0), skip2/go-qrcode (MIT), golang.org/x/sys (BSD); lisansları `third_party` içinde.
- PDF.js 4.10 (Apache 2.0), jsQR 1.4 (Apache 2.0), docx-preview 0.4.1 (Apache 2.0), JSZip 3.10 (MIT), SheetJS 0.18.5 (Apache 2.0): `web/lib`
