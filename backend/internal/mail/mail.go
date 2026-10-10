// Package mail delivers the few emails Slate sends: magic links, invitations
// and the daily digest.
package mail

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	"slate/internal/config"
)

// Message is one outgoing email. DevLink, when set, is echoed back by the log
// mailer so development flows can click through without a mail server.
type Message struct {
	To      string
	Subject string
	Body    string
	DevLink string
}

// Mailer delivers messages.
type Mailer interface {
	// Send delivers the message. It returns a non-empty devLink when the
	// provider is a development one.
	Send(m Message) (devLink string, err error)
}

// New picks a mailer from MAIL_PROVIDER (log | smtp).
func New(cfg *config.Config) Mailer {
	if cfg.MailProvider == "resend" {
		if cfg.ResendAPIKey == "" || cfg.MailFrom == "" {
			slog.Warn("MAIL_PROVIDER=resend needs RESEND_API_KEY and MAIL_FROM; falling back to log mailer")
			return &LogMailer{}
		}
		return &ResendMailer{key: cfg.ResendAPIKey, from: cfg.MailFrom, client: &http.Client{Timeout: 15 * time.Second}}
	}
	if cfg.MailProvider == "smtp" {
		if cfg.SMTPHost == "" {
			slog.Warn("MAIL_PROVIDER=smtp but SMTP_HOST is empty; falling back to log mailer")
			return &LogMailer{}
		}
		return &SMTPMailer{cfg: cfg}
	}
	return &LogMailer{}
}

// LogMailer prints the message to the server log.
type LogMailer struct{}

func (l *LogMailer) Send(m Message) (string, error) {
	slog.Info("email (MAIL_PROVIDER=log)", "to", m.To, "subject", m.Subject, "link", m.DevLink)
	if m.DevLink == "" {
		slog.Debug("email body", "body", m.Body)
	}
	return m.DevLink, nil
}

// SMTPMailer sends plain-text email over net/smtp.
type SMTPMailer struct{ cfg *config.Config }

func (s *SMTPMailer) Send(m Message) (string, error) {
	addr := fmt.Sprintf("%s:%s", s.cfg.SMTPHost, s.cfg.SMTPPort)
	body := strings.Join([]string{
		"From: " + s.cfg.SMTPFrom,
		"To: " + m.To,
		"Subject: " + m.Subject,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		m.Body,
	}, "\r\n")
	var auth smtp.Auth
	if s.cfg.SMTPUser != "" {
		auth = smtp.PlainAuth("", s.cfg.SMTPUser, s.cfg.SMTPPassword, s.cfg.SMTPHost)
	}
	if err := smtp.SendMail(addr, auth, senderAddress(s.cfg.SMTPFrom), []string{m.To}, []byte(body)); err != nil {
		return "", fmt.Errorf("smtp send failed: %w", err)
	}
	slog.Info("email sent", "to", m.To, "subject", m.Subject)
	return "", nil
}

func senderAddress(from string) string {
	if i := strings.LastIndex(from, "<"); i >= 0 {
		if j := strings.LastIndex(from, ">"); j > i {
			return from[i+1 : j]
		}
	}
	return strings.TrimSpace(from)
}

// ResendMailer sends plain-text email through the Resend HTTP API.
type ResendMailer struct {
	key, from string
	client    *http.Client
}

func (r *ResendMailer) Send(m Message) (string, error) {
	payload, _ := json.Marshal(map[string]any{"from": r.from, "to": []string{m.To}, "subject": m.Subject, "text": m.Body})
	req, err := http.NewRequest(http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+r.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("resend request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		slog.Error("resend rejected the email", "status", resp.StatusCode, "body", string(b), "to", m.To)
		return "", fmt.Errorf("resend returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	slog.Info("email sent via resend", "to", m.To, "subject", m.Subject)
	return "", nil
}
