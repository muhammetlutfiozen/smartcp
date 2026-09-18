package tasks

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/shopspring/decimal"

	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/modules"
	"github.com/smartcp/smartcp/internal/services"
)

// registerDefaults installs the bundled automation tasks. The schedules use
// six-field cron expressions (seconds first).
func (s *Scheduler) registerDefaults() {
	s.Register(Task{
		Name: "invoices.generate", Title: "Fatura Oluşturma", Schedule: "0 5 2 * * *",
		Description: "Yaklaşan hizmet ve alan adı yenilemeleri için fatura üretir.",
		Run:         s.generateInvoices,
	})
	s.Register(Task{
		Name: "invoices.reminders", Title: "Ödeme Hatırlatmaları", Schedule: "0 15 8 * * *",
		Description: "Vadesi yaklaşan ve geçen faturalar için hatırlatma gönderir.",
		Run:         s.invoiceReminders,
	})
	s.Register(Task{
		Name: "invoices.capture", Title: "Otomatik Tahsilat", Schedule: "0 25 3 * * *",
		Description: "Kayıtlı kartlardan vadesi gelen faturaları tahsil eder.",
		Run:         s.captureInvoices,
	})
	s.Register(Task{
		Name: "invoices.late_fees", Title: "Gecikme Bedelleri", Schedule: "0 35 4 * * *",
		Description: "Gecikmiş faturalara gecikme bedeli ekler.",
		Run:         s.applyLateFees,
	})
	s.Register(Task{
		Name: "services.suspend", Title: "Otomatik Askıya Alma", Schedule: "0 45 4 * * *",
		Description: "Ödenmemiş faturası olan hizmetleri askıya alır.",
		Run:         s.suspendOverdue,
	})
	s.Register(Task{
		Name: "services.terminate", Title: "Otomatik Sonlandırma", Schedule: "0 55 4 * * *",
		Description: "Uzun süredir askıda olan hizmetleri sonlandırır.",
		Run:         s.terminateOverdue,
	})
	s.Register(Task{
		Name: "services.usage", Title: "Kullanım Verisi", Schedule: "0 0 */6 * * *",
		Description: "Sunuculardan disk ve trafik kullanımını çeker.",
		Run:         s.syncUsage,
	})
	s.Register(Task{
		Name: "domains.sync", Title: "Alan Adı Senkronizasyonu", Schedule: "0 10 5 * * *",
		Description: "Kayıt firmalarından alan adı durum ve bitiş tarihlerini günceller.",
		Run:         s.syncDomains,
	})
	s.Register(Task{
		Name: "domains.transfer_sync", Title: "Transfer Takibi", Schedule: "0 20 */4 * * *",
		Description: "Devam eden alan adı transferlerinin durumunu kontrol eder.",
		Run:         s.syncTransfers,
	})
	s.Register(Task{
		Name: "domains.expiry_notices", Title: "Alan Adı Uyarıları", Schedule: "0 30 8 * * *",
		Description: "Süresi dolmak üzere olan alan adları için bildirim gönderir.",
		Run:         s.domainExpiryNotices,
	})
	s.Register(Task{
		Name: "servers.health", Title: "Sunucu Sağlığı", Schedule: "0 0 */2 * * *",
		Description: "Sunucu bağlantılarını kontrol eder ve erişilemeyenleri bildirir.",
		Run:         s.checkServers,
	})
	s.Register(Task{
		Name: "modules.queue", Title: "Modül Kuyruğu", Schedule: "0 */10 * * * *",
		Description: "Başarısız sağlama işlemlerini yeniden dener.",
		Run:         s.runModuleQueue,
	})
	s.Register(Task{
		Name: "tickets.auto_close", Title: "Talep Otomatik Kapatma", Schedule: "0 40 6 * * *",
		Description: "Yanıtlanmış ve hareketsiz destek taleplerini kapatır.",
		Run:         s.autoCloseTickets,
	})
	s.Register(Task{
		Name: "tickets.escalate", Title: "Talep Yükseltme", Schedule: "0 */15 * * * *",
		Description: "Yanıtlanmayan talepleri tanımlı kurallara göre yükseltir.",
		Run:         s.escalateTickets,
	})
	s.Register(Task{
		Name: "affiliates.clear", Title: "Komisyon Onayı", Schedule: "0 50 5 * * *",
		Description: "Bekleme süresi dolan ortaklık komisyonlarını bakiyeye aktarır.",
		Run:         s.clearCommissions,
	})
	s.Register(Task{
		Name: "currency.rates", Title: "Döviz Kurları", Schedule: "0 0 6 * * *",
		Description: "Merkez bankası referans kurlarını günceller.",
		Run:         s.updateRates,
	})
	s.Register(Task{
		Name: "support.mail_pipe", Title: "E-posta ile Talep", Schedule: "0 */3 * * * *",
		Description: "Destek posta kutularını okuyup gelen e-postaları talebe dönüştürür.",
		Run:         s.pipeMail,
	})
	s.Register(Task{
		Name: "addons.cron", Title: "Eklenti Görevleri", Schedule: "0 15 7 * * *",
		Description: "Zamanlanmış işi olan etkin eklentilere sıra verir.",
		Run:         s.runAddons,
	})
	s.Register(Task{
		Name: "system.cleanup", Title: "Günlük Temizliği", Schedule: "0 0 1 * * 0",
		Description: "Eski günlük kayıtlarını, oturumları ve bağlanmamış dosyaları temizler.",
		Run:         s.cleanup,
	})
}

