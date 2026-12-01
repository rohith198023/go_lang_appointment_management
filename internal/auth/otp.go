package auth

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"strings"
	"time"

	"project/internal/config"

	"gopkg.in/gomail.v2"
)

// GenerateNumericOTP generates a cryptographically random 5-digit OTP string.
func GenerateNumericOTP() (string, error) {
	max := big.NewInt(90000)
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%05d", n.Int64()+10000), nil
}

// SendOTPEmail sends an OTP email via Resend HTTPS API (if RESEND_API_KEY is set) or SMTP.
func SendOTPEmail(cfg config.Config, toEmail, otp string) error {
	subject := "Your CareQueue Verification Code"
	textBody := fmt.Sprintf("Your verification code is %s. It is valid for 5 minutes.", otp)

	if strings.TrimSpace(cfg.ResendAPIKey) != "" {
		from := strings.TrimSpace(cfg.SMTPFrom)
		if from == "" {
			from = "CareQueue <onboarding@resend.dev>"
		}
		payload, _ := json.Marshal(map[string]any{
			"from":    from,
			"to":      []string{toEmail},
			"subject": subject,
			"text":    textBody,
		})
		req, err := http.NewRequest(http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.ResendAPIKey))
		req.Header.Set("Content-Type", "application/json")
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			log.Printf("SendOTPEmail (Resend) failed for %s: %v", toEmail, err)
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			raw, _ := io.ReadAll(resp.Body)
			err := fmt.Errorf("resend status %d: %s", resp.StatusCode, string(raw))
			log.Printf("SendOTPEmail (Resend) failed for %s: %v", toEmail, err)
			return err
		}
		return nil
	}

	if cfg.SMTPHost == "" || cfg.SMTPUser == "" || cfg.SMTPPass == "" {
		log.Printf("[DEV-OTP] SMTP not configured; OTP generated for %s (not logged for security)", toEmail)
		return nil
	}

	from := cfg.SMTPFrom
	if from == "" {
		from = cfg.SMTPUser
	}
	pass := cfg.SMTPPass
	if strings.Contains(strings.ToLower(cfg.SMTPHost), "gmail.com") {
		pass = strings.ReplaceAll(pass, " ", "")
	}

	m := gomail.NewMessage()
	m.SetHeader("From", from)
	m.SetHeader("To", toEmail)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", textBody)

	d := gomail.NewDialer(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, pass)
	if err := d.DialAndSend(m); err != nil {
		log.Printf("SendOTPEmail (SMTP %s:%d) failed for %s: %v", cfg.SMTPHost, cfg.SMTPPort, toEmail, err)
		return err
	}
	return nil
}
