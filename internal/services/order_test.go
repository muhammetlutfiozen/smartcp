package services

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/models"
)

// orderFixture builds the smallest catalogue an order can be placed against:
// one taxed product priced in the default currency, plus an active client.
type orderFixture struct {
	svc      *Container
	client   models.Client
	product  models.Product
	currency models.Currency
}

func newOrderFixture(t *testing.T) *orderFixture {
	t.Helper()
	svc := newTestContainer(t)
	ctx := context.Background()

	svc.DB.Create(&models.TaxRule{
		Name: "KDV", Country: "TR", Rate: decimal.NewFromInt(20), Level: 1,
	})

	currency := svc.Pricing.Default(ctx)
	client := models.Client{
		FirstName: "Deniz", LastName: "Kaya", Email: "deniz@ornek.com",
		Country: "TR", Currency: currency.Code, CurrencyID: currency.ID,
		Status: models.ClientActive, Credit: decimal.Zero,
	}
	if err := svc.DB.Create(&client).Error; err != nil {
		t.Fatalf("müşteri oluşturulamadı: %v", err)
	}

	group := models.ProductGroup{Name: "Hosting"}
	svc.DB.Create(&group)

	product := models.Product{
		GroupID: group.ID, Name: "Başlangıç", Type: models.ProductHostingAccount,
		TaxProduct: true, AutoSetup: "payment",
	}
	if err := svc.DB.Create(&product).Error; err != nil {
		t.Fatalf("ürün oluşturulamadı: %v", err)
	}
	if err := svc.DB.Create(&models.ProductPrice{
		RelType: "product", ProductID: product.ID, CurrencyID: currency.ID,
		Setup:   decimal.Zero,
		Monthly: decimal.NewFromInt(100), Annually: decimal.NewFromInt(1000),
		Quarterly:  decimal.NewFromInt(-1),
		Biennially: decimal.NewFromInt(-1), Triennially: decimal.NewFromInt(-1),
		SemiAnnually: decimal.NewFromInt(-1),
	}).Error; err != nil {
		t.Fatalf("fiyat eklenemedi: %v", err)
	}

	return &orderFixture{svc: svc, client: client, product: product, currency: currency}
}

// addAddon registers a monthly extra priced in the fixture's currency.
func (f *orderFixture) addAddon(t *testing.T, name string, monthly int64) models.Addon {
	t.Helper()
	addon := models.Addon{
		Name: name, BillingCycle: models.CycleMonthly, Taxed: true, ShowOnOrder: true,
	}
	if err := f.svc.DB.Create(&addon).Error; err != nil {
		t.Fatalf("ek hizmet oluşturulamadı: %v", err)
	}
	if err := f.svc.DB.Create(&models.ProductPrice{
		RelType: "addon", ProductID: addon.ID, CurrencyID: f.currency.ID,
		Setup: decimal.Zero, Monthly: decimal.NewFromInt(monthly),
		Quarterly: decimal.NewFromInt(-1), SemiAnnually: decimal.NewFromInt(-1),
		Annually: decimal.NewFromInt(-1), Biennially: decimal.NewFromInt(-1),
		Triennially: decimal.NewFromInt(-1),
	}).Error; err != nil {
		t.Fatalf("ek hizmet fiyatı eklenemedi: %v", err)
	}
	return addon
}

func TestCartPreviewPricesProductWithTax(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	totals, err := f.svc.Orders.Preview(ctx, f.client.ID, []CartItem{
		{Type: models.ItemProduct, ProductID: f.product.ID, BillingCycle: models.CycleAnnually, Quantity: 1},
	}, "", f.currency.Code)
	if err != nil {
		t.Fatalf("sepet hesaplanamadı: %v", err)
	}

	if !totals.Subtotal.Equal(decimal.NewFromInt(1000)) {
		t.Errorf("ara toplam = %v, beklenen 1000", totals.Subtotal)
	}
	if !totals.Tax.Equal(decimal.NewFromInt(200)) {
		t.Errorf("KDV = %v, beklenen 200", totals.Tax)
	}
	if !totals.Total.Equal(decimal.NewFromInt(1200)) {
		t.Errorf("toplam = %v, beklenen 1200", totals.Total)
	}
}

