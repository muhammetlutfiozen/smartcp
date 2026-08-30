package models

import "time"

// Affiliate is a referral partner account (WHMCS tblaffiliates).
type Affiliate struct {
	Base
	ClientID       uint      `gorm:"uniqueIndex" json:"client_id"`
	Code           string    `gorm:"size:32;uniqueIndex" json:"code"`
	Date           time.Time `json:"date"`
	Visitors       int       `json:"visitors"`
	Balance        Money     `gorm:"type:decimal(20,6);default:0" json:"balance"`
	Withdrawn      Money     `gorm:"type:decimal(20,6);default:0" json:"withdrawn"`
	PayoutMethod   string    `gorm:"size:64" json:"payout_method"`
	PayoutDetails  JSONMap   `gorm:"type:text" json:"payout_details"`
	Active         bool      `gorm:"default:true" json:"active"`
	CommissionType string    `gorm:"size:16;default:percentage" json:"commission_type"`
	CommissionRate Money     `gorm:"type:decimal(8,4);default:0" json:"commission_rate"`
	LegacyID       uint      `gorm:"index" json:"legacy_id,omitempty"`

	Client *Client `gorm:"foreignKey:ClientID" json:"client,omitempty"`
}

// TableName pins the table name.
func (Affiliate) TableName() string { return "affiliates" }

// AffiliateReferral links a referred service to the affiliate (WHMCS tblaffiliatesaccounts).
type AffiliateReferral struct {
	Base
	AffiliateID uint       `gorm:"index" json:"affiliate_id"`
	ClientID    uint       `gorm:"index" json:"client_id"`
	ServiceID   uint       `gorm:"index" json:"service_id"`
	OrderID     uint       `json:"order_id"`
	Amount      Money      `gorm:"type:decimal(20,6);default:0" json:"amount"`
	Status      string     `gorm:"size:24;default:pending" json:"status"` // pending|cleared|cancelled
	ClearedAt   *time.Time `json:"cleared_at"`
	LegacyID    uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (AffiliateReferral) TableName() string { return "affiliate_referrals" }

// AffiliateCommission is a single earned commission entry (WHMCS tblaffiliatespending).
type AffiliateCommission struct {
	Base
	AffiliateID uint      `gorm:"index" json:"affiliate_id"`
	ReferralID  uint      `json:"referral_id"`
	ServiceID   uint      `json:"service_id"`
	InvoiceID   uint      `json:"invoice_id"`
	Amount      Money     `gorm:"type:decimal(20,6);default:0" json:"amount"`
	Date        time.Time `json:"date"`
	ClearDate   time.Time `json:"clear_date"`
	Status      string    `gorm:"size:24;default:pending" json:"status"` // pending|cleared|paid|cancelled
	Description string    `gorm:"size:255" json:"description"`
	LegacyID    uint      `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (AffiliateCommission) TableName() string { return "affiliate_commissions" }

// AffiliateWithdrawal is a payout request from an affiliate (WHMCS tblaffiliateswithdrawals).
type AffiliateWithdrawal struct {
	Base
	AffiliateID uint       `gorm:"index" json:"affiliate_id"`
	Amount      Money      `gorm:"type:decimal(20,6);default:0" json:"amount"`
	Method      string     `gorm:"size:64" json:"method"`
	Details     JSONMap    `gorm:"type:text" json:"details"`
	Status      string     `gorm:"size:24;default:requested" json:"status"` // requested|approved|paid|rejected
	Date        time.Time  `json:"date"`
	PaidAt      *time.Time `json:"paid_at"`
	AdminNotes  string     `gorm:"type:text" json:"admin_notes"`
	LegacyID    uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (AffiliateWithdrawal) TableName() string { return "affiliate_withdrawals" }

// AffiliateClick records a referral link hit for conversion reporting.
type AffiliateClick struct {
	Base
	AffiliateID uint      `gorm:"index" json:"affiliate_id"`
	IPAddress   string    `gorm:"size:45" json:"ip_address"`
	Referrer    string    `gorm:"size:512" json:"referrer"`
	LandingPage string    `gorm:"size:512" json:"landing_page"`
	Date        time.Time `gorm:"index" json:"date"`
	Converted   bool      `json:"converted"`
}

// TableName pins the table name.
func (AffiliateClick) TableName() string { return "affiliate_clicks" }
