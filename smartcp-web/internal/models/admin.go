package models

import "time"

// Admin is a staff login with role based permissions (WHMCS tbladmins).
type Admin struct {
	SoftBase
	RoleID              uint       `gorm:"index" json:"role_id"`
	Username            string     `gorm:"size:64;uniqueIndex;not null" json:"username"`
	Email               string     `gorm:"size:190;uniqueIndex;not null" json:"email"`
	FirstName           string     `gorm:"size:120" json:"first_name"`
	LastName            string     `gorm:"size:120" json:"last_name"`
	PasswordHash        string     `gorm:"size:255" json:"-"`
	Signature           string     `gorm:"type:text" json:"signature"`
	Notes               string     `gorm:"type:text" json:"notes"`
	Active              bool       `gorm:"default:true" json:"active"`
	TwoFactor           bool       `json:"two_factor_enabled"`
	TwoFactorSecret     string     `gorm:"size:255" json:"-"`
	RecoveryCodes       StringList `gorm:"type:text" json:"-"`
	Departments         StringList `gorm:"type:text" json:"departments"` // support department ids
	Theme               string     `gorm:"size:32;default:system" json:"theme"`
	Language            string     `gorm:"size:8;default:tr" json:"language"`
	Timezone            string     `gorm:"size:64" json:"timezone"`
	AllowedIPs          StringList `gorm:"type:text" json:"allowed_ips"`
	TicketNotifications bool       `gorm:"default:true" json:"ticket_notifications"`
	FailedLogins        int        `json:"-"`
	LockedUntil         *time.Time `json:"-"`
	LastLoginAt         *time.Time `json:"last_login_at"`
	LastLoginIP         string     `gorm:"size:45" json:"last_login_ip"`
	LastSeenAt          *time.Time `gorm:"index" json:"last_seen_at"` // last authenticated request, throttled
	LegacyID            uint       `gorm:"index" json:"legacy_id,omitempty"`

	Role *AdminRole `gorm:"foreignKey:RoleID" json:"role,omitempty"`
}

// TableName pins the table name.
func (Admin) TableName() string { return "admins" }

// FullName renders the staff display name.
func (a Admin) FullName() string { return a.FirstName + " " + a.LastName }

// Locked reports whether the staff account is locked out.
func (a Admin) Locked() bool { return a.LockedUntil != nil && a.LockedUntil.After(time.Now()) }

// AdminRole is a named permission set (WHMCS tbladminroles).
type AdminRole struct {
	Base
	Name        string     `gorm:"size:120;uniqueIndex" json:"name"`
	Description string     `gorm:"size:255" json:"description"`
	Permissions StringList `gorm:"type:text" json:"permissions"`
	IsSuper     bool       `json:"is_super"` // bypasses every permission check
	LegacyID    uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (AdminRole) TableName() string { return "admin_roles" }

// Can reports whether the role grants a permission.
func (r AdminRole) Can(perm string) bool {
	if r.IsSuper {
		return true
	}
	return r.Permissions.Contains(perm) || r.Permissions.Contains("*")
}

// APICredential is a machine token for the admin API (WHMCS tblapi_credentials).
type APICredential struct {
	Base
	AdminID     uint       `gorm:"index" json:"admin_id"`
	Name        string     `gorm:"size:120" json:"name"`
	Identifier  string     `gorm:"size:64;uniqueIndex" json:"identifier"`
	SecretHash  string     `gorm:"size:255" json:"-"`
	Permissions StringList `gorm:"type:text" json:"permissions"`
	AllowedIPs  StringList `gorm:"type:text" json:"allowed_ips"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	ExpiresAt   *time.Time `json:"expires_at"`
	Revoked     bool       `json:"revoked"`
	LegacyID    uint       `gorm:"index" json:"legacy_id,omitempty"`
}

// TableName pins the table name.
func (APICredential) TableName() string { return "api_credentials" }

// Valid reports whether the credential may still be used.
func (c APICredential) Valid() bool {
	if c.Revoked {
		return false
	}
	return c.ExpiresAt == nil || c.ExpiresAt.After(time.Now())
}
