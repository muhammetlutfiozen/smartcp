# Smart CP API

Tüm uçlar `/api/v1` altındadır. İstek ve yanıt gövdeleri JSON'dur.

## Yanıt biçimi

Başarılı yanıtlar bir zarf içinde döner:

```json
{ "data": { }, "meta": { "page": 1, "per_page": 25, "total": 143, "total_pages": 6 } }
```

Hatalar makine tarafından okunabilir bir kod taşır:

```json
{
  "error": {
    "code": "validation_failed",
    "message": "Gönderilen veriler geçersiz",
    "fields": { "email": "Geçerli bir e-posta adresi giriniz" },
    "trace_id": "0f3c…"
  }
}
```

| Kod | HTTP | Anlamı |
|---|---|---|
| `bad_request` | 400 | İstek biçimi hatalı |
| `unauthorized` | 401 | Oturum yok veya süresi dolmuş |
| `forbidden` | 403 | Yetki yok |
| `not_found` | 404 | Kayıt yok |
| `conflict` | 409 | Çakışan durum (örn. bağlı kayıt var) |
| `validation_failed` | 422 | Alan doğrulaması başarısız |
| `rate_limited` | 429 | Hız sınırı aşıldı |
| `internal_error` | 500 | Beklenmeyen hata (`trace_id` ile günlükten bulunur) |

## Kimlik doğrulama

```http
POST /api/v1/auth/login          # müşteri
POST /api/v1/auth/admin/login    # personel
```

Yanıt bir erişim ve bir yenileme belirteci döndürür:

```json
{ "data": { "access_token": "…", "refresh_token": "…", "expires_at": "…", "token_type": "Bearer" } }
```

İki adımlı doğrulama etkinse ilk yanıt oturum yerine bir meydan okuma döner:

```json
{ "data": { "requires_2fa": true, "challenge": "…" } }
```

İkinci istekte `challenge` ve `code` alanları gönderilir.

Sonraki isteklerde:

```http
Authorization: Bearer <access_token>
```

Erişim belirteci 30 dakika geçerlidir. `POST /auth/refresh` ile yenilenir;
yenileme belirteci her kullanımda döndürülür (rotation), böylece çalınan bir
belirteç yalnızca bir kez kullanılabilir.

## Sayfalama, arama ve sıralama

Liste uçlarının tümü aynı parametreleri kabul eder:

