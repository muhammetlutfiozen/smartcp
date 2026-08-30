# Smart CP

WHMCS'in yerini alan hosting kontrol paneli ve onunla birlikte gelen iki personel
uygulaması. Üçü de aynı API'yi konuştuğu için tek depoda tutuluyor: sunucu
sözleşmesi değiştiğinde istemciler aynı commit'te güncelleniyor.

```
                    ┌─────────────────────────────┐
   Müşteri paneli ──┤                             ├── PostgreSQL / MySQL / SQLite
                    │                             │
   Yönetim paneli ──┤   Smart CP API   (Go 1.25)  ├── Sunucu modülleri   (cPanel, Plesk, Proxmox…)
                    │                             ├── Kayıt firmaları    (Namecheap, Enom…)
   iOS uygulaması ──┤                             ├── Ödeme yöntemleri   (iyzico, PayTR, Stripe…)
                    │                             ├── Bildirim kanalları (Slack, Telegram, SMS…)
 Android uygulaması─┤                             ├── Eklentiler         (lisans, proje, rapor)
                    └─────────────────────────────┘
```

## Depodaki üç proje

| Dizin | Nedir | Teknoloji |
|---|---|---|
| [`smartcp-web/`](smartcp-web) | API, yönetim paneli, müşteri paneli ve tanıtım sayfası | Go 1.25 (chi, GORM) + React 19, Vite, Tailwind v4 |
| [`Smart CP/`](Smart%20CP) | iOS personel uygulaması | SwiftUI, iOS 26.5+ |
| [`SmartCP/`](SmartCP) | Android personel uygulaması | Kotlin 2.2, Jetpack Compose, minSdk 24 |

Ayrıntılı özellik listesi, WHMCS aktarımı, yapılandırma ve üretime alma adımları
için: **[smartcp-web/README.md](smartcp-web/README.md)**.

## Hızlı başlangıç

### Sunucu ve paneller

```bash
cd smartcp-web
cp .env.example .env          # JWT_SECRET ve APP_ENCRYPTION_KEY doldurulmalı
make setup                    # bağımlılıklar + şema + başlangıç verisi
make dev                      # API + panel: http://localhost:8080
```

`make help` bütün hedefleri listeler: `make test`, `make lint`, `make cron`,
`make whmcs-import` ve diğerleri.

### Mobil uygulamalar

Her ikisi de yönetim hesapları içindir ve WHMCS'in kendi uygulamasındaki gibi
**site adresi + (kullanıcı adı/parola ya da API token)** ile bağlanır. API
token'ı panelde *Ayarlar → API anahtarları* bölümünden üretilir; hesapta iki
adımlı doğrulama açıksa mobil giriş için token yöntemi kullanılır.

```bash
open "Smart CP/Smart CP.xcodeproj"      # iOS — Xcode 26.5 ile geliştirildi
cd SmartCP && ./gradlew assembleDebug   # Android; cihaz/emülatör varsa installDebug
```

Uygulamalar pano, siparişler (onayla/iptal), destek talepleri (yanıt, dahili
not, yanıtla-ve-kapat), müşteriler ve faturalar ekranlarını içerir.

## Testler

```bash
cd smartcp-web && make test                      # Go birim + HTTP testleri
cd smartcp-web/web && npx tsc -b                 # arayüz tip denetimi
cd SmartCP && ./gradlew testDebugUnitTest        # Android
xcodebuild -project "Smart CP/Smart CP.xcodeproj" -scheme "Smart CP" \
  -destination 'platform=iOS Simulator,name=iPhone 17 Pro' test   # iOS
```

Mobil taraftaki bir kısım test, `http://localhost:8099` üzerinde çalışan bir
Smart CP kurulumuna bağlanıp modellerin sunucunun gerçekten gönderdiği yanıtla
eşleştiğini doğrular; sunucu ayakta değilse bu testler hata vermek yerine
atlanır.

## Lisans doğrulama ucu

Lisans Yöneticisi eklentisi etkinleştirildiğinde, müşterinin yazılımı anahtarını
şu uçtan doğrular:

```bash
curl -X POST https://panel.ornek.com/api/v1/license/check \
  -H 'Content-Type: application/json' \
  -d '{"key":"SCP-XXXX-XXXX-XXXX","domain":"musteri.com"}'
```

İlk doğrulama anahtarı çağıran alan adına bağlar; sonraki çağrılar bağlı alan
adlarından gelmelidir.
