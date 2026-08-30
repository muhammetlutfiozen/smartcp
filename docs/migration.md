# WHMCS aktarım rehberi

Bu belge, çalışan bir WHMCS kurulumundan Smart CP'ye geçişin tam sürecini anlatır.

## Ön hazırlık

1. **WHMCS veritabanının yedeğini alın.** Aktarım kaynağa yazmaz, ancak
   geri dönüş noktanız olsun.
2. **Salt okunur bir veritabanı kullanıcısı oluşturun.** Aktarımın yazma
   yetkisine ihtiyacı yoktur:

   ```sql
   CREATE USER 'smartcp_import'@'%' IDENTIFIED BY 'guclu-bir-sifre';
   GRANT SELECT ON whmcs.* TO 'smartcp_import'@'%';
   ```

3. **`cc_encryption_hash` değerini bulun.** WHMCS kurulumunuzdaki
   `configuration.php` dosyasında yer alır:

   ```php
   $cc_encryption_hash = "uzun-bir-dize";
   ```

   Bu değer olmadan sunucu, kayıt firması ve destek departmanı posta kutusu
   şifreleri çözülemez.

4. **Smart CP'yi kurun** ve şemayı oluşturun:

   ```bash
   smartcp migrate && smartcp seed
   ```

## Aşama 1 — İnceleme

```bash
smartcp whmcs:check --dsn="smartcp_import:sifre@tcp(10.0.0.5:3306)/whmcs"
```

Çıktı, her kaynak tablodaki kayıt sayısını ve çalıştırılacak aktarım
adımlarını listeler. Beklediğiniz sayıları görüyorsanız devam edin.

## Aşama 2 — Deneme

```bash
smartcp whmcs:import --dsn="…" --cc-hash="…" --dry-run
```

Deneme çalıştırması tüm adımları uçtan uca işletir, hiçbir kayıt yazmaz ve
şunları raporlar:

- adım başına aktarılacak kayıt sayısı,
- karşılığı bulunamayan modüller,
- çözülemeyen kimlik bilgileri,
- e-postasız müşteri gibi atlanacak kayıtlar.

Uyarıları gözden geçirin. Özellikle "karşılık modül yok" uyarıları önemlidir:
bu ürünler `manual` moduna düşer ve aktarımdan sonra elle eşlenmelidir.

## Aşama 3 — Aktarım

```bash
smartcp whmcs:import --dsn="…" --cc-hash="…"
```

Aktarım bir onay sorar (`--yes` ile atlanabilir) ve ilerlemeyi adım adım yazar.
Büyük kurulumlarda saatler sürebilir; `tmux` veya `screen` içinde çalıştırın.

### Aşamalı aktarım

Büyük bir kurulumu parçalara bölmek veya bir adımı yeniden çalıştırmak için:

```bash
# Yalnızca müşteriler ve hizmetler
smartcp whmcs:import --only=clients,services

# Destek taleplerini atla (en hacimli tablo genelde budur)
smartcp whmcs:import --skip=tickets

# Okuma parti boyutunu küçült (kaynak sunucu yükünü azaltır)
smartcp whmcs:import --batch=200
```

Adımlar bağımlılık sırasına göre çalışır. Tek bir adımı çalıştırırken önceki
adımların tamamlanmış olması gerekir; kimlik eşlemeleri `legacy_id` alanı
üzerinden veritabanından yeniden okunur.

### Kesinti durumunda

Aktarım kesilirse aynı komutu tekrar çalıştırın. Daha önce aktarılan her kayıt
`legacy_id` üzerinden tespit edilip atlanır; işlem kaldığı yerden devam eder.

## Aşama 4 — Doğrulama

Aktarım özetindeki sayıları `whmcs:check` çıktısıyla karşılaştırın. Küçük
farklar beklenebilir:

| Fark | Sebep |
|---|---|
| Müşteri sayısı az | E-postasız kayıtlar atlanır (uyarı listesinde görünür) |
| E-posta şablonu az | Yalnızca özelleştirilmiş şablonlar aktarılır; standart olanlar Türkçe olarak zaten kuruludur |
| Yönetici rolü farklı | WHMCS izin adları farklıdır; roller salt okunur olarak oluşturulur ve elle genişletilir |

## Aşama 5 — Yapılandırma

1. **Sunucular** → her sunucu için *Test et*. Kimlik bilgisi çözülemediyse
   şifre/API anahtarını yeniden girin.
2. **Modüller → Ödeme yöntemleri** → her birini açıp anahtarları doğrulayın.
   Webhook adreslerini sağlayıcı panelinde güncelleyin:
   `https://panel.ornek.com/api/v1/webhooks/gateway/<modul>`
3. **Modüller → Kayıt firmaları** → bağlantı testi yapın, bir alan adını
   senkronize edip bitiş tarihinin doğru geldiğini görün.
4. **Ürünler** → modül yapılandırmasını kontrol edin. WHMCS'in
   `configoption1..24` değerleri aynen taşınır; ilk seçenek paket adı olarak
   `package` alanına da kopyalanır.
5. **Ayarlar → Personel ve roller** → aktarılan roller salt okunur başlar;
   ekibinize gereken izinleri verin.
6. **Ayarlar → Para birimi ve vergi** → KDV oranını ve kur değerlerini doğrulayın.

## Aşama 6 — Geçiş

1. WHMCS'te otomasyonu (cron) durdurun. İki sistemin aynı anda fatura kesmesi
   mükerrer faturaya yol açar.
2. Son bir artımlı aktarım çalıştırın; arada oluşan yeni kayıtları alır.
3. Smart CP otomasyonunu açın (`CRON_ENABLED=true` veya harici zamanlayıcı).
4. `smartcp-cron -task invoices.generate` komutunu elle çalıştırıp üretilen
   faturaları gözden geçirin.
5. DNS'i veya ters vekili Smart CP'ye yönlendirin.
6. Müşterilerinize duyuru gönderin. Şifreler korunduğu için sıfırlama
   zorunlu değildir; yine de yeni panel adresini bildirin.

## Sık karşılaşılan durumlar

**"Kayıt firması X için karşılık modül yok"**
Smart CP altı kayıt firması modülüyle gelir. Kullandığınız firma listede yoksa
`docs/modules.md` rehberiyle bir modül yazın; alan adları aktarılmış olarak
bekler, yalnızca `registrar` alanını güncellemeniz yeterlidir.

**"Sunucu kimlik bilgileri çözülemedi"**
WHMCS 7.2 ve sonrasında bazı alanlar sürüm önekli AES biçiminde saklanır ve
vendor anahtar türetmesi olmadan okunamaz. Bu durumda ilgili şifreleri
yönetim arayüzünden bir kez yeniden girin.

**Fatura numaraları çakışıyor**
Aynı numaraya sahip bir fatura zaten varsa aktarım numaranın sonuna WHMCS
kimliğini ekler. Numaralandırma önekini `Ayarlar → Faturalama` altından
değiştirebilirsiniz.

**Destek talepleri çok yavaş aktarılıyor**
`tblticketreplies` genelde en büyük tablodur. `--only=tickets --batch=1000`
ile ayrı ve daha büyük partiler hâlinde çalıştırın.