func TestCartPreviewBillsProductLineAddons(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()
	addon := f.addAddon(t, "Yedekleme", 50)

	totals, err := f.svc.Orders.Preview(ctx, f.client.ID, []CartItem{
		{
			Type: models.ItemProduct, ProductID: f.product.ID,
			BillingCycle: models.CycleAnnually, Quantity: 1,
			Addons: []uint{addon.ID},
		},
	}, "", f.currency.Code)
	if err != nil {
		t.Fatalf("sepet hesaplanamadı: %v", err)
	}

	// The extra must reach the basket as its own line, not vanish.
	if len(totals.Lines) != 2 {
		t.Fatalf("satır sayısı = %d, beklenen 2", len(totals.Lines))
	}
	if !totals.Subtotal.Equal(decimal.NewFromInt(1050)) {
		t.Errorf("ara toplam = %v, beklenen 1050", totals.Subtotal)
	}
	if !totals.Total.Equal(decimal.NewFromInt(1260)) {
		t.Errorf("toplam = %v, beklenen 1260", totals.Total)
	}
}

func TestCartPreviewAppliesPercentagePromotion(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	f.svc.DB.Create(&models.Promotion{
		Code: "INDIRIM20", Type: "percentage", Value: decimal.NewFromInt(20),
		NewSignups: true, ExistingClient: true,
	})

	totals, err := f.svc.Orders.Preview(ctx, f.client.ID, []CartItem{
		{Type: models.ItemProduct, ProductID: f.product.ID, BillingCycle: models.CycleAnnually, Quantity: 1},
	}, "INDIRIM20", f.currency.Code)
	if err != nil {
		t.Fatalf("sepet hesaplanamadı: %v", err)
	}

	if !totals.PromoValid {
		t.Fatalf("promosyon geçersiz sayıldı: %s", totals.PromoMessage)
	}
	if !totals.Discount.Equal(decimal.NewFromInt(200)) {
		t.Errorf("indirim = %v, beklenen 200", totals.Discount)
	}
	// Tax follows the discounted base: (1000 - 200) * 20% = 160.
	if !totals.Tax.Equal(decimal.NewFromInt(160)) {
		t.Errorf("KDV = %v, beklenen 160", totals.Tax)
	}
	if !totals.Total.Equal(decimal.NewFromInt(960)) {
		t.Errorf("toplam = %v, beklenen 960", totals.Total)
	}
}

func TestCartPreviewRejectsUnknownPromotion(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	totals, err := f.svc.Orders.Preview(ctx, f.client.ID, []CartItem{
		{Type: models.ItemProduct, ProductID: f.product.ID, BillingCycle: models.CycleAnnually, Quantity: 1},
	}, "YOKBOYLEKOD", f.currency.Code)
	if err != nil {
		t.Fatalf("sepet hesaplanamadı: %v", err)
	}

	if totals.PromoValid {
		t.Error("bilinmeyen kod geçerli sayıldı")
	}
	if !totals.Discount.IsZero() {
		t.Errorf("indirim = %v, beklenen 0", totals.Discount)
	}
}

func TestCartPreviewAppliesClientGroupDiscount(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	group := models.ClientGroup{Name: "Bayi", DiscountPercent: decimal.NewFromInt(10)}
	f.svc.DB.Create(&group)
	f.svc.DB.Model(&models.Client{}).Where("id = ?", f.client.ID).
		Update("group_id", group.ID)

	totals, err := f.svc.Orders.Preview(ctx, f.client.ID, []CartItem{
		{Type: models.ItemProduct, ProductID: f.product.ID, BillingCycle: models.CycleAnnually, Quantity: 1},
	}, "", f.currency.Code)
	if err != nil {
		t.Fatalf("sepet hesaplanamadı: %v", err)
	}

	if !totals.GroupDiscount.Equal(decimal.NewFromInt(100)) {
		t.Errorf("grup indirimi = %v, beklenen 100", totals.GroupDiscount)
	}
	if !totals.Total.Equal(decimal.NewFromInt(1080)) {
		t.Errorf("toplam = %v, beklenen 1080", totals.Total)
	}
}