// generateInvoices issues renewal invoices for services and domains whose next
// due date falls inside the configured lead time.
func (s *Scheduler) generateInvoices(ctx context.Context) (Result, error) {
	leadDays := s.svc.Settings.Int(ctx, services.SetInvoiceGenDays, 14)
	horizon := s.svc.Today().AddDate(0, 0, leadDays)
	result := Result{}

	// Group everything due per client so one invoice can cover several items,
	// unless the client asked for separate invoices.
	var dueServices []models.Service
	if err := s.svc.DB.WithContext(ctx).
		Where("status IN ? AND do_not_renew = ? AND billing_cycle <> ? AND next_invoice_date <= ?",
			[]models.ServiceStatus{models.SvcActive, models.SvcSuspended}, false,
			models.CycleOneTime, horizon).
		Find(&dueServices).Error; err != nil {
		return result, err
	}

	var dueDomains []models.Domain
	if err := s.svc.DB.WithContext(ctx).
		Where("status IN ? AND do_not_renew = ? AND next_due_date <= ?",
			[]models.DomainStatus{models.DomainActive, models.DomainExpired}, false, horizon).
		Find(&dueDomains).Error; err != nil {
		return result, err
	}

	byClient := map[uint][]services.LineInput{}
	serviceIDs := map[uint][]uint{}
	domainIDs := map[uint][]uint{}

	for _, svc := range dueServices {
		if !svc.Billable() {
			continue
		}
		var product models.Product
		name := "Hizmet"
		taxed := true
		if err := s.svc.DB.WithContext(ctx).First(&product, svc.ProductID).Error; err == nil {
			name = product.Name
			taxed = product.TaxProduct
		}
		period := ""
		if svc.NextDueDate != nil {
			period = svc.NextDueDate.Format("02.01.2006") + " - " +
				svc.BillingCycle.Next(*svc.NextDueDate).Format("02.01.2006")
		}
		byClient[svc.ClientID] = append(byClient[svc.ClientID], services.LineInput{
			Type: "hosting", RelID: svc.ID, Quantity: 1,
			Description: fmt.Sprintf("%s — %s (%s) %s", name, svc.Domain, svc.BillingCycle.Label(), period),
			UnitAmount:  svc.Recurring, Taxed: taxed,
			PeriodStart: svc.NextDueDate,
		})
		serviceIDs[svc.ClientID] = append(serviceIDs[svc.ClientID], svc.ID)
	}

	for _, domain := range dueDomains {
		years := domain.RegistrationPeriod
		if years < 1 {
			years = 1
		}
		byClient[domain.ClientID] = append(byClient[domain.ClientID], services.LineInput{
			Type: "domainrenew", RelID: domain.ID, Quantity: 1,
			Description: fmt.Sprintf("Alan adı yenileme: %s (%d yıl)", domain.Name, years),
			UnitAmount:  domain.Recurring, Taxed: true,
		})
		domainIDs[domain.ClientID] = append(domainIDs[domain.ClientID], domain.ID)
	}

	// Ad-hoc billable items ride along on the same invoice.
	var billables []models.BillableItem
	s.svc.DB.WithContext(ctx).
		Where("invoice_id = 0 AND due_date <= ?", horizon).Find(&billables)
	billableIDs := map[uint][]uint{}
	for _, item := range billables {
		byClient[item.ClientID] = append(byClient[item.ClientID], services.LineInput{
			Type: "item", RelID: item.ID, Quantity: maxInt(item.Quantity, 1),
			Description: item.Description, UnitAmount: item.UnitAmount, Taxed: item.Taxed,
		})
		billableIDs[item.ClientID] = append(billableIDs[item.ClientID], item.ID)
	}

	for clientID, lines := range byClient {
		if len(lines) == 0 {
			continue
		}
		invoice, err := s.svc.Invoices.Create(ctx, services.CreateInput{
			ClientID: clientID, Items: lines, ApplyCredit: true, SendEmail: true,
		})
		if err != nil {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("müşteri %d faturalandırılamadı: %v", clientID, err))
			continue
		}

		// Move the next invoice date forward so the same period is not billed
		// twice on the following run.
		for _, id := range serviceIDs[clientID] {
			s.svc.DB.WithContext(ctx).Model(&models.Service{}).Where("id = ?", id).
				Update("next_invoice_date", horizon.AddDate(0, 0, 1))
		}
		for _, id := range billableIDs[clientID] {
			s.svc.DB.WithContext(ctx).Model(&models.BillableItem{}).Where("id = ?", id).
				Update("invoice_id", invoice.ID)
		}
		result.Processed++
	}

	result.Message = fmt.Sprintf("%d fatura oluşturuldu (%d hizmet, %d alan adı)",
		result.Processed, len(dueServices), len(dueDomains))
	return result, nil
}