| Parametre | Örnek | Açıklama |
|---|---|---|
| `page` | `2` | Sayfa numarası (1'den başlar) |
| `per_page` | `50` | Sayfa boyutu (en fazla 200) |
| `q` | `ayse` | Serbest metin araması |
| `sort` | `-created_at` | Sıralama; `-` öneki azalan |
| `filter.<alan>` | `filter.status=active` | Alan bazlı filtre |

## Uç grupları

### Genel (kimlik doğrulaması gerekmez)

```
GET  /health                          Servis ve veritabanı durumu
GET  /bootstrap                       Marka, para birimleri, kayıt politikası
GET  /store/catalogue                 Ürün kataloğu
GET  /store/products/{id}             Ürün ve yapılandırılabilir seçenekleri
POST /store/cart/preview              Sepet fiyatlandırma (vergi dahil)
GET  /domains/search?q=ornek.com      Alan adı uygunluk sorgusu
GET  /support/knowledgebase           Bilgi bankası
GET  /support/network-status          Ağ durumu
POST /webhooks/gateway/{gateway}      Ödeme bildirimi (sağlayıcı imzalar)
```

### Müşteri alanı (`/client/*`, müşteri belirteci)

```
GET  /client/dashboard                Özet, faturalar, hizmetler, talepler
GET  /client/services                 Hizmet listesi
GET  /client/services/{id}            Hizmet detayı ve modül yetenekleri
POST /client/services/{id}/login      Panele tek tıkla giriş bağlantısı
POST /client/services/{id}/power      VPS güç işlemi
POST /client/services/{id}/cancel     İptal talebi
GET  /client/domains/{id}/dns         DNS kayıtları
PUT  /client/domains/{id}/nameservers İsim sunucularını değiştir
GET  /client/invoices/{id}            Fatura ve ödeme seçenekleri
POST /client/invoices/{id}/pay        Ödeme akışını başlat
POST /client/orders                   Sipariş ver
GET  /client/tickets                  Destek talepleri
POST /client/tickets/{id}/reply       Talebe yanıt
POST /client/files                    Talep eki yükle (multipart/form-data)
GET  /client/files/{id}               Eki indir
GET  /client/invoices/{id}/pdf        Fatura PDF'i
GET  /client/quotes                   Teklifler
POST /client/quotes/{id}/accept       Teklifi kabul et (fatura üretir)
GET  /client/quotes/{id}/pdf          Teklif PDF'i
POST /client/services/{id}/upgrade    Paket değiştir (oransal mahsuplu)
GET  /client/services/{id}/addons     Ek hizmetler ve satın alınabilirler
GET  /client/bundles                  İndirimli paket setleri
GET  /client/credits                  Bakiye hareketleri
GET  /client/downloads                İndirilebilir dosyalar
GET  /client/custom-fields            Hesaba tanımlı ek alanlar
GET  /client/affiliate                Ortaklık özeti
```

### Yönetim alanı (`/admin/*`, personel belirteci + izin)

Her uç bir izne bağlıdır; izin yoksa `403 forbidden` döner.

```
GET  /admin/dashboard                 dashboard.view
GET  /admin/clients                   clients.view
POST /admin/clients/{id}/credit       clients.manage_credit
POST /admin/clients/{id}/login-as     clients.login_as
GET  /admin/services                  services.view
POST /admin/services/{id}/action      services.provision
POST /admin/domains/{id}/action       domains.register
POST /admin/orders/{id}/action        orders.manage
POST /admin/invoices                  invoices.create
POST /admin/invoices/{id}/capture     invoices.capture
POST /admin/transactions/{id}/refund  invoices.refund
POST /admin/tickets/{id}/reply        tickets.reply
GET  /admin/modules                   modules.view
POST /admin/modules                   modules.manage
POST /admin/servers/{id}/test         servers.manage
GET  /admin/settings                  settings.view
GET  /admin/reports?report=…          reports.view
GET  /admin/logs/activity             logs.view
GET  /admin/invoices/{id}/pdf         invoices.view
GET  /admin/quotes/{id}/pdf           quotes.view
GET  /admin/prices?rel_type=&rel_id=  products.view
POST /admin/products/{id}/prices      products.manage (rel_type ile ek hizmet
                                      ve seçenek fiyatları da yazılır)
POST /admin/tlds/import-pricing       products.manage
GET  /admin/exports                   tools.export
GET  /admin/exports/{dataset}         tools.export (CSV indirir)
POST /admin/campaigns/audience        tools.mass_mail (alıcı sayısı)
POST /admin/campaigns/send            tools.mass_mail
GET  /admin/profile                   (izin gerekmez — kendi hesabı)
GET  /admin/profile/sessions          (izin gerekmez)
```

Kendi hesabına ait uçlar (`/admin/profile*`) izin kontrolüne tabi değildir:
her operatör kendi profilini, şifresini, iki adımlı doğrulamasını ve açık
oturumlarını yönetebilir.

### Otomasyon (`/cron/*`)

```
POST /cron/run                  X-Cron-Key başlığı ile (harici zamanlayıcı)
POST /cron/run/{task}           Tek görev
GET  /cron/status               Personel: görev listesi ve son çalışmalar
GET  /cron/history?limit=200    Personel: çalışma geçmişi
POST /cron/trigger/{task}       Personel: automation.run izni ile
```

## Hız sınırlaması

Kimlik uçları IP başına dakikada `RATE_LIMIT_PER_MIN` (varsayılan 60);
kayıt ve şifre sıfırlama dakikada 10 istekle sınırlıdır. Yanıt başlıkları:

```
X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset, Retry-After
```

## İzleme

Her yanıt bir `X-Request-ID` başlığı taşır; aynı değer hata gövdelerindeki
`trace_id` alanında ve sunucu günlüklerinde görünür. Bir hatayı araştırırken
bu kimlikle günlükte arama yapın.
