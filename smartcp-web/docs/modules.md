# Modül geliştirme

Smart CP'de bir modül, ilgili arayüzü uygulayan ve kendini kayıt defterine
ekleyen tek bir Go dosyasıdır. Derleme zamanında bağlanır: ayrı bir eklenti
yükleyici, dinamik kütüphane veya yorumlayıcı yoktur.

## Ortak yapı

```go
package provisioning   // veya registrar / gateway / notification / fraud / addon

func init() { modules.RegisterServer(&MyModule{}) }

type MyModule struct{}

func (m *MyModule) Meta() modules.Meta {
    return modules.Meta{
        Name:        "mymodule",              // kararlı kimlik
        DisplayName: "My Module",
        Kind:        modules.KindServer,
        Version:     "1.0.0",
        Description: "Yönetim arayüzünde gösterilir.",

        // WHMCS aktarımında otomatik eşleme için:
        WHMCSEquivalent: []string{"mymodule", "mymodule_extended"},

        // Arayüzde hangi düğmelerin görüneceğini belirler:
        Capabilities: []string{modules.CapCreate, modules.CapSuspend},

        // Yapılandırma formu bu alanlardan üretilir:
        Fields: []modules.Field{
            {Name: "package", Label: "Paket", Type: modules.FieldText, Required: true},
            {Name: "api_key", Label: "API Anahtarı", Type: modules.FieldPassword,
             Required: true, Sensitive: true},   // Sensitive → şifreli saklanır
        },
    }
}
```

`Sensitive: true` veya adı `password`, `secret`, `token`, `key` içeren alanlar
AES-256-GCM ile şifrelenerek saklanır ve arayüze maskelenmiş döner. Operatör
alanı boş bırakırsa mevcut değer korunur.

## HTTP çağrıları

Uzak sistemle konuşmak için modül istemcisini kullanın. Her çağrı otomatik
olarak modül günlüğüne yazılır ve kimlik bilgileri günlükten temizlenir.

```go
cl := modules.NewClient("mymodule", 45*time.Second)
cl.Redact = []string{cfg.Params.Str("api_key")}   // günlükte gizlenecek değerler

var out struct{ ID string `json:"id"` }
resp, err := cl.DoJSON(ctx, modules.Request{
    Method:  "POST",
    URL:     "https://api.ornek.com/v1/accounts",
    Headers: map[string]string{"Authorization": "Bearer " + cfg.Params.Str("api_key")},
    JSON:    map[string]any{"domain": req.Domain},
    Action:  "create",
}, &out)
```

Kendi imzalı sertifika kullanan kontrol panelleri için
`modules.NewInsecureClient(...)` vardır — yalnızca panel API'leri için kullanın,
ödeme sağlayıcıları için asla.

## Sunucu modülü

Zorunlu: `TestConnection`, `Create`, `Suspend`, `Unsuspend`, `Terminate`,
`ChangePackage`, `ChangePassword`. Desteklenmeyen işlemlerde
`modules.ErrNotSupported` döndürün.

İsteğe bağlı arayüzler uygulandığında ilgili özellikler kendiliğinden açılır:

| Arayüz | Kazanç |
|---|---|
| `UsageReporter` | Disk/trafik senkronizasyon görevi |
| `SingleSignOn` | Müşteri panelinde "Panele git" düğmesi |
| `PowerController` | Başlat/kapat/yeniden başlat, konsol, yeniden kurulum |
| `PackageLister` | Ürün düzenleyicide paket açılır listesi |

`AccountRequest` içindeki `Server` alanı çözülmüş kimlik bilgilerini,
`Params` ürünün modül ayarlarını, `ConfigOptions` müşterinin seçtiği
yapılandırılabilir seçenekleri taşır.

## Kayıt firması modülü

`registrar.Base` yapısını gömerek yalnızca desteklediğiniz işlemleri
uygulayabilirsiniz; kalanı otomatik olarak `ErrNotSupported` döndürür.

```go
type MyRegistrar struct{ registrar.Base }

func (r *MyRegistrar) Register(ctx context.Context, req modules.DomainRequest) (modules.DomainResult, error) {
    sld, tld := registrar.Parts(req)     // "ornek", "com.tr"
    // …
}
```

İsteğe bağlı arayüzler: `DNSManager`, `IDProtector`, `MailForwarder`,
`PricingImporter`, `ChildNameserverManager`.

## Ödeme modülü

Zorunlu: `Meta`, `Type`, `Checkout`. `Checkout` ya bir yönlendirme adresi ya da
gömülecek bir HTML formu döndürür.

İsteğe bağlı: `Capturer` (otomatik yinelenen tahsilat), `Tokeniser` (kart saklama),
`Refunder` (iade), `WebhookHandler` (asenkron bildirim).

Webhook doğrulaması **modülün sorumluluğundadır** — çerçeve imzayı kontrol etmez:

```go
func (g *MyGateway) HandleWebhook(ctx context.Context, cfg modules.GatewayConfig, r *http.Request) (modules.WebhookResult, error) {
    // 1. İmzayı doğrulayın; geçersizse hata döndürün.
    // 2. Olayı normalleştirin.
    return modules.WebhookResult{
        Event:         modules.EventPaymentSucceeded,
        InvoiceID:     invoiceID,
        TransactionID: reference,
        Amount:        amount,
        Response:      "OK",              // sağlayıcıya aynen yazılır
        ResponseCode:  http.StatusOK,
    }, nil
}
```

Faturaya ödeme işleme, mükerrer bildirim kontrolü ve hizmet aktivasyonu
çerçeve tarafından yapılır.

## Para birimi

Tutarlar `decimal.Decimal` tipindedir. Sağlayıcı en küçük birimi (kuruş/cent)
bekliyorsa yardımcıları kullanın:

```go
kurus := gateway.MinorUnits(req.Amount, "TRY")   // 12.34 → 1234
tutar := gateway.FromMinorUnits(1234, "TRY")     // 1234  → 12.34
```

## Modülü etkinleştirme

`internal/modules/all/all.go` dosyasına paketinizin boş içe aktarımını ekleyin.
Modül, yönetim arayüzündeki Modüller sayfasında kendiliğinden görünür;
ayrıca bir kayıt, menü girişi veya şablon eklemeniz gerekmez.

```bash
smartcp modules --kind=server     # kaydolduğunu doğrulayın
```