func TestPlaceOrderCreatesServiceAddonAndInvoice(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()
	addon := f.addAddon(t, "Yedekleme", 50)

	result, err := f.svc.Orders.Place(ctx, PlaceInput{
		ClientID: f.client.ID,
		Items: []CartItem{{
			Type: models.ItemProduct, ProductID: f.product.ID,
			BillingCycle: models.CycleAnnually, Quantity: 1,
			Domain: "ornek.com.tr", Addons: []uint{addon.ID},
		}},
		PaymentMethod: "banktransfer",
	})
	if err != nil {
		t.Fatalf("sipariş verilemedi: %v", err)
	}
	if result.Invoice == nil || result.Order == nil {
		t.Fatal("sipariş veya fatura oluşmadı")
	}
	if !result.Invoice.Total.Equal(decimal.NewFromInt(1260)) {
		t.Errorf("fatura toplamı = %v, beklenen 1260", result.Invoice.Total)
	}

	var service models.Service
	if err := f.svc.DB.Where("order_id = ?", result.Order.ID).First(&service).Error; err != nil {
		t.Fatalf("hizmet kaydı oluşmadı: %v", err)
	}
	if service.Domain != "ornek.com.tr" {
		t.Errorf("hizmet alan adı = %q", service.Domain)
	}

	// The extra must be attached to the service the same order created.
	var record models.ServiceAddon
	if err := f.svc.DB.Where("order_id = ?", result.Order.ID).First(&record).Error; err != nil {
		t.Fatalf("ek hizmet kaydı oluşmadı: %v", err)
	}
	if record.ServiceID != service.ID {
		t.Errorf("ek hizmet hizmete bağlanmadı: service_id = %d, beklenen %d",
			record.ServiceID, service.ID)
	}
	if !record.Recurring.Equal(decimal.NewFromInt(50)) {
		t.Errorf("ek hizmet tutarı = %v, beklenen 50", record.Recurring)
	}
}

func TestPlaceOrderRejectsInactiveClient(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	f.svc.DB.Model(&models.Client{}).Where("id = ?", f.client.ID).
		Update("status", models.ClientClosed)

	_, err := f.svc.Orders.Place(ctx, PlaceInput{
		ClientID: f.client.ID,
		Items: []CartItem{{
			Type: models.ItemProduct, ProductID: f.product.ID,
			BillingCycle: models.CycleAnnually, Quantity: 1,
		}},
		PaymentMethod: "banktransfer",
	})
	if err == nil {
		t.Fatal("kapalı hesap sipariş verebildi")
	}
}

func TestUpgradeQuoteCreditsUnusedTerm(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	// A second, pricier product in the same group is the upgrade target.
	target := models.Product{
		GroupID: f.product.GroupID, Name: "Profesyonel",
		Type: models.ProductHostingAccount, TaxProduct: true,
	}
	f.svc.DB.Create(&target)
	f.svc.DB.Create(&models.ProductPrice{
		RelType: "product", ProductID: target.ID, CurrencyID: f.currency.ID,
		Setup: decimal.Zero, Monthly: decimal.NewFromInt(200),
		Annually: decimal.NewFromInt(2000), Quarterly: decimal.NewFromInt(-1),
		SemiAnnually: decimal.NewFromInt(-1), Biennially: decimal.NewFromInt(-1),
		Triennially: decimal.NewFromInt(-1),
	})

	// An active service with exactly half its annual term left.
	start := f.svc.Today()
	due := start.AddDate(0, 0, 180)
	service := models.Service{
		ClientID: f.client.ID, ProductID: f.product.ID, Domain: "ornek.com",
		Status: models.SvcActive, BillingCycle: models.CycleAnnually,
		Recurring: decimal.NewFromInt(1000), RegDate: &start, NextDueDate: &due,
		Currency: f.currency.Code, CurrencyID: f.currency.ID,
	}
	if err := f.svc.DB.Create(&service).Error; err != nil {
		t.Fatalf("hizmet oluşturulamadı: %v", err)
	}

	quote, err := f.svc.Upgrades.Quote(ctx, UpgradeInput{
		ServiceID: service.ID, NewProductID: target.ID, NewCycle: models.CycleAnnually,
	})
	if err != nil {
		t.Fatalf("yükseltme fiyatlanamadı: %v", err)
	}

	if quote.NewProductID != target.ID {
		t.Errorf("hedef ürün kimliği = %d, beklenen %d", quote.NewProductID, target.ID)
	}
	if !quote.UnusedCredit.IsPositive() {
		t.Errorf("kullanılmayan süre alacağı = %v, pozitif olmalıydı", quote.UnusedCredit)
	}
	if quote.UnusedCredit.GreaterThan(decimal.NewFromInt(1000)) {
		t.Errorf("alacak (%v) mevcut dönem ücretini aşamaz", quote.UnusedCredit)
	}
	// Paying for the better plan must cost something after the credit.
	if !quote.AmountDue.IsPositive() {
		t.Errorf("ödenecek tutar = %v, pozitif olmalıydı", quote.AmountDue)
	}
	if quote.IsDowngrade {
		t.Error("daha pahalı pakete geçiş düşürme sayıldı")
	}
	if !quote.NextDueDate.After(time.Now()) {
		t.Errorf("sonraki ödeme tarihi geçmişte: %v", quote.NextDueDate)
	}
}