// invoiceReminders sends the staged payment reminders.
func (s *Scheduler) invoiceReminders(ctx context.Context) (Result, error) {
	today := s.svc.Today()
	result := Result{}
	overdue := 0

	// Stage 1: due soon. Stage 2 and 3: overdue.
	stages := []struct {
		field    string
		template string
		match    func(due time.Time) bool
	}{
		{"first_reminder_at", "invoice_due_reminder",
			func(due time.Time) bool { return due.After(today) && due.Before(today.AddDate(0, 0, 4)) }},
		{"second_reminder_at", "invoice_overdue_first",
			func(due time.Time) bool { return due.Before(today) && due.After(today.AddDate(0, 0, -8)) }},
		{"third_reminder_at", "invoice_overdue_final",
			func(due time.Time) bool { return due.Before(today.AddDate(0, 0, -8)) }},
	}

	var invoices []models.Invoice
	if err := s.svc.DB.WithContext(ctx).
		Where("status = ?", models.InvoiceUnpaid).Limit(2000).Find(&invoices).Error; err != nil {
		return result, err
	}

	for _, invoice := range invoices {
		var client models.Client
		if err := s.svc.DB.WithContext(ctx).First(&client, invoice.ClientID).Error; err != nil {
			continue
		}
		if client.OverrideDueNotices {
			continue
		}

		for _, stage := range stages {
			if !stage.match(invoice.DueDate) {
				continue
			}
			// Each stage fires at most once per invoice.
			var alreadySent bool
			switch stage.field {
			case "first_reminder_at":
				alreadySent = invoice.FirstReminderAt != nil
			case "second_reminder_at":
				alreadySent = invoice.SecondReminderAt != nil
			default:
				alreadySent = invoice.ThirdReminderAt != nil
			}
			if alreadySent {
				break
			}

			s.svc.Mail.SendTemplate(ctx, stage.template, invoice.ClientID, map[string]any{
				"invoice_number":  invoice.Number,
				"invoice_total":   invoice.Total.StringFixed(2),
				"invoice_balance": invoice.Balance().StringFixed(2),
				"invoice_due":     invoice.DueDate.Format("02.01.2006"),
				"invoice_link": s.svc.Cfg.App.ClientURL + "/faturalar/" +
					strconv.FormatUint(uint64(invoice.ID), 10),
			})
			now := time.Now()
			s.svc.DB.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", invoice.ID).
				Update(stage.field, now)
			result.Processed++

			// The first overdue stage is the event; later stages are the same
			// invoice, still unpaid.
			if stage.field == "second_reminder_at" {
				overdue++
				s.svc.Notify.Client(ctx, invoice.ClientID,
					"Faturanızın ödeme süresi geçti: "+invoice.Number,
					fmt.Sprintf("%s %s bakiye, vade %s", invoice.Balance().StringFixed(2),
						invoice.Currency, invoice.DueDate.Format("02.01.2006")),
					"error", "/panel/faturalar/"+strconv.FormatUint(uint64(invoice.ID), 10))
				s.svc.Notify.Dispatch(ctx, services.EventInvoiceOverdue, modules.Notification{
					Title: "Fatura gecikti: " + invoice.Number,
					Message: fmt.Sprintf("%s — %s %s, vade %s", client.DisplayName(),
						invoice.Balance().StringFixed(2), invoice.Currency,
						invoice.DueDate.Format("02.01.2006")),
					Level: modules.LevelWarning,
					URL:   s.svc.Cfg.App.URL + "/admin/faturalar/" + strconv.FormatUint(uint64(invoice.ID), 10),
					Attributes: map[string]string{
						"Fatura": invoice.Number, "Müşteri": client.DisplayName(),
						"Bakiye": invoice.Balance().StringFixed(2) + " " + invoice.Currency,
					},
				})
			}
			break
		}
	}

	if overdue > 0 {
		s.svc.Notify.Admin(ctx, 0, fmt.Sprintf("%d fatura gecikmeye düştü", overdue),
			"Hatırlatmalar müşterilere gönderildi.", "warning", "/admin/faturalar?status=overdue")
	}
	result.Message = fmt.Sprintf("%d hatırlatma gönderildi", result.Processed)
	return result, nil
}

