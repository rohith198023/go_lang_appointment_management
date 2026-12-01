package config

import (
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DSN          string
	MigrateDSN   string
	Port         string
	JWTSecret    string
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPass     string
	SMTPFrom     string
	ResendAPIKey string
}

func Load() Config {
	_ = godotenv.Load()

	dsn := os.Getenv("DSN")
	if dsn == "" {
		dsn = os.Getenv("dns")
	}
	migrateDSN := os.Getenv("MIGRATE_DSN")
	if migrateDSN == "" {
		migrateDSN = dsn
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = os.Getenv("port")
	}
	if port == "" {
		port = ":5678"
	} else if !strings.Contains(port, ":") {
		port = ":" + port
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = os.Getenv("ScurityKey")
	}
	if jwtSecret == "" {
		jwtSecret = "dev-only-change-me-in-production"
	}

	smtpPort := 587
	if raw := os.Getenv("SMTP_PORT"); raw != "" {
		if p, err := strconv.Atoi(raw); err == nil {
			smtpPort = p
		}
	}

	return Config{
		DSN:          dsn,
		MigrateDSN:   migrateDSN,
		Port:         port,
		JWTSecret:    jwtSecret,
		SMTPHost:     os.Getenv("SMTP_HOST"),
		SMTPPort:     smtpPort,
		SMTPUser:     os.Getenv("SMTP_USER"),
		SMTPPass:     os.Getenv("SMTP_PASS"),
		SMTPFrom:     os.Getenv("SMTP_FROM"),
		ResendAPIKey: os.Getenv("RESEND_API_KEY"),
	}
}