func TestAvailableUpgradesExcludesCurrentProduct(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	target := models.Product{
		GroupID: f.product.GroupID, Name: "Kurumsal", Type: models.ProductHostingAccount,
	}
	f.svc.DB.Create(&target)
	f.svc.DB.Create(&models.ProductPrice{
		RelType: "product", ProductID: target.ID, CurrencyID: f.currency.ID,
		Setup: decimal.Zero, Monthly: decimal.NewFromInt(300),
		Annually: decimal.NewFromInt(3000), Quarterly: decimal.NewFromInt(-1),
		SemiAnnually: decimal.NewFromInt(-1), Biennially: decimal.NewFromInt(-1),
		Triennially: decimal.NewFromInt(-1),
	})

	start := f.svc.Today()
	due := start.AddDate(1, 0, 0)
	service := models.Service{
		ClientID: f.client.ID, ProductID: f.product.ID, Status: models.SvcActive,
		BillingCycle: models.CycleAnnually, Recurring: decimal.NewFromInt(1000),
		RegDate: &start, NextDueDate: &due,
		Currency: f.currency.Code, CurrencyID: f.currency.ID,
	}
	f.svc.DB.Create(&service)

	options, err := f.svc.Upgrades.AvailableUpgrades(ctx, service.ID)
	if err != nil {
		t.Fatalf("yükseltme seçenekleri alınamadı: %v", err)
	}
	for _, option := range options {
		if option.NewProductID == f.product.ID {
			t.Error("mevcut ürün yükseltme seçeneği olarak sunuldu")
		}
	}
	if len(options) == 0 {
		t.Error("aynı gruptaki diğer ürün seçenek olarak sunulmadı")
	}
}

// ticketFixture builds a department and two client accounts so attachment
// visibility can be checked across account boundaries.
func TestTicketAttachmentsAreLoadedAndScoped(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	dept := models.TicketDepartment{Name: "Teknik"}
	if err := f.svc.DB.Create(&dept).Error; err != nil {
		t.Fatalf("departman oluşturulamadı: %v", err)
	}

	file := models.Attachment{
		RelType: "pending", Filename: "ekran.png", MimeType: "image/png",
		StoredName: "2026/01/test.png", Size: 1234, UploadedBy: "client:1",
	}
	if err := f.svc.DB.Create(&file).Error; err != nil {
		t.Fatalf("ek oluşturulamadı: %v", err)
	}

	clientID := f.client.ID
	ticket, err := f.svc.Tickets.Open(ctx, OpenInput{
		ClientID: &clientID, DepartmentID: dept.ID,
		Subject: "Ekli talep", Message: "Ekran görüntüsü ektedir.",
		AttachmentIDs: []uint{file.ID},
	})
	if err != nil {
		t.Fatalf("talep açılamadı: %v", err)
	}

	// Reading the ticket back must surface the file, otherwise an uploaded
	// screenshot is invisible to everyone.
	loaded, err := f.svc.Tickets.Get(ctx, ticket.ID)
	if err != nil {
		t.Fatalf("talep okunamadı: %v", err)
	}
	if len(loaded.Attachments) != 1 {
		t.Fatalf("ek sayısı = %d, beklenen 1", len(loaded.Attachments))
	}
	if loaded.Attachments[0].Filename != "ekran.png" {
		t.Errorf("ek adı = %q", loaded.Attachments[0].Filename)
	}
}