// captureInvoices charges stored payment methods for invoices coming due.
func (s *Scheduler) captureInvoices(ctx context.Context) (Result, error) {
	leadDays := s.svc.Settings.Int(ctx, services.SetCCProcessDays, 3)
	horizon := s.svc.Today().AddDate(0, 0, leadDays)
	result := Result{}

	var invoices []models.Invoice
	if err := s.svc.DB.WithContext(ctx).
		Where("status = ? AND due_date <= ? AND payment_attempts < ?",
			models.InvoiceUnpaid, horizon, 6).
		Limit(500).Find(&invoices).Error; err != nil {
		return result, err
	}

	for _, invoice := range invoices {
		// Space retries out so a declining card is not hammered daily.
		if invoice.LastCaptureAttempt != nil &&
			time.Since(*invoice.LastCaptureAttempt) < 48*time.Hour {
			continue
		}
		capture, err := s.svc.Payments.CaptureStored(ctx, invoice.ID)
		if err != nil {
			continue
		}
		if capture.Success {
			result.Processed++
		}
	}

	result.Message = fmt.Sprintf("%d fatura otomatik tahsil edildi", result.Processed)
	return result, nil
}

// applyLateFees charges the configured late payment fee.
func (s *Scheduler) applyLateFees(ctx context.Context) (Result, error) {
	result := Result{}
	minDays := s.svc.Settings.Int(ctx, services.SetLateFeeMinDays, 3)
	cutoff := s.svc.Today().AddDate(0, 0, -minDays)

	var invoices []models.Invoice
	if err := s.svc.DB.WithContext(ctx).
		Joins("JOIN clients ON clients.id = invoices.client_id").
		Where("invoices.status = ? AND invoices.due_date < ? AND clients.late_fee_exempt = ?",
			models.InvoiceUnpaid, cutoff, false).
		Limit(500).Find(&invoices).Error; err != nil {
		return result, err
	}

	for _, invoice := range invoices {
		if err := s.svc.Invoices.AddLateFee(ctx, invoice.ID); err != nil {
			result.Warnings = append(result.Warnings, err.Error())
			continue
		}
		result.Processed++
	}
	result.Message = fmt.Sprintf("%d faturaya gecikme bedeli eklendi", result.Processed)
	return result, nil
}

