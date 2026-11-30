package auth

import (
	"crypto/rand"
	"fmt"
	"log"
	"math/big"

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

// SendOTPEmail sends an OTP email when SMTP is configured; in unconfigured local dev it logs a warning.
func SendOTPEmail(cfg config.Config, toEmail, otp string) error {
	if cfg.SMTPHost == "" || cfg.SMTPUser == "" || cfg.SMTPPass == "" {
		log.Printf("[DEV-OTP] SMTP not configured; OTP generated for %s (not logged for security)", toEmail)
		return nil
	}

	from := cfg.SMTPFrom
	if from == "" {
		from = cfg.SMTPUser
	}

	m := gomail.NewMessage()
	m.SetHeader("From", from)
	m.SetHeader("To", toEmail)
	m.SetHeader("Subject", "Your CareQueue Verification Code")
	m.SetBody("text/plain", fmt.Sprintf("Your verification code is %s. It is valid for 5 minutes.", otp))

	d := gomail.NewDialer(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPass)
	return d.DialAndSend(m)
}
