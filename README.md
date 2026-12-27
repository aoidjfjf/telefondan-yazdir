# Telefondan Yazdır

WiFi'si olmayan USB yazıcıya, aynı ağdaki telefondan çıktı gönderir. Windows 10/11 (64 bit).

- **[Bilgisayar programını indir](https://github.com/aoidjfjf/telefondan-yazdir/raw/main/indir/TelefondanYazdir.exe)** (Windows 10/11, 64 bit)
- **[Telefon uygulamasını indir](https://github.com/aoidjfjf/telefondan-yazdir/raw/main/indir/Yazdir.apk)** (Android 10 ve üstü)
- **[iPhone sayfası](https://aoidjfjf.github.io/telefondan-yazdir/)** (Safari'de aç, Paylaş, Ana Ekrana Ekle)

**WiFi'lı yazıcı (Android, bilgisayar gerekmez):** Uygulamada yazıcı kutusuna dokun, listeden seç ya da IP adresini yaz. Yazıcının IPP desteklemesi gerekir (AirPrint/Mopria yazan çoğu model).

**WiFi'sız yazıcı (bilgisayar üzerinden):**

1. `TelefondanYazdir.exe` dosyasını yazıcının bağlı olduğu bilgisayarda aç, yazıcıyı seç, "Test sayfası bas" ile dene.
2. Telefonda yazıcı kutusuna dokun, "bilgisayarla eşleştir" de, bilgisayardaki kare kodu okut. Bir kez yeter.
3. Dosyayı seç ya da başka uygulamadan Paylaş ile gönder, sayfada boyutunu ayarla, Yazdır'a bas.

Fotoğraf ve PDF doğrudan basılır. Word dosyası için bilgisayarda Word ya da LibreOffice gerekir.

## Dosyalar nereden geçiyor

Telefon ev ağındaysa dosya doğrudan bilgisayara gider. Değilse herkese açık ntfy.sh sunucusu üzerinden aktarılır; oradan geçen veri telefonda AES-256-GCM ile şifrelenir, anahtar sadece kare koddadır. Sunucudaki kopya yaklaşık 3 saat sonra silinir. İnternet yolunda sınır 18 MB. iPhone sayfası ntfy.sh yerine ppng.io (Piping Server) kullanır: aynı şekilde şifreler, sunucu dosyayı saklamaz, bilgisayar o an açık olmalıdır; sınır 60 MB. Bu yol paneldeki kutucuktan kapatılabilir.
Uygulamasız, tarayıcıdan ev ağında yazdırma şifresiz HTTP kullanır.

## Derleme

    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o TelefondanYazdir.exe .

Android uygulaması: `ANDROID_HOME` ayarlıyken `android/derle.sh Yazdir.apk` (imzasız üretir).

## Kullanılan yazılımlar

- SumatraPDF 3.4.6 (GPLv3), değiştirilmeden gömülüdür: https://github.com/sumatrapdfreader/sumatrapdf
- fyne.io/systray (Apache 2.0), skip2/go-qrcode (MIT), golang.org/x/sys (BSD); lisansları `third_party` içinde.
- PDF.js 4.10 (Apache 2.0) ve jsQR 1.4 (Apache 2.0): `web/lib`