// suspendOverdue suspends services whose invoice has been unpaid too long.
func (s *Scheduler) suspendOverdue(ctx context.Context) (Result, error) {
	result := Result{}
	graceDays := s.svc.Settings.Int(ctx, services.SetSuspendDays, 7)
	if graceDays <= 0 {
		result.Message = "Otomatik askıya alma kapalı"
		return result, nil
	}
	cutoff := s.svc.Today().AddDate(0, 0, -graceDays)

	// A service is suspended only when its own renewal invoice is overdue.
	var candidates []models.Service
	err := s.svc.DB.WithContext(ctx).
		Joins("JOIN invoice_items ON invoice_items.rel_id = services.id AND invoice_items.type = 'hosting'").
		Joins("JOIN invoices ON invoices.id = invoice_items.invoice_id").
		Where("services.status = ? AND services.override_auto_suspend = ? AND invoices.status = ? AND invoices.due_date < ?",
			models.SvcActive, false, models.InvoiceUnpaid, cutoff).
		Distinct("services.*").Limit(500).Find(&candidates).Error
	if err != nil {
		return result, err
	}

	for _, svc := range candidates {
		if svc.OverrideSuspendUntil != nil && svc.OverrideSuspendUntil.After(time.Now()) {
			continue
		}
		if err := s.svc.Provisioning.Suspend(ctx, svc.ID, "Ödenmemiş fatura nedeniyle askıya alındı"); err != nil {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("%s askıya alınamadı: %v", svc.Domain, err))
			continue
		}
		result.Processed++
	}
	result.Message = fmt.Sprintf("%d hizmet askıya alındı", result.Processed)
	return result, nil
}

// terminateOverdue terminates services that stayed suspended past the window.
func (s *Scheduler) terminateOverdue(ctx context.Context) (Result, error) {
	result := Result{}
	days := s.svc.Settings.Int(ctx, services.SetTerminateDays, 30)
	if days <= 0 {
		result.Message = "Otomatik sonlandırma kapalı"
		return result, nil
	}
	cutoff := time.Now().AddDate(0, 0, -days)

	var candidates []models.Service
	if err := s.svc.DB.WithContext(ctx).
		Where("status = ? AND suspended_at IS NOT NULL AND suspended_at < ?",
			models.SvcSuspended, cutoff).
		Limit(200).Find(&candidates).Error; err != nil {
		return result, err
	}

	for _, svc := range candidates {
		if err := s.svc.Provisioning.Terminate(ctx, svc.ID); err != nil {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("%s sonlandırılamadı: %v", svc.Domain, err))
			continue
		}
		result.Processed++
	}
	result.Message = fmt.Sprintf("%d hizmet sonlandırıldı", result.Processed)
	return result, nil
}

// syncUsage refreshes disk and bandwidth readings.
func (s *Scheduler) syncUsage(ctx context.Context) (Result, error) {
	updated, err := s.svc.Provisioning.SyncUsage(ctx)
	return Result{Processed: updated,
		Message: fmt.Sprintf("%d hizmetin kullanım verisi güncellendi", updated)}, err
}

// syncDomains refreshes registrar-side domain state.
func (s *Scheduler) syncDomains(ctx context.Context) (Result, error) {
	if !s.svc.Settings.Bool(ctx, services.SetDomainSyncEnable, true) {
		return Result{Message: "Alan adı senkronizasyonu kapalı"}, nil
	}
	synced, err := s.svc.Domains.SyncAll(ctx, 500)
	return Result{Processed: synced,
		Message: fmt.Sprintf("%d alan adı senkronize edildi", synced)}, err
}

// syncTransfers polls inbound transfers.
func (s *Scheduler) syncTransfers(ctx context.Context) (Result, error) {
	completed, err := s.svc.Domains.TransferSync(ctx)
	return Result{Processed: completed,
		Message: fmt.Sprintf("%d transfer tamamlandı", completed)}, err
}

