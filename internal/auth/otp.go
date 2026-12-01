package auth

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"html"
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

func buildOTPEmailHTML(otp string) string {
	safeOTP := html.EscapeString(otp)
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>CareQueue Verification Code</title>
</head>
<body style="margin:0;padding:0;background-color:#f1f5f9;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#0f172a;">
  <table role="presentation" width="100%%" cellspacing="0" cellpadding="0" style="padding:32px 16px;">
    <tr>
      <td align="center">
        <table role="presentation" width="100%%" cellspacing="0" cellpadding="0" style="max-width:520px;background-color:#ffffff;border-radius:14px;overflow:hidden;border:1px solid #e2e8f0;box-shadow:0 4px 16px rgba(15,23,42,0.06);">
          <tr>
            <td style="background:linear-gradient(135deg,#1d4ed8 0%%,#2563eb 100%%);padding:24px 28px;text-align:left;">
              <div style="font-size:20px;font-weight:700;color:#ffffff;letter-spacing:-0.3px;">CareQueue</div>
              <div style="font-size:12px;color:#dbeafe;margin-top:4px;">Multi-Tenant Healthcare Appointment &amp; Queue Platform</div>
            </td>
          </tr>
          <tr>
            <td style="padding:28px;">
              <h1 style="margin:0 0 10px 0;font-size:18px;font-weight:600;color:#0f172a;">Your Verification Code</h1>
              <p style="margin:0 0 22px 0;font-size:14px;line-height:1.6;color:#475569;">
                Use the 5-digit security code below to verify your CareQueue sign-in. This code expires in <strong>5 minutes</strong>.
              </p>
              <div style="background-color:#f8fafc;border:1px solid #cbd5e1;border-radius:10px;padding:18px 16px;text-align:center;margin-bottom:22px;">
                <span style="font-family:'SFMono-Regular',Consolas,'Liberation Mono',Menlo,monospace;font-size:32px;font-weight:700;letter-spacing:8px;color:#1d4ed8;">%s</span>
              </div>
              <p style="margin:0;font-size:12px;line-height:1.5;color:#64748b;">
                If you did not request this code, you can safely ignore this email. Never share your verification code with anyone.
              </p>
            </td>
          </tr>
          <tr>
            <td style="background-color:#f8fafc;padding:14px 28px;border-top:1px solid #e2e8f0;font-size:11px;color:#94a3b8;text-align:center;">
              Automated security notification from CareQueue
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`, safeOTP)
}

// SendOTPEmail sends an OTP email via Resend HTTPS API (if RESEND_API_KEY is set) or SMTP.
func SendOTPEmail(cfg config.Config, toEmail, otp string) error {
	subject := "Your CareQueue Verification Code"
	textBody := fmt.Sprintf("Your CareQueue verification code is %s. It is valid for 5 minutes. Do not share it with anyone.", otp)
	htmlBody := buildOTPEmailHTML(otp)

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
			"html":    htmlBody,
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
	m.AddAlternative("text/html", htmlBody)

	d := gomail.NewDialer(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, pass)
	if err := d.DialAndSend(m); err != nil {
		log.Printf("SendOTPEmail (SMTP %s:%d) failed for %s: %v", cfg.SMTPHost, cfg.SMTPPort, toEmail, err)
		return err
	}
	return nil
}
