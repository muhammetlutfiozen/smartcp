// Command smartcp is the Smart CP administration CLI: schema migration,
// seeding, staff account management and the WHMCS import.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/config"
	"github.com/smartcp/smartcp/internal/database"
	"github.com/smartcp/smartcp/internal/logger"
	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
	_ "github.com/smartcp/smartcp/internal/modules/all"
	"github.com/smartcp/smartcp/internal/seed"
	"github.com/smartcp/smartcp/internal/services"
	"github.com/smartcp/smartcp/internal/whmcs"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	command := os.Args[1]
	args := os.Args[2:]

	var err error
	switch command {
	case "migrate", "db:migrate":
		err = cmdMigrate(args)
	case "seed", "db:seed":
		err = cmdSeed(args)
	case "demo", "db:demo":
		err = cmdDemo(args)
	case "reset", "db:reset":
		err = cmdReset(args)
	case "admin:create":
		err = cmdCreateAdmin(args)
	case "admin:password":
		err = cmdAdminPassword(args)
	case "modules":
		err = cmdModules(args)
	case "whmcs:import":
		err = cmdWHMCSImport(args)
	case "whmcs:check":
		err = cmdWHMCSCheck(args)
	case "config:check":
		err = cmdConfigCheck(args)
	case "help", "-h", "--help":
		usage()
	default:
		err = fmt.Errorf("bilinmeyen komut: %s", command)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "hata:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`Smart CP yönetim aracı

Kullanım: smartcp <komut> [seçenekler]

Veritabanı
  migrate                  Şemayı oluştur veya güncelle
  seed                     Başlangıç verilerini kur (tekrar çalıştırılabilir)
  demo                     Örnek ürün kataloğunu ekle
  reset --confirm          Tüm tabloları sil (geri alınamaz)

Yönetici
  admin:create             Yeni yönetici hesabı oluştur
  admin:password           Yönetici şifresini değiştir

Modüller
  modules [--kind=server]  Derlenmiş modülleri listele

WHMCS aktarımı
  whmcs:check              Kaynak veritabanını incele ve kayıt sayılarını göster
  whmcs:import             WHMCS verilerini Smart CP'ye aktar

Genel
  config:check             Yapılandırmayı doğrula
  help                     Bu yardımı göster
`)
}

// boot opens the database and builds the service container.
func boot() (*services.Container, func(), error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err
	}
	log := logger.New(cfg.App.LogLevel, cfg.App.Env)
	slog.SetDefault(log)

	db, err := database.Open(cfg.Database, log)
	if err != nil {
		return nil, nil, err
	}
	svc, err := services.New(db, cfg, log)
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	return svc, func() { db.Close() }, nil
}

func cmdMigrate(args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ExitOnError)
	_ = fs.Parse(args)

	svc, closeDB, err := boot()
	if err != nil {
		return err
	}
	defer closeDB()

	if err := svc.DB.Migrate(svc.Log); err != nil {
		return err
	}
	fmt.Println("✓ Şema güncellendi.")
	return nil
}

func cmdSeed(args []string) error {
	fs := flag.NewFlagSet("seed", flag.ExitOnError)
	_ = fs.Parse(args)

	svc, closeDB, err := boot()
	if err != nil {
		return err
	}
	defer closeDB()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := seed.Run(ctx, svc); err != nil {
		return err
	}
	fmt.Println("✓ Başlangıç verileri kuruldu.")
	return nil
}

func cmdDemo(args []string) error {
	svc, closeDB, err := boot()
	if err != nil {
		return err
	}
	defer closeDB()

	ctx := context.Background()
	if err := seed.Demo(ctx, svc); err != nil {
		return err
	}
	fmt.Println("✓ Örnek katalog eklendi.")
	return nil
}

func cmdReset(args []string) error {
	fs := flag.NewFlagSet("reset", flag.ExitOnError)
	confirm := fs.Bool("confirm", false, "silme işlemini onayla")
	_ = fs.Parse(args)

	if !*confirm {
		return errors.New("bu komut tüm verileri siler; --confirm ile çalıştırın")
	}

	svc, closeDB, err := boot()
	if err != nil {
		return err
	}
	defer closeDB()

	if svc.Cfg.App.IsProduction() {
		return errors.New("üretim ortamında sıfırlama yapılamaz")
	}
	if err := svc.DB.Reset(); err != nil {
		return err
	}
	fmt.Println("✓ Tüm tablolar silindi.")
	return nil
}

func cmdCreateAdmin(args []string) error {
	fs := flag.NewFlagSet("admin:create", flag.ExitOnError)
	username := fs.String("username", "", "kullanıcı adı")
	email := fs.String("email", "", "e-posta adresi")
	password := fs.String("password", "", "şifre (boşsa sorulur)")
	firstName := fs.String("first-name", "", "ad")
	lastName := fs.String("last-name", "", "soyad")
	_ = fs.Parse(args)

	svc, closeDB, err := boot()
	if err != nil {
		return err
	}
	defer closeDB()

	reader := bufio.NewReader(os.Stdin)
	if *username == "" {
		*username = prompt(reader, "Kullanıcı adı: ")
	}
	if *email == "" {
		*email = prompt(reader, "E-posta: ")
	}
	if *firstName == "" {
		*firstName = prompt(reader, "Ad: ")
	}
	if *lastName == "" {
		*lastName = prompt(reader, "Soyad: ")
	}
	if *password == "" {
		*password, err = promptPassword("Şifre: ")
		if err != nil {
			return err
		}
		confirm, err := promptPassword("Şifre (tekrar): ")
		if err != nil {
			return err
		}
		if *password != confirm {
			return errors.New("şifreler eşleşmiyor")
		}
	}

	ctx := context.Background()
	admin, err := seed.CreateAdmin(ctx, svc, *username, *email, *password, *firstName, *lastName)
	if err != nil {
		return err
	}
	fmt.Printf("✓ Yönetici oluşturuldu: %s (%s)\n", admin.Username, admin.Email)
	return nil
}

func cmdAdminPassword(args []string) error {
	fs := flag.NewFlagSet("admin:password", flag.ExitOnError)
	username := fs.String("username", "", "kullanıcı adı veya e-posta")
	password := fs.String("password", "", "yeni şifre (boşsa sorulur)")
	_ = fs.Parse(args)

	svc, closeDB, err := boot()
	if err != nil {
		return err
	}
	defer closeDB()

	reader := bufio.NewReader(os.Stdin)
	if *username == "" {
		*username = prompt(reader, "Kullanıcı adı veya e-posta: ")
	}
	if *password == "" {
		*password, err = promptPassword("Yeni şifre: ")
		if err != nil {
			return err
		}
	}

	var admin models.Admin
	if err := svc.DB.Where("username = ? OR email = ?", *username, *username).
		First(&admin).Error; err != nil {
		return fmt.Errorf("yönetici bulunamadı: %s", *username)
	}
	hash, err := auth.HashPassword(*password, svc.Cfg.Auth.BcryptCost)
	if err != nil {
		return err
	}
	if err := svc.DB.Model(&admin).Updates(map[string]any{
		"password_hash": hash, "failed_logins": 0, "locked_until": nil,
	}).Error; err != nil {
		return err
	}
	fmt.Printf("✓ %s için şifre güncellendi.\n", admin.Username)
	return nil
}

func cmdModules(args []string) error {
	fs := flag.NewFlagSet("modules", flag.ExitOnError)
	kind := fs.String("kind", "", "modül türü (server, registrar, gateway, notification, fraud, addon)")
	asJSON := fs.Bool("json", false, "JSON olarak çıktı ver")
	_ = fs.Parse(args)

	kinds := []modules.Kind{modules.KindServer, modules.KindRegistrar, modules.KindGateway,
		modules.KindNotification, modules.KindFraud, modules.KindAddon}
	if *kind != "" {
		kinds = []modules.Kind{modules.Kind(*kind)}
	}

	if *asJSON {
		out := map[string][]modules.Meta{}
		for _, k := range kinds {
			out[string(k)] = modules.Default.List(k)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}

	for _, k := range kinds {
		list := modules.Default.List(k)
		fmt.Printf("\n%s (%d)\n%s\n", strings.ToUpper(string(k)), len(list),
			strings.Repeat("─", 68))
		for _, meta := range list {
			legacy := ""
			if len(meta.WHMCSEquivalent) > 0 {
				legacy = "  ← WHMCS: " + strings.Join(meta.WHMCSEquivalent, ", ")
			}
			fmt.Printf("  %-18s %s%s\n", meta.Name, meta.DisplayName, legacy)
		}
	}
	fmt.Printf("\nToplam: %d modül\n", modules.Default.Count())
	return nil
}

func cmdWHMCSCheck(args []string) error {
	fs := flag.NewFlagSet("whmcs:check", flag.ExitOnError)
	dsn := fs.String("dsn", "", "WHMCS MySQL DSN (kullanıcı:şifre@tcp(host:3306)/veritabani)")
	_ = fs.Parse(args)

	svc, closeDB, err := boot()
	if err != nil {
		return err
	}
	defer closeDB()

	source := firstNonEmpty(*dsn, svc.Cfg.WHMCS.DSN)
	migrator, err := whmcs.New(svc, whmcs.Options{DSN: source, DryRun: true})
	if err != nil {
		return err
	}
	defer migrator.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	counts, err := migrator.Inspect(ctx)
	if err != nil {
		return err
	}

	fmt.Println("WHMCS kaynak veritabanı")
	fmt.Println(strings.Repeat("─", 46))
	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Printf("  %-34s %8d\n", name, counts[name])
	}
	fmt.Printf("\nAktarım adımları: %s\n", strings.Join(migrator.Plan(), ", "))
	return nil
}

func cmdWHMCSImport(args []string) error {
	fs := flag.NewFlagSet("whmcs:import", flag.ExitOnError)
	dsn := fs.String("dsn", "", "WHMCS MySQL DSN")
	ccHash := fs.String("cc-hash", "", "WHMCS cc_encryption_hash (şifreli alanlar için)")
	dryRun := fs.Bool("dry-run", false, "hiçbir şey yazmadan denemeyi çalıştır")
	only := fs.String("only", "", "sadece bu adımlar (virgülle ayrılmış)")
	skip := fs.String("skip", "", "bu adımları atla (virgülle ayrılmış)")
	batch := fs.Int("batch", 500, "kaynak okuma parti boyutu")
	yes := fs.Bool("yes", false, "onay sormadan çalıştır")
	_ = fs.Parse(args)

	svc, closeDB, err := boot()
	if err != nil {
		return err
	}
	defer closeDB()

	opts := whmcs.Options{
		DSN:       firstNonEmpty(*dsn, svc.Cfg.WHMCS.DSN),
		CCHash:    firstNonEmpty(*ccHash, svc.Cfg.WHMCS.CCHash),
		DryRun:    *dryRun,
		BatchSize: *batch,
		Progress:  func(line string) { fmt.Println(line) },
	}
	if *only != "" {
		opts.Only = strings.Split(*only, ",")
	}
	if *skip != "" {
		opts.Skip = strings.Split(*skip, ",")
	}

	migrator, err := whmcs.New(svc, opts)
	if err != nil {
		return err
	}
	defer migrator.Close()

	if opts.CCHash == "" && !*dryRun {
		fmt.Println("⚠  cc_encryption_hash verilmedi: sunucu ve kayıt firması şifreleri aktarılamayacak.")
		fmt.Println("   WHMCS kurulumunuzdaki configuration.php dosyasında bulabilirsiniz.")
	}
	if !*yes && !*dryRun {
		fmt.Printf("\nAktarılacak adımlar: %s\n", strings.Join(migrator.Plan(), ", "))
		answer := prompt(bufio.NewReader(os.Stdin), "\nAktarımı başlatmak istiyor musunuz? (evet/hayır): ")
		if !strings.HasPrefix(strings.ToLower(answer), "e") {
			fmt.Println("İptal edildi.")
			return nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()

	started := time.Now()
	report, err := migrator.Run(ctx)
	if report != nil {
		fmt.Println("\n" + strings.Repeat("═", 46))
		fmt.Println("AKTARIM ÖZETİ")
		fmt.Println(strings.Repeat("═", 46))
		names := make([]string, 0, len(report.Counters))
		for name := range report.Counters {
			names = append(names, name)
		}
		sort.Strings(names)
		total := 0
		for _, name := range names {
			fmt.Printf("  %-28s %8d\n", name, report.Counters[name])
			total += report.Counters[name]
		}
		fmt.Printf("\n  %-28s %8d\n", "TOPLAM", total)
		fmt.Printf("  %-28s %8s\n", "SÜRE", time.Since(started).Round(time.Second))

		if len(report.Warnings) > 0 {
			fmt.Printf("\n⚠  %d uyarı:\n", len(report.Warnings))
			for i, warning := range report.Warnings {
				if i >= 25 {
					fmt.Printf("   … ve %d uyarı daha\n", len(report.Warnings)-25)
					break
				}
				fmt.Println("   •", warning)
			}
		}
		if report.DryRun {
			fmt.Println("\nBu bir deneme çalıştırmasıydı; hiçbir kayıt yazılmadı.")
		}
	}
	if err != nil {
		return err
	}

	fmt.Println("\n✓ Aktarım tamamlandı.")
	fmt.Println("\nSonraki adımlar:")
	fmt.Println("  1. Sunucu ve kayıt firması modüllerinin kimlik bilgilerini kontrol edin.")
	fmt.Println("  2. Ödeme yöntemlerini test edin (Ayarlar → Modüller).")
	fmt.Println("  3. Ürünlerin modül yapılandırmalarını gözden geçirin.")
	fmt.Println("  4. Müşterilere şifre sıfırlama duyurusu göndermeyi değerlendirin.")
	return nil
}

func cmdConfigCheck(args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	fmt.Println("Yapılandırma")
	fmt.Println(strings.Repeat("─", 46))
	fmt.Printf("  %-22s %s\n", "Ortam", cfg.App.Env)
	fmt.Printf("  %-22s %s\n", "Uygulama URL", cfg.App.URL)
	fmt.Printf("  %-22s %s\n", "Müşteri paneli URL", cfg.App.ClientURL)
	fmt.Printf("  %-22s %s\n", "Dinleme adresi", cfg.HTTP.Addr())
	fmt.Printf("  %-22s %s (%s)\n", "Veritabanı", cfg.Database.Driver, cfg.Database.Name)
	fmt.Printf("  %-22s %s\n", "Zaman dilimi", cfg.App.Timezone)
	fmt.Printf("  %-22s %s\n", "Para birimi", cfg.App.Currency)
	fmt.Printf("  %-22s %s\n", "E-posta sürücüsü", cfg.Mail.Driver)
	fmt.Printf("  %-22s %v\n", "Otomasyon", cfg.Cron.Enabled)
	fmt.Printf("  %-22s %d\n", "Derlenmiş modül", modules.Default.Count())

	var problems []string
	if cfg.Auth.JWTSecret == "smartcp-insecure-development-secret-change-me" {
		problems = append(problems, "JWT_SECRET varsayılan değerde; üretimde mutlaka değiştirin")
	}
	if cfg.App.EncKey == "smartcp-dev-encryption-key-32byte" {
		problems = append(problems, "APP_ENCRYPTION_KEY varsayılan değerde; üretimde mutlaka değiştirin")
	}
	if cfg.Mail.Driver == "log" {
		problems = append(problems, "MAIL_DRIVER=log: e-postalar gönderilmiyor, sadece günlüğe yazılıyor")
	}
	if cfg.Cron.Key == "" {
		problems = append(problems, "CRON_KEY tanımlı değil: HTTP üzerinden cron tetikleme kapalı")
	}

	if len(problems) > 0 {
		fmt.Println("\n⚠  Dikkat:")
		for _, p := range problems {
			fmt.Println("   •", p)
		}
		return nil
	}
	fmt.Println("\n✓ Yapılandırma uygun görünüyor.")
	return nil
}

func prompt(reader *bufio.Reader, label string) string {
	fmt.Print(label)
	line, _ := reader.ReadString('\n')
	return strings.TrimSpace(line)
}

func promptPassword(label string) (string, error) {
	fmt.Print(label)
	// Reading from the terminal keeps the password out of the shell history.
	if !term.IsTerminal(int(syscall.Stdin)) {
		reader := bufio.NewReader(os.Stdin)
		line, err := reader.ReadString('\n')
		return strings.TrimSpace(line), err
	}
	raw, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Println()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