// domainExpiryNotices warns clients about domains coming up for renewal.
func (s *Scheduler) domainExpiryNotices(ctx context.Context) (Result, error) {
	result := Result{}
	today := s.svc.Today()

	// One notice per milestone, matching the WHMCS 30/14/7/1 day cadence.
	for _, days := range []int{30, 14, 7, 1} {
		target := today.AddDate(0, 0, days)
		var domains []models.Domain
		if err := s.svc.DB.WithContext(ctx).
			Where("status = ? AND expiry_date >= ? AND expiry_date < ?",
				models.DomainActive, target, target.AddDate(0, 0, 1)).
			Find(&domains).Error; err != nil {
			continue
		}
		for _, domain := range domains {
			s.svc.Mail.SendTemplate(ctx, "domain_expiry_notice", domain.ClientID, map[string]any{
				"domain_name":  domain.Name,
				"expiry_date":  domain.ExpiryDate.Format("02.01.2006"),
				"days_left":    days,
				"renewal_cost": domain.Recurring.StringFixed(2),
			})
			// The customer sees it in the panel too; the rules decide who else
			// hears about it.
			s.svc.Notify.Client(ctx, domain.ClientID,
				fmt.Sprintf("%s alan adınızın süresi %d gün içinde doluyor", domain.Name, days),
				"Kesinti yaşamamak için yenilemeyi tamamlayın.", "warning",
				"/panel/alan-adlari/"+strconv.FormatUint(uint64(domain.ID), 10))
			s.svc.Notify.Dispatch(ctx, services.EventDomainExpiring, modules.Notification{
				Title:   fmt.Sprintf("Alan adı süresi doluyor: %s (%d gün)", domain.Name, days),
				Message: "Son kullanma: " + domain.ExpiryDate.Format("02.01.2006"),
				Level:   modules.LevelWarning,
				URL:     s.svc.Cfg.App.URL + "/admin/alan-adlari/" + strconv.FormatUint(uint64(domain.ID), 10),
				Attributes: map[string]string{
					"Alan adı": domain.Name, "Kalan gün": strconv.Itoa(days),
				},
			})
			result.Processed++
		}
	}
	// One line in the staff bell for the whole run, not one per domain.
	if result.Processed > 0 {
		s.svc.Notify.Admin(ctx, 0, fmt.Sprintf("%d alan adının süresi dolmak üzere", result.Processed),
			"Uyarılar müşterilere gönderildi.", "warning", "/admin/alan-adlari")
	}
	result.Message = fmt.Sprintf("%d alan adı uyarısı gönderildi", result.Processed)
	return result, nil
}

// checkServers probes every provisioning target and alerts on failures.
func (s *Scheduler) checkServers(ctx context.Context) (Result, error) {
	result := Result{}
	var servers []models.Server
	if err := s.svc.DB.WithContext(ctx).
		Where("active = ? AND disabled = ?", true, false).Find(&servers).Error; err != nil {
		return result, err
	}

	for _, server := range servers {
		wasReachable := server.Reachable
		status, err := s.svc.Provisioning.TestServer(ctx, server.ID)
		result.Processed++

		if err != nil || !status.Reachable {
			// Only alert on the transition, so a long outage does not spam.
			if wasReachable {
				s.svc.Notify.Dispatch(ctx, services.EventServerDown, modules.Notification{
					Title:   "Sunucuya erişilemiyor: " + server.Name,
					Message: status.Message,
					Level:   modules.LevelError,
					Attributes: map[string]string{
						"Sunucu": server.Name, "Adres": server.Hostname, "Modül": server.Module,
					},
				})
			}
			result.Warnings = append(result.Warnings, server.Name+": "+status.Message)
		}
	}
	result.Message = fmt.Sprintf("%d sunucu kontrol edildi", result.Processed)
	return result, nil
}

// runModuleQueue retries parked provisioning calls.
func (s *Scheduler) runModuleQueue(ctx context.Context) (Result, error) {
	processed, err := s.svc.Provisioning.RunQueue(ctx)
	return Result{Processed: processed,
		Message: fmt.Sprintf("%d kuyruk işlemi tamamlandı", processed)}, err
}

