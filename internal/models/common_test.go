package models

import (
	"testing"
	"time"
)

func TestBillingCycleMonths(t *testing.T) {
	cases := map[BillingCycle]int{
		CycleOneTime: 0, CycleMonthly: 1, CycleQuarterly: 3,
		CycleSemiAnnually: 6, CycleAnnually: 12, CycleBiennially: 24,
		CycleTriennially: 36, CycleFree: 0,
	}
	for cycle, want := range cases {
		if got := cycle.Months(); got != want {
			t.Errorf("%s.Months() = %d, beklenen %d", cycle, got, want)
		}
	}
}

func TestBillingCycleNext(t *testing.T) {
	base := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)

	// A one-time cycle never advances.
	if got := CycleOneTime.Next(base); !got.Equal(base) {
		t.Errorf("tek seferlik dönem ilerledi: %v", got)
	}

	// Month arithmetic normalises 31 January + 1 month to 3 March in a
	// non-leap year, which is Go's documented AddDate behaviour.
	got := CycleMonthly.Next(base)
	want := time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("aylık dönem = %v, beklenen %v", got, want)
	}

	if got := CycleAnnually.Next(base); got.Year() != 2027 {
		t.Errorf("yıllık dönem yılı = %d, beklenen 2027", got.Year())
	}
}

func TestParseBillingCycle(t *testing.T) {
	cases := map[string]BillingCycle{
		"monthly": CycleMonthly, "Monthly": CycleMonthly,
		"semiannually": CycleSemiAnnually, "semi-annually": CycleSemiAnnually,
		"yearly": CycleAnnually, "annually": CycleAnnually,
		"onetime": CycleOneTime, "one-time": CycleOneTime,
	}
	for input, want := range cases {
		got, err := ParseBillingCycle(input)
		if err != nil {
			t.Errorf("ParseBillingCycle(%q) hata verdi: %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("ParseBillingCycle(%q) = %q, beklenen %q", input, got, want)
		}
	}

	if _, err := ParseBillingCycle("haftalık"); err == nil {
		t.Error("bilinmeyen dönem için hata bekleniyordu")
	}
}

func TestProductPriceFor(t *testing.T) {
	price := ProductPrice{
		Monthly:      NewMoney(100),
		Annually:     NewMoney(1000),
		Biennially:   NewMoney(-1), // not offered
		SetupMonthly: NewMoney(50),
	}

	recurring, setup, ok := price.For(CycleMonthly)
	if !ok || !recurring.Equal(NewMoney(100)) || !setup.Equal(NewMoney(50)) {
		t.Errorf("aylık fiyat = %v/%v ok=%v", recurring, setup, ok)
	}

	if _, _, ok := price.For(CycleBiennially); ok {
		t.Error("negatif fiyat satılabilir olarak raporlandı")
	}
}

func TestJSONMapRoundTrip(t *testing.T) {
	original := JSONMap{"package": "starter", "limit": float64(10)}

	stored, err := original.Value()
	if err != nil {
		t.Fatalf("Value() hata verdi: %v", err)
	}

	var restored JSONMap
	if err := restored.Scan(stored); err != nil {
		t.Fatalf("Scan() hata verdi: %v", err)
	}
	if restored.Get("package") != "starter" {
		t.Errorf("package = %q, beklenen starter", restored.Get("package"))
	}
}

func TestStringListLegacyCommaFormat(t *testing.T) {
	// Rows imported from WHMCS hold comma separated values, not JSON.
	var list StringList
	if err := list.Scan("com,net,org"); err != nil {
		t.Fatalf("Scan() hata verdi: %v", err)
	}
	if len(list) != 3 || list[0] != "com" {
		t.Errorf("virgüllü liste çözümlenemedi: %v", list)
	}
	if !list.Contains("net") {
		t.Error("Contains(net) false döndü")
	}
}

func TestInvoiceBalanceAndOverdue(t *testing.T) {
	now := time.Now()
	invoice := Invoice{
		Status:     InvoiceUnpaid,
		Total:      NewMoney(1000),
		AmountPaid: NewMoney(250),
		DueDate:    now.AddDate(0, 0, -1),
	}

	if !invoice.Balance().Equal(NewMoney(750)) {
		t.Errorf("Balance() = %v, beklenen 750", invoice.Balance())
	}
	if !invoice.Overdue(now) {
		t.Error("vadesi geçmiş fatura Overdue() false döndü")
	}

	invoice.Status = InvoicePaid
	if invoice.Overdue(now) {
		t.Error("ödenmiş fatura gecikmiş olarak raporlandı")
	}
}

func TestServiceBillable(t *testing.T) {
	active := Service{Status: SvcActive, BillingCycle: CycleMonthly}
	if !active.Billable() {
		t.Error("aktif aylık hizmet faturalanabilir değil")
	}

	oneTime := Service{Status: SvcActive, BillingCycle: CycleOneTime}
	if oneTime.Billable() {
		t.Error("tek seferlik hizmet faturalanabilir raporlandı")
	}

	cancelled := Service{Status: SvcTerminated, BillingCycle: CycleMonthly}
	if cancelled.Billable() {
		t.Error("sonlandırılmış hizmet faturalanabilir raporlandı")
	}

	noRenew := Service{Status: SvcActive, BillingCycle: CycleMonthly, DoNotRenew: true}
	if noRenew.Billable() {
		t.Error("yenilenmeyecek hizmet faturalanabilir raporlandı")
	}
}

func TestPayMethodExpired(t *testing.T) {
	card := PayMethod{Type: "CreditCard", ExpiryMonth: 6, ExpiryYear: 2026}

	if card.Expired(time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)) {
		t.Error("son kullanma ayı içindeki kart süresi dolmuş sayıldı")
	}
	if !card.Expired(time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)) {
		t.Error("süresi dolmuş kart geçerli sayıldı")
	}
}

func TestPromotionValidity(t *testing.T) {
	now := time.Now()
	past := now.AddDate(0, 0, -1)
	future := now.AddDate(0, 0, 1)

	if (Promotion{ExpirationDate: &past}).Valid(now) {
		t.Error("süresi dolmuş promosyon geçerli sayıldı")
	}
	if (Promotion{StartDate: &future}).Valid(now) {
		t.Error("başlamamış promosyon geçerli sayıldı")
	}
	if (Promotion{MaxUses: 5, Uses: 5}).Valid(now) {
		t.Error("kullanım limiti dolmuş promosyon geçerli sayıldı")
	}
	if !(Promotion{MaxUses: 5, Uses: 1}).Valid(now) {
		t.Error("geçerli promosyon reddedildi")
	}
}
