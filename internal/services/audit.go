package services

import (
	"encoding/json"
	"time"

	"project/internal/models"

	"gorm.io/gorm"
)

func RecordAudit(tx *gorm.DB, orgID *uint, actorUserID uint, action, entityType string, entityID uint, meta map[string]any) {
	encoded := "{}"
	if meta != nil {
		if b, err := json.Marshal(meta); err == nil {
			encoded = string(b)
		}
	}
	_ = tx.Create(&models.AuditLog{
		OrganizationID: orgID,
		ActorUserID:    actorUserID,
		Action:         action,
		EntityType:     entityType,
		EntityID:       entityID,
		Metadata:       encoded,
	}).Error
}

func CreateNotification(tx *gorm.DB, orgID, userID uint, eventType, title, message string) {
	if userID == 0 || orgID == 0 {
		return
	}
	_ = tx.Create(&models.Notification{
		OrganizationID: orgID,
		UserID:         userID,
		EventType:      eventType,
		Title:          title,
		Message:        message,
	}).Error

	var email string
	_ = tx.Model(&models.User{}).Where("id = ?", userID).Pluck("email", &email).Error
	_ = tx.Create(&models.OutboxEvent{
		OrganizationID: orgID,
		UserID:         userID,
		EventType:      eventType,
		RecipientEmail: email,
		Title:          title,
		Message:        message,
		Status:         "pending",
		MaxAttempts:    5,
		NextRetryAt:    time.Now(),
	}).Error
}