// autoCloseTickets closes inactive answered tickets.
func (s *Scheduler) autoCloseTickets(ctx context.Context) (Result, error) {
	closed, err := s.svc.Tickets.AutoClose(ctx)
	return Result{Processed: int(closed),
		Message: fmt.Sprintf("%d destek talebi kapatıldı", closed)}, err
}

// escalateTickets applies the escalation rules.
func (s *Scheduler) escalateTickets(ctx context.Context) (Result, error) {
	escalated, err := s.svc.Tickets.Escalate(ctx)
	return Result{Processed: escalated,
		Message: fmt.Sprintf("%d talep yükseltildi", escalated)}, err
}

// clearCommissions matures affiliate commissions.
func (s *Scheduler) clearCommissions(ctx context.Context) (Result, error) {
	cleared, err := s.svc.Affiliates.ClearCommissions(ctx)
	return Result{Processed: cleared,
		Message: fmt.Sprintf("%d komisyon onaylandı", cleared)}, err
}

// updateRates refreshes currency exchange rates.
func (s *Scheduler) updateRates(ctx context.Context) (Result, error) {
	updated, err := s.svc.Pricing.UpdateRates(ctx)
	if err != nil {
		return Result{}, err
	}
	return Result{Processed: updated,
		Message: fmt.Sprintf("%d para biriminin kuru güncellendi", updated)}, nil
}

// pipeMail turns incoming support e-mail into tickets and replies.
func (s *Scheduler) pipeMail(ctx context.Context) (Result, error) {
	results, err := s.svc.MailPipe.PollAll(ctx)
	if err != nil {
		return Result{}, err
	}

	out := Result{}
	for _, item := range results {
		out.Processed += item.Tickets + item.Replies
		for _, warning := range item.Errors {
			out.Warnings = append(out.Warnings, item.Department+": "+warning)
		}
	}
	out.Message = fmt.Sprintf("%d posta kutusundan %d kayıt işlendi", len(results), out.Processed)
	return out, nil
}

// cleanup prunes old logs and expired sessions.
func (s *Scheduler) cleanup(ctx context.Context) (Result, error) {
	result := Result{}

	deleted, err := s.svc.Activity.Prune(ctx, 180*24*time.Hour)
	if err != nil {
		return result, err
	}
	result.Processed = int(deleted)

	// Refresh tokens that expired more than a week ago serve no purpose.
	cutoff := time.Now().AddDate(0, 0, -7)
	if res := s.svc.DB.WithContext(ctx).
		Where("expires_at < ? OR revoked_at < ?", cutoff, cutoff).
		Delete(&models.RefreshToken{}); res.Error == nil {
		result.Processed += int(res.RowsAffected)
	}
	// Abandoned carts.
	if res := s.svc.DB.WithContext(ctx).
		Where("expires_at < ?", time.Now()).Delete(&models.Cart{}); res.Error == nil {
		result.Processed += int(res.RowsAffected)
	}
	// Completed queue entries older than a month.
	if res := s.svc.DB.WithContext(ctx).
		Where("completed = ? AND updated_at < ?", true, time.Now().AddDate(0, -1, 0)).
		Delete(&models.ModuleQueue{}); res.Error == nil {
		result.Processed += int(res.RowsAffected)
	}

	// Uploads that were never linked to a ticket are dead weight on disk.
	if orphans, err := s.svc.Storage.PruneOrphans(ctx, 48*time.Hour); err == nil {
		result.Processed += orphans
	}

	result.Message = fmt.Sprintf("%d eski kayıt temizlendi", result.Processed)
	return result, nil
}

func maxInt(v, min int) int {
	if v < min {
		return min
	}
	return v
}

// ensure decimal stays referenced for future monetary task additions.
var _ = decimal.Zero

// runAddons gives every active addon that implements CronAware a turn. One
// addon failing is reported, not fatal: the others still run.
func (s *Scheduler) runAddons(ctx context.Context) (Result, error) {
	ran, err := s.svc.AddonModules.RunCron(ctx)
	result := Result{Processed: ran}
	if err != nil {
		result.Message = err.Error()
		return result, err
	}
	result.Message = fmt.Sprintf("%d eklenti görevi çalıştı", ran)
	return result, nil
}
