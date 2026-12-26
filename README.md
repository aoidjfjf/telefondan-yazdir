# Telefondan Yazdır

WiFi'si olmayan USB yazıcıya, aynı ağdaki telefondan çıktı gönderir. Windows 10/11 (64 bit).

**[Programı indir](https://github.com/aoidjfjf/telefondan-yazdir/raw/main/indir/TelefondanYazdir.exe)**

1. İndirdiğin `TelefondanYazdir.exe` dosyasını yazıcının bağlı olduğu bilgisayarda aç.
2. Açılan panelden yazıcıyı seç, "Test sayfası bas" ile dene.
3. Telefonun kamerasıyla kare kodu okut, dosyayı seç, Yazdır'a bas.

Fotoğraf ve PDF doğrudan basılır. Word dosyası için bilgisayarda Word ya da LibreOffice gerekir.
Telefon bağlanamazsa paneldeki "Güvenlik duvarına izin ekle" düğmesini kullan.

Dosyalar internete çıkmaz, ev ağında şifresiz HTTP ile gider ve basıldıktan sonra silinir.

## Derleme

    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o TelefondanYazdir.exe .

## Kullanılan yazılımlar

- SumatraPDF 3.4.6 (GPLv3), değiştirilmeden gömülüdür: https://github.com/sumatrapdfreader/sumatrapdf
- fyne.io/systray (Apache 2.0), skip2/go-qrcode (MIT), golang.org/x/sys (BSD); lisansları `third_party` içinde.
