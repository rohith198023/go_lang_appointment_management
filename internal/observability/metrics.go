package observability

import (
	"fmt"
	"log/slog"
	"os"
	"sync/atomic"
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

var Logger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
	Level: slog.LevelInfo,
}))

type Metrics struct {
	RequestsTotal         atomic.Int64
	ErrorsTotal           atomic.Int64
	BookingSuccessTotal   atomic.Int64
	BookingConflictTotal  atomic.Int64
	OutboxDeliveredTotal  atomic.Int64
	OutboxDeadLetterTotal atomic.Int64
}

var GlobalMetrics = &Metrics{}

func RequestLogger() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		durMs := time.Since(start).Milliseconds()

		status := c.Response().StatusCode()
		GlobalMetrics.RequestsTotal.Add(1)
		if status >= 500 {
			GlobalMetrics.ErrorsTotal.Add(1)
		}

		reqID, _ := c.Locals("requestid").(string)
		orgID, _ := c.Locals("org_id").(uint)
		userID, _ := c.Locals("user_id").(uint)

		Logger.Info("http_request",
			slog.String("request_id", reqID),
			slog.Uint64("org_id", uint64(orgID)),
			slog.Uint64("user_id", uint64(userID)),
			slog.String("method", c.Method()),
			slog.String("path", c.Path()),
			slog.Int("status", status),
			slog.Int64("duration_ms", durMs),
		)
		return err
	}
}

func LivenessHandler(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "alive", "timestamp": time.Now().UTC()})
}

func ReadinessHandler(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		sqlDB, err := db.DB()
		if err != nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"status": "not_ready", "error": "db_handle_error"})
		}
		if err := sqlDB.Ping(); err != nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"status": "not_ready", "error": "db_ping_failed"})
		}
		stats := sqlDB.Stats()
		return c.JSON(fiber.Map{
			"status":              "ready",
			"db_open_connections": stats.OpenConnections,
			"db_in_use":           stats.InUse,
			"db_idle":             stats.Idle,
		})
	}
}

func MetricsHandler(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var openConns int
		if sqlDB, err := db.DB(); err == nil {
			openConns = sqlDB.Stats().OpenConnections
		}
		body := fmt.Sprintf(
			"# TYPE carequeue_http_requests_total counter\ncarequeue_http_requests_total %d\n"+
				"# TYPE carequeue_http_errors_total counter\ncarequeue_http_errors_total %d\n"+
				"# TYPE carequeue_booking_success_total counter\ncarequeue_booking_success_total %d\n"+
				"# TYPE carequeue_booking_conflict_total counter\ncarequeue_booking_conflict_total %d\n"+
				"# TYPE carequeue_outbox_delivered_total counter\ncarequeue_outbox_delivered_total %d\n"+
				"# TYPE carequeue_outbox_dead_letter_total counter\ncarequeue_outbox_dead_letter_total %d\n"+
				"# TYPE carequeue_db_open_connections gauge\ncarequeue_db_open_connections %d\n",
			GlobalMetrics.RequestsTotal.Load(),
			GlobalMetrics.ErrorsTotal.Load(),
			GlobalMetrics.BookingSuccessTotal.Load(),
			GlobalMetrics.BookingConflictTotal.Load(),
			GlobalMetrics.OutboxDeliveredTotal.Load(),
			GlobalMetrics.OutboxDeadLetterTotal.Load(),
			openConns,
		)
		c.Set("Content-Type", "text/plain; version=0.0.4")
		return c.SendString(body)
	}
}
