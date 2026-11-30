package worker

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	"project/internal/config"
	"project/internal/database"
	"project/internal/models"
	"project/internal/observability"

	"gopkg.in/gomail.v2"
	"gorm.io/gorm"
)

func ProcessOutboxOnce(db *gorm.DB, cfg config.Config) int {
	var events []models.OutboxEvent
	if err := db.Raw("SELECT * FROM carequeue_claim_outbox_events(?)", 25).Scan(&events).Error; err != nil {
		observability.Logger.Error("outbox_claim_failed", slog.String("error", err.Error()))
		return 0
	}

	processed := 0
	for _, ev := range events {
		deliverErr := deliverEvent(cfg, ev)
		now := time.Now()
		_ = database.WithTenantTx(db, ev.OrganizationID, func(tx *gorm.DB) error {
			if deliverErr == nil {
				if err := tx.Model(&models.OutboxEvent{}).
					Where("id = ? AND organization_id = ?", ev.ID, ev.OrganizationID).
					Updates(map[string]any{
						"status":       "delivered",
						"delivered_at": &now,
						"last_error":   "",
					}).Error; err == nil {
					observability.GlobalMetrics.OutboxDeliveredTotal.Add(1)
					processed++
				}
				return nil
			}

			nextAttempts := ev.Attempts + 1
			if nextAttempts >= ev.MaxAttempts {
				_ = tx.Model(&models.OutboxEvent{}).
					Where("id = ? AND organization_id = ?", ev.ID, ev.OrganizationID).
					Updates(map[string]any{
						"status":     "dead_letter",
						"attempts":   nextAttempts,
						"last_error": deliverErr.Error(),
					}).Error
				observability.GlobalMetrics.OutboxDeadLetterTotal.Add(1)
				observability.Logger.Error("outbox_dead_letter",
					slog.Uint64("event_id", uint64(ev.ID)),
					slog.Uint64("org_id", uint64(ev.OrganizationID)),
					slog.String("error", deliverErr.Error()),
				)
			} else {
				backoffSec := math.Pow(2, float64(nextAttempts)) * 5
				_ = tx.Model(&models.OutboxEvent{}).
					Where("id = ? AND organization_id = ?", ev.ID, ev.OrganizationID).
					Updates(map[string]any{
						"status":        "pending",
						"attempts":      nextAttempts,
						"next_retry_at": now.Add(time.Duration(backoffSec) * time.Second),
						"last_error":    deliverErr.Error(),
					}).Error
			}
			return nil
		})
	}
	return processed
}

func deliverEvent(cfg config.Config, ev models.OutboxEvent) error {
	if cfg.SMTPHost == "" || cfg.SMTPUser == "" || cfg.SMTPPass == "" || ev.RecipientEmail == "" {
		// In-app notification is already persisted; SMTP delivery skipped when unconfigured.
		return nil
	}
	from := cfg.SMTPFrom
	if from == "" {
		from = cfg.SMTPUser
	}
	m := gomail.NewMessage()
	m.SetHeader("From", from)
	m.SetHeader("To", ev.RecipientEmail)
	m.SetHeader("Subject", fmt.Sprintf("[CareQueue] %s", ev.Title))
	m.SetBody("text/plain", ev.Message)

	d := gomail.NewDialer(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPass)
	return d.DialAndSend(m)
}

func StartOutboxWorker(ctx context.Context, db *gorm.DB, cfg config.Config) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ProcessOutboxOnce(db, cfg)
		}
	}
}
