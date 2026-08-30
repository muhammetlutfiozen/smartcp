# Smart CP

Modern, Go ile yazılmış hosting kontrol paneli. WHMCS'in tüm işlevlerini karşılar,
mevcut bir WHMCS kurulumundan tek komutla veri aktarımı yapar.

Tek ikili dosya olarak dağıtılır: PHP, Composer veya web sunucusu eklentisi gerekmez.

```
   Müşteri Paneli   ─┐
                     ├─→  Smart CP API (Go)  ─→  PostgreSQL / MySQL / SQLite
   Yönetim Paneli   ─┘            │
                                  ├─→  Sunucu modülleri   (cPanel, Plesk, Proxmox…)
                                  ├─→  Kayıt firmaları    (Namecheap, Enom…)
                                  ├─→  Ödeme yöntemleri   (iyzico, PayTR, Stripe…)
                                  └─→  Bildirim kanalları (Slack, Telegram, SMS…)
```

---

## İçindekiler

- [Özellikler](#özellikler)
- [Modüller](#modüller)
- [Hızlı başlangıç](#hızlı-başlangıç)
- [WHMCS'den aktarım](#whmcsden-aktarım)
- [Mimari](#mimari)
- [Yapılandırma](#yapılandırma)
- [Otomasyon](#otomasyon)
- [Komut satırı](#komut-satırı)
- [Üretime alma](#üretime-alma)
- [Geliştirme](#geliştirme)

---

## Özellikler

### Müşteri ve satış
- Müşteri hesapları, alt hesaplar ve iletişim kayıtları, izin bazlı erişim
- Müşteri grupları ve grup bazlı indirimler
- Çok kalemli sepet: yapılandırılabilir seçenekler, ek hizmetler, alan adı ve
  hosting aynı siparişte; promosyon kodu ve vergi önizlemesi
- Teklif (proforma) yönetimi: hazırlama, müşteriye iletme, tek tıkla faturaya çevirme
- Dolandırıcılık kontrolü (MaxMind minFraud veya yerel kural motoru)
- Ortaklık (affiliate) programı: referans takibi, komisyon, ödeme talepleri

### Faturalama
- Otomatik yenileme faturaları, oransal (pro-rata) hesaplama
- Çoklu para birimi, otomatik kur güncelleme (TCMB/ECB referans kurları)
- KDV ve iki seviyeli, bileşik olabilen vergi kuralları — ülke ve şehir bazında
- Dahil / hariç vergi modeli, vergi muafiyeti
- Kayıtlı kartlarla otomatik tahsilat, akıllı tekrar deneme
- Kısmi ödeme, bakiye (kredi) yönetimi, iade (gateway veya bakiyeye)
- Gecikme bedeli, kademeli ödeme hatırlatmaları, tahsilat takibi

### Sağlama (provisioning)
- Sunucu grupları ve doldurma stratejileri (en boş / sırayla / rastgele)
- Otomatik kurulum, askıya alma, sonlandırma, paket değişimi
- Kaynak kullanımı senkronizasyonu (disk, trafik)
- Tek tıkla panel girişi (SSO), VPS için güç yönetimi ve konsol
- Başarısız işlemler için üstel geri çekilmeli yeniden deneme kuyruğu

### Alan adları
- Kayıt, transfer, yenileme; toplu uygunluk sorgulama
- İsim sunucusu, DNS kaydı, WHOIS iletişim ve gizlilik koruması yönetimi
- EPP kodu alma, transfer kilidi
- Kayıt firmasıyla otomatik senkronizasyon, süre dolum uyarıları
- Kayıt firmasından toplu fiyat listesi aktarımı

### Destek
- Departmanlı destek sistemi, dahili notlar, hazır yanıtlar, dosya ekleri
- Otomatik yükseltme (escalation) kuralları, otomatik kapatma, talep birleştirme
- Bilgi bankası, duyurular, indirmeler, ağ durumu sayfası
- Müşteri memnuniyet değerlendirmesi

### Sistem
- Rol tabanlı yetkilendirme — 51 ayrı izin
- İki adımlı doğrulama (TOTP + kurtarma kodları), oturum kilitleme
- Tüm kimlik bilgileri AES-256-GCM ile şifrelenmiş saklama
- Eksiksiz denetim günlüğü, modül çağrı günlüğü, e-posta günlüğü
- CSV dışa aktarım ve toplu e-posta (izin bazlı), API anahtarları
- Fatura ve teklif PDF'i (Türkçe karakter destekli, gömülü yazı tipi)
- Açık/koyu tema, tamamı Türkçe arayüz

---

## Modüller

Toplam **33 modül** derlemeye dahildir. Her biri WHMCS'deki karşılığının yerini alır.

### Sunucu modülleri (9)

| Modül | WHMCS karşılığı | Yetenekler |
|---|---|---|
| `cpanel` | cpanel | Kurulum, askı, paket, şifre, kullanım, SSO |
| `plesk` | plesk | Kurulum, askı, paket, şifre, kullanım, SSO |
| `directadmin` | directadmin | Kurulum, askı, paket, şifre, kullanım, SSO |
| `cyberpanel` | cyberpanel | Kurulum, askı, paket, şifre, SSO |
| `proxmox` | proxmox | LXC/KVM, güç, konsol, yeniden kurulum |
| `virtualizor` | virtualizor | VPS, güç, VNC konsol, rebuild |
| `solusvm` | solusvmpro | VPS, güç, konsol, rebuild |
| `virtfusion` | virtfusion | KVM, güç, konsol, SSO |
| `manual` | (modülsüz ürünler) | Elle kurulan ürünler için |

### Kayıt firmaları (6)

`namecheap` · `enom` · `resellerclub` (LogicBoxes) · `godaddy` · `internetbs` · `namesilo`

Hepsi kayıt, transfer, yenileme, isim sunucusu, WHOIS ve senkronizasyon destekler;
DNS, gizlilik koruması ve fiyat aktarımı firmaya göre değişir.

### Ödeme yöntemleri (7)

| Modül | Tip | Özellikler |
|---|---|---|
| `iyzico` | 3D Secure kart | Taksit, iade, callback doğrulama |
| `paytr` | iFrame kart | Taksit, iade, HMAC bildirim doğrulama |
| `stripe` | Checkout | Kart saklama, otomatik tahsilat, iade, webhook |
| `paypal` | Orders v2 | İade, imza doğrulamalı webhook |
| `mollie` | iDEAL/SEPA/kart | Yinelenen ödeme, iade, webhook |
| `banktransfer` | Havale/EFT | IBAN talimatları |
| `mailin` | Elden ödeme | Nakit ve çek |

### Bildirim kanalları (6)

`slack` · `telegram` · `discord` · `webhook` · `twilio` (SMS) · `netgsm` (SMS)

### Dolandırıcılık kontrolü (2)

`maxmind` (minFraud) · `rules` (ülke, e-posta, IP ve tutar kuralları — harici servis gerekmez)

### Eklentiler (3)

`license_manager` (lisans anahtarı yönetimi) · `project_management` · `report_generator`

Modül listesini komutla görebilirsiniz:

```bash
smartcp modules
smartcp modules --kind=gateway --json
```

---

## Hızlı başlangıç

**Gereksinimler:** Go 1.25+, Node 20+ (arayüzü derlemek için), PostgreSQL 14+ / MySQL 8+ / SQLite.

```bash
git clone <depo-adresi> smartcp && cd smartcp

# 1. Yapılandırma
cp .env.example .env
# JWT_SECRET ve APP_ENCRYPTION_KEY üretin:
echo "JWT_SECRET=$(openssl rand -base64 48)" >> .env
echo "APP_ENCRYPTION_KEY=$(openssl rand -base64 32)" >> .env

# 2. Veritabanı ve başlangıç verileri
make setup

# 3. İlk yönetici hesabı
make admin

# 4. (Opsiyonel) Örnek katalog
make demo

# 5. Çalıştır
make dev            # API + arayüz (web/dist derlenmişse tek portta)
make dev-web        # Arayüzü ayrı geliştirme sunucusunda çalıştırmak için
```

- Yönetim paneli: `http://localhost:8080/admin`
- Müşteri paneli: `http://localhost:8080/panel`
- Sağlık kontrolü: `http://localhost:8080/api/v1/health`

### Docker ile

```bash
cp .env.example .env      # DB_PASSWORD ve anahtarları doldurun
docker compose up -d
docker compose exec app smartcp admin:create
```

---

## WHMCS'den aktarım

Aktarım WHMCS veritabanını **doğrudan okur**; WHMCS lisansı, API erişimi veya
eklenti kurulumu gerekmez. Kaynak veritabanına hiçbir yazma yapılmaz.

### 1. Kaynağı inceleyin

```bash
smartcp whmcs:check --dsn="whmcs_user:sifre@tcp(10.0.0.5:3306)/whmcs"
```

Hangi tabloların bulunduğunu ve kaç kayıt aktarılacağını gösterir.

### 2. Deneme çalıştırması

```bash
smartcp whmcs:import --dsn="..." --dry-run
```

Hiçbir şey yazmadan tüm adımları çalıştırır, sayıları ve uyarıları raporlar.

### 3. Gerçek aktarım

```bash
smartcp whmcs:import \
  --dsn="whmcs_user:sifre@tcp(10.0.0.5:3306)/whmcs" \
  --cc-hash="WHMCS_configuration.php_icindeki_cc_encryption_hash"
```

`--cc-hash` verilmezse sunucu ve kayıt firması şifreleri çözülemez ve
elle yeniden girilmesi gerekir. Değeri WHMCS kurulumunuzun `configuration.php`
dosyasındaki `$cc_encryption_hash` satırından alın.

### Aktarılan veriler

| Alan | Kapsam |
|---|---|
| Hesaplar | Müşteriler, kullanıcılar, iletişim kayıtları, gruplar, yöneticiler, roller |
| Katalog | Ürün grupları, ürünler, yapılandırılabilir seçenekler, ek hizmetler, tüm fiyatlar |
| Altyapı | Sunucular, sunucu grupları, kayıt firması ve ödeme yöntemi ayarları |
| Hizmetler | Hizmetler, seçenekleri, ek paketler, alan adları |
| Finans | Siparişler, faturalar ve kalemleri, ödeme işlemleri, bakiye, teklifler |
| Destek | Departmanlar, talepler, yanıtlar, notlar, hazır yanıtlar |
| İçerik | Bilgi bankası, indirmeler, duyurular, ağ bildirimleri |
| Diğer | Ortaklık hesapları ve komisyonlar, promosyonlar, özel alanlar, e-posta şablonları, görevler |

### Nasıl güvenli hale getirildi

- **Tekrar çalıştırılabilir.** Her kayıt WHMCS kimliğini `legacy_id` alanında
  saklar; aktarım ikinci kez çalıştırıldığında var olanlar atlanır. Kesintiye
  uğrayan bir aktarım kaldığı yerden devam eder.
- **Sürümden bağımsız.** Tablolar sütun sütun değil, jenerik olarak okunur.
  WHMCS sürümleri arasında yeniden adlandırılan veya kaldırılan sütunlar
  aktarımı bozmaz; olmayan tablolar atlanır ve uyarı olarak raporlanır.
- **Şifreler korunur.** WHMCS bcrypt (`$2y$`) hash'leri olduğu gibi taşınır;
  müşteri ve yöneticiler mevcut şifreleriyle giriş yapmaya devam eder.
  Eski md5 hash'leri de doğrulanır ve ilk girişte otomatik yükseltilir.
- **Modüller eşlenir.** WHMCS modül adları Smart CP karşılıklarına çevrilir
  (`solusvmpro` → `solusvm` gibi). Karşılığı olmayan modüller `manual` olarak
  atanır ve uyarı listesinde bildirilir.
- **Aşamalı çalıştırılabilir.** `--only=clients,services` veya `--skip=tickets`
  ile belirli adımlar seçilebilir.

### Aktarım sonrası kontrol listesi

1. **Modüller → Sunucular:** her sunucunun bağlantısını test edin.
2. **Modüller → Ödeme yöntemleri:** API anahtarlarını doğrulayın, test ödemesi yapın.
3. **Modüller → Kayıt firmaları:** bağlantı testi yapın, bir alan adını senkronize edin.
4. **Ürünler:** modül yapılandırmalarını gözden geçirin (WHMCS `configoption1..24`
   değerleri aynen taşınır, ilk seçenek paket adı olarak eşlenir).
5. **Ayarlar:** şirket bilgileri, vergi kuralları ve otomasyon eşiklerini kontrol edin.
6. **Otomasyon:** `smartcp-cron -task invoices.generate` komutunu bir kez elle
   çalıştırıp fatura üretimini doğrulayın.

---

## Mimari

```
cmd/
  smartcpd/        API sunucusu (+ dahili zamanlayıcı)
  smartcp/         Yönetim CLI'ı (şema, seed, yönetici, WHMCS aktarımı)
  smartcp-cron/    Harici zamanlayıcı için tek seferlik görev çalıştırıcı

internal/
  config/          Ortam değişkeni tabanlı yapılandırma
  models/          Alan modeli — WHMCS'in tüm varlıklarının karşılığı
  database/        Bağlantı, şema göçü, indeksler
  auth/            Şifre, JWT, TOTP, izin kataloğu
  secrets/         AES-256-GCM kimlik bilgisi şifreleme
  httpx/           JSON zarfı, tipli hatalar, sayfalama, doğrulama
  middleware/      Kimlik, günlük, panik kurtarma, hız sınırı, yetkilendirme
  services/        İş mantığı (faturalama, sağlama, alan adı, destek…)
  modules/         Eklenti sözleşmeleri ve tüm modül uygulamaları
  handlers/        HTTP uçları (public / client / admin)
  server/          Router ve arayüz sunumu
  tasks/           Otomasyon görevleri
  whmcs/           WHMCS aktarım motoru
  seed/            Başlangıç verileri ve e-posta şablonları

web/               React 19 + Vite + TypeScript + Tailwind v4 arayüz
```

### Katman kuralları

- **Handler'lar** yalnızca HTTP ile ilgilenir: gövde çözümleme, doğrulama, yanıt.
  İş kuralı içermezler.
- **Servisler** tüm iş mantığını taşır ve `httpx.APIError` döndürür; bu sayede
  aynı kural hem HTTP'den hem CLI'dan çağrıldığında aynı davranır.
- **Modüller** yalnızca kendi uzak sistemlerini bilir. Şifre çözme, günlükleme
  ve yeniden deneme çerçeve tarafından yapılır.
- **Para** hiçbir yerde `float64` değildir; her yerde sabit noktalı `decimal`.

---

## Yapılandırma

Tüm ayarlar ortam değişkeni ile verilir; `.env` dosyası varsa okunur.
Tam liste için `.env.example` dosyasına bakın.

Üretimde zorunlu olanlar:

| Değişken | Açıklama |
|---|---|
| `JWT_SECRET` | Oturum belirteçlerini imzalar (en az 32 karakter) |
| `APP_ENCRYPTION_KEY` | Modül kimlik bilgilerini şifreler |
| `DB_*` | Veritabanı bağlantısı |
| `APP_URL`, `CLIENT_URL` | Bağlantı üretimi ve webhook adresleri |

> `APP_ENCRYPTION_KEY` değiştirilirse saklanmış tüm sunucu, kayıt firması ve
> ödeme yöntemi kimlik bilgileri okunamaz hale gelir. Anahtarı yedekleyin.

Yapılandırmayı doğrulamak için:

```bash
smartcp config:check
```

---

## Otomasyon

18 zamanlanmış görev vardır. `CRON_ENABLED=true` iken sunucu süreci içinde,
`false` iken harici zamanlayıcıyla çalışırlar.

| Görev | Varsayılan | İş |
|---|---|---|
| `invoices.generate` | 02:05 | Yenileme faturalarını üretir |
| `invoices.reminders` | 08:15 | Kademeli ödeme hatırlatmaları |
| `invoices.capture` | 03:25 | Kayıtlı karttan otomatik tahsilat |
| `invoices.late_fees` | 04:35 | Gecikme bedeli ekler |
| `services.suspend` | 04:45 | Ödenmemiş hizmetleri askıya alır |
| `services.terminate` | 04:55 | Uzun süredir askıdakileri sonlandırır |
| `services.usage` | 6 saatte bir | Disk/trafik kullanımını çeker |
| `domains.sync` | 05:10 | Kayıt firmasıyla senkronize eder |
| `domains.transfer_sync` | 4 saatte bir | Transfer durumlarını izler |
| `domains.expiry_notices` | 08:30 | 30/14/7/1 gün uyarıları |
| `servers.health` | 2 saatte bir | Sunucu erişilebilirliğini kontrol eder |
| `modules.queue` | 10 dakikada bir | Başarısız sağlamaları yeniden dener |
| `tickets.auto_close` | 06:40 | Hareketsiz talepleri kapatır |
| `tickets.escalate` | 15 dakikada bir | Yükseltme kurallarını uygular |
| `support.mail_pipe` | 3 dakikada bir | Destek posta kutularını talebe dönüştürür |
| `affiliates.clear` | 05:50 | Olgunlaşan komisyonları onaylar |
| `currency.rates` | 06:00 | Döviz kurlarını günceller |
| `system.cleanup` | Pazar 01:00 | Eski günlükleri temizler |

Harici zamanlayıcı örneği (crontab):

```cron
*/5 * * * * /opt/smartcp/bin/smartcp-cron >> /var/log/smartcp-cron.log 2>&1
```

HTTP üzerinden tetikleme (`CRON_KEY` gerekir):

```bash
curl -X POST -H "X-Cron-Key: $CRON_KEY" https://panel.ornek.com/api/v1/cron/run
```

---

## Komut satırı

```
smartcp migrate                  Şemayı oluştur / güncelle
smartcp seed                     Başlangıç verilerini kur (tekrarlanabilir)
smartcp demo                     Örnek ürün kataloğu ekle
smartcp reset --confirm          Tüm tabloları sil (sadece geliştirme)

smartcp admin:create             Yönetici hesabı oluştur
smartcp admin:password           Yönetici şifresini değiştir

smartcp modules [--kind=…]       Derlenmiş modülleri listele
smartcp config:check             Yapılandırmayı doğrula

smartcp whmcs:check              Kaynak WHMCS veritabanını incele
smartcp whmcs:import [--dry-run] WHMCS verilerini aktar

smartcp-cron [-task=…] [-list]   Otomasyon görevlerini çalıştır
```

---

## Üretime alma

### İkili dosyalarla

```bash
make build                          # bin/ altına üç ikili + web/dist
sudo useradd -r -s /bin/false smartcp
sudo mkdir -p /opt/smartcp && sudo cp -r bin web .env /opt/smartcp/
sudo chown -R smartcp:smartcp /opt/smartcp

sudo cp deploy/smartcp.service /etc/systemd/system/
sudo systemctl enable --now smartcp
```

Ters vekil için `deploy/nginx.conf` dosyasını örnek alın.
Harici zamanlayıcı isterseniz `deploy/smartcp-cron.{service,timer}` dosyalarını
kurup `.env` içinde `CRON_ENABLED=false` yapın.

### Güvenlik notları

- Ödeme bildirimleri (`/api/v1/webhooks/gateway/*`) kimlik doğrulaması olmadan
  erişilebilir olmalıdır; her modül kendi imza doğrulamasını yapar.
- `TRUSTED_PROXIES` ayarlanmazsa `X-Forwarded-For` başlığı yok sayılır — ters
  vekil arkasındaysanız mutlaka tanımlayın, aksi halde hız sınırı ve denetim
  günlüğü yanlış IP kaydeder.
- Kart bilgileri hiçbir zaman veritabanına yazılmaz; yalnızca ödeme
  sağlayıcısının döndürdüğü belirteç ve son dört hane saklanır.
- Yönetici hesapları için `REQUIRE_2FA_ADMIN=true` önerilir.

---

## Geliştirme

```bash
make dev            # API sunucusu
make dev-web        # Arayüz (Vite, /api isteklerini 8080'e vekiller)
make test           # Go testleri (-race)
make lint           # go vet + gofmt + tsc
make fmt            # Biçimlendirme
```

### Yeni modül eklemek

Bir modül, ilgili arayüzü uygulayan ve `init()` içinde kendini kaydeden tek bir
dosyadır. Sunucu modülü örneği:

```go
package provisioning

func init() { modules.RegisterServer(&MyPanel{}) }

type MyPanel struct{}

func (m *MyPanel) Meta() modules.Meta {
    return modules.Meta{
        Name: "mypanel", DisplayName: "MyPanel", Kind: modules.KindServer,
        WHMCSEquivalent: []string{"mypanel"},   // aktarımda otomatik eşlenir
        Capabilities: []string{modules.CapCreate, modules.CapSuspend},
        Fields: []modules.Field{
            {Name: "package", Label: "Paket", Type: modules.FieldText, Required: true},
        },
    }
}

func (m *MyPanel) Create(ctx context.Context, req modules.AccountRequest) (modules.AccountResult, error) {
    // req.Server kimlik bilgileri çözülmüş olarak gelir
    // modules.NewClient(...) ile yapılan her çağrı otomatik günlüklenir
}
// … Suspend, Unsuspend, Terminate, ChangePackage, ChangePassword, TestConnection
```

Modülü `internal/modules/all` paketine ekleyin; arayüzde otomatik görünür.
`UsageReporter`, `SingleSignOn`, `PowerController`, `PackageLister` gibi
isteğe bağlı arayüzleri uygularsanız ilgili düğmeler kendiliğinden etkinleşir.

### Arayüz tasarım sistemi

Renk paleti, tipografi ve yoğunluk kararları
[ui-ux-pro-max](https://github.com/nextlevelbuilder/ui-ux-pro-max-skill) tasarım
veri tabanından alınmıştır: SaaS güven mavisi (`#2563EB`) + turuncu eylem rengi
(`#EA580C`), koyu temada finansal panel paleti (`#020617`), Inter + JetBrains Mono
tipografisi ve veri yoğun panel ölçeği. Tüm tokenlar `web/src/styles/index.css`
içinde tanımlıdır.

Erişilebilirlik kuralları: her girdinin gerçek bir `<label>` etiketi vardır,
tablolar yatay kaydırılır, başlık hiyerarşisi atlanmaz, "ana içeriğe atla"
bağlantısı ve her etkileşimli öğede görünür odak halkası bulunur.

---

## Lisans

Bu depo bir ürün iskeletidir; lisans koşullarını kendi ihtiyacınıza göre belirleyin.