func TestReplyAttachmentsAttachToTheirReply(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	dept := models.TicketDepartment{Name: "Teknik"}
	f.svc.DB.Create(&dept)

	clientID := f.client.ID
	ticket, err := f.svc.Tickets.Open(ctx, OpenInput{
		ClientID: &clientID, DepartmentID: dept.ID,
		Subject: "Yanıt eki", Message: "İlk mesaj",
	})
	if err != nil {
		t.Fatalf("talep açılamadı: %v", err)
	}

	file := models.Attachment{
		RelType: "pending", Filename: "log.txt", MimeType: "text/plain",
		StoredName: "2026/01/log.txt", Size: 42,
	}
	f.svc.DB.Create(&file)

	if _, err := f.svc.Tickets.Reply(ctx, ReplyInput{
		TicketID: ticket.ID, Message: "Günlük ektedir",
		AttachmentIDs: []uint{file.ID},
	}, false); err != nil {
		t.Fatalf("yanıt gönderilemedi: %v", err)
	}

	loaded, err := f.svc.Tickets.Get(ctx, ticket.ID)
	if err != nil {
		t.Fatalf("talep okunamadı: %v", err)
	}
	if len(loaded.Attachments) != 0 {
		t.Errorf("yanıt eki talebin kendisine bağlandı: %d", len(loaded.Attachments))
	}
	if len(loaded.Replies) != 1 {
		t.Fatalf("yanıt sayısı = %d", len(loaded.Replies))
	}
	if len(loaded.Replies[0].Attachments) != 1 {
		t.Errorf("yanıt eki sayısı = %d, beklenen 1", len(loaded.Replies[0].Attachments))
	}
}

func TestOpenTicketDoesNotDeadlockWithColdSettingsCache(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	dept := models.TicketDepartment{Name: "Teknik"}
	f.svc.DB.Create(&dept)

	// SQLite serves one connection: reading settings from inside the ticket
	// transaction would wait forever for the connection that transaction holds.
	// Dropping the cache forces that read to be a real query.
	f.svc.Settings.Invalidate()

	done := make(chan error, 1)
	go func() {
		clientID := f.client.ID
		_, err := f.svc.Tickets.Open(ctx, OpenInput{
			ClientID: &clientID, DepartmentID: dept.ID,
			Subject: "Soğuk önbellek", Message: "Kilitlenmemeli",
		})
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("talep açılamadı: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("talep açma kilitlendi: işlem içinde ayar okunuyor olabilir")
	}
}

func TestInvoiceCreationSurvivesColdSettingsCache(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	// Today this path happens to warm the cache before its transaction opens,
	// via the tax calculation. That ordering is an accident, so this guards the
	// invariant directly: no settings read may sit inside the transaction,
	// because on SQLite it would wait on the connection that transaction holds.
	f.svc.Settings.Invalidate()

	done := make(chan error, 1)
	go func() {
		_, err := f.svc.Invoices.Create(ctx, CreateInput{
			ClientID: f.client.ID,
			Items: []LineInput{
				{Type: "item", Description: "Tek seferlik", Quantity: 1,
					UnitAmount: decimal.NewFromInt(100)},
			},
		})
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("fatura oluşturulamadı: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("fatura oluşturma kilitlendi")
	}
}

func TestOrderNumbersDoNotCollideWithExistingRecords(t *testing.T) {
	f := newOrderFixture(t)
	ctx := context.Background()

	// A migrated order can already hold the number a row count would pick, so
	// the allocator must skip past it instead of failing on the unique index.
	if err := f.svc.DB.Create(&models.Order{
		ClientID: f.client.ID, Number: "SIP-000001", Status: models.OrderCancelled,
		Currency: "TRY", CurrencyID: f.currency.ID, Amount: decimal.Zero,
	}).Error; err != nil {
		t.Fatalf("mevcut sipariş eklenemedi: %v", err)
	}

	result, err := f.svc.Orders.Place(ctx, PlaceInput{
		ClientID: f.client.ID,
		Items: []CartItem{{
			Type: models.ItemProduct, ProductID: f.product.ID,
			BillingCycle: models.CycleAnnually, Quantity: 1,
		}},
		PaymentMethod: "banktransfer",
	})
	if err != nil {
		t.Fatalf("sipariş verilemedi: %v", err)
	}
	if result.Order.Number == "SIP-000001" {
		t.Errorf("numara çakıştı: %s", result.Order.Number)
	}
}
