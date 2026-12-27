# Yayınlama adımları

## Google Play

1. play.google.com/console adresinde geliştirici hesabı aç (tek seferlik 25 dolar, kimlik doğrulaması ister).
2. "Uygulama oluştur": ad, dil Türkçe, uygulama, ücretsiz.
3. `metinler.md` içindeki yazıları ve `play` klasöründeki görselleri mağaza girişine koy. İkon: `ikon-512.png`, öne çıkan görsel: `one-cikan-gorsel-1024x500.png`.
4. "Uygulama içeriği" bölümündeki soruları doldur; cevap önerileri `metinler.md` içinde.
5. Test ve yayınla > Kapalı test: `TelefondanYazdir-1.0.0.aab` dosyasını yükle. "Play uygulama imzalama"yı kabul et.
6. Yeni kişisel hesapta Google, üretime geçmeden önce en az 12 kişinin 14 gün kesintisiz kapalı testte kalmasını istiyor. 12 e-posta ekle, test bağlantısını yolla.
7. 14 gün dolunca "Üretime erişim için başvur".

Güncelleme çıkarırken aynı imza anahtarı gerekir (`imza-anahtari.zip`). Kaybetme, kimseye verme.

## App Store

1. developer.apple.com/programs adresinde üye ol (yılda 99 dolar). İnternetten başvurulur; Apple bazı başvurularda kimliği bir iPhone, iPad ya da Mac'teki Apple Developer uygulamasıyla doğrulatır, o adımda bir tanıdığın cihazı gerekebilir.
2. appstoreconnect.apple.com > Uygulamalar > Yeni: ad "Telefondan Yazdır", dil Türkçe, paket kimliği `com.telefondanyazdir.app` (önce developer.apple.com > Identifiers bölümünde aynı kimliği oluştur), SKU `telefondan-yazdir`.
3. App Store Connect > Kullanıcılar ve Erişim > Entegrasyonlar: "Admin" yetkili bir API anahtarı oluştur, .p8 dosyasını indir (bir kez indirilir).
4. GitHub'da bu deponun Settings > Secrets and variables > Actions bölümüne dört değer gir: `APPLE_TEAM_ID`, `ASC_KEY_ID`, `ASC_ISSUER_ID`, `ASC_KEY_P8` (dosyanın içindeki yazının tamamı). Bunları sohbete yazma.
5. GitHub > Actions > "App Store'a yükle" > Run workflow. Uygulama derlenir ve App Store Connect'e gider. Mac gerekmez.
6. TestFlight'tan bir iPhone'da dene, `metinler.md` ve `ios` klasöründeki görsellerle sayfayı doldur, incelemeye gönder.

Bu yükleme adımı Apple hesabı olmadan denenemedi; ilk çalıştırmada küçük bir düzeltme gerekebilir.
