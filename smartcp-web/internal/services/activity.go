package services

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/smartcp/smartcp/internal/auth"
	"github.com/smartcp/smartcp/internal/httpx"
	"github.com/smartcp/smartcp/internal/models"
)

// ActivityService writes the audit trail every administrative action lands in.
type ActivityService struct{ c *Container }

// Entry describes one auditable action.
type Entry struct {
	Action      string
	Entity      string
	EntityID    uint
	Description string
	ClientID    uint
	Changes     map[string]any
}

// Record writes an audit entry, deriving the actor from the request context.
func (s *ActivityService) Record(ctx context.Context, e Entry) {
	actor := auth.FromContext(ctx)

	log := models.ActivityLog{
		Date:        time.Now(),
		Action:      e.Action,
		Entity:      e.Entity,
		EntityID:    e.EntityID,
		Description: e.Description,
		ClientID:    e.ClientID,
	}
	if actor != nil {
		log.IPAddress = actor.IP
		log.Actor = actor.Name
		if actor.IsAdmin() {
			log.AdminID = actor.ID
		} else {
			if log.ClientID == 0 {
				log.ClientID = actor.ClientID
			}
		}
	}
	if e.Changes != nil {
		log.Changes = models.JSONMap(e.Changes)
	}

	if err := s.c.DB.WithContext(ctx).Create(&log).Error; err != nil {
		s.c.Log.Warn("işlem günlüğü yazılamadı",
			"action", e.Action, "error", err.Error(),
			"trace_id", httpx.TraceIDFrom(ctx))
	}
}

// Recordf writes an audit entry with a formatted description.
func (s *ActivityService) Recordf(ctx context.Context, action, entity string, id uint, format string, args ...any) {
	s.Record(ctx, Entry{
		Action:      action,
		Entity:      entity,
		EntityID:    id,
		Description: fmt.Sprintf(format, args...),
	})
}

// Diff renders the changed fields between two snapshots, so audit entries carry
// what actually changed rather than the whole record.
func Diff(before, after any) map[string]any {
	bMap, aMap := toMap(before), toMap(after)
	changes := map[string]any{}
	for key, newValue := range aMap {
		oldValue, existed := bMap[key]
		if !existed {
			changes[key] = map[string]any{"from": nil, "to": newValue}
			continue
		}
		if fmt.Sprint(oldValue) != fmt.Sprint(newValue) {
			changes[key] = map[string]any{"from": oldValue, "to": newValue}
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return changes
}

func toMap(v any) map[string]any {
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{}
	}
	out := map[string]any{}
	_ = json.Unmarshal(b, &out)
	// Never let a secret reach the audit trail through a struct snapshot.
	for _, key := range []string{"password", "password_hash", "secret", "token", "api_key"} {
		delete(out, key)
	}
	return out
}

// LoginAttempt records an authentication attempt for lockout and auditing.
func (s *ActivityService) LoginAttempt(ctx context.Context, identity, scope, ip, agent, reason string, success bool) {
	attempt := models.LoginAttempt{
		Identity:  identity,
		Scope:     scope,
		IPAddress: ip,
		Success:   success,
		Reason:    reason,
		UserAgent: agent,
		Date:      time.Now(),
	}
	if err := s.c.DB.WithContext(ctx).Create(&attempt).Error; err != nil {
		s.c.Log.Warn("giriş denemesi kaydedilemedi", "error", err.Error())
	}
}

// Prune deletes audit rows older than the retention window.
func (s *ActivityService) Prune(ctx context.Context, retention time.Duration) (int64, error) {
	cutoff := time.Now().Add(-retention)
	res := s.c.DB.WithContext(ctx).Where("date < ?", cutoff).Delete(&models.ActivityLog{})
	if res.Error != nil {
		return 0, res.Error
	}
	deleted := res.RowsAffected

	// Module and login logs are noisier, so they share the same window.
	if r := s.c.DB.WithContext(ctx).Where("date < ?", cutoff).Delete(&models.ModuleLog{}); r.Error == nil {
		deleted += r.RowsAffected
	}
	if r := s.c.DB.WithContext(ctx).Where("date < ?", cutoff).Delete(&models.LoginAttempt{}); r.Error == nil {
		deleted += r.RowsAffected
	}
	return deleted, nil
}
