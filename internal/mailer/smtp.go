// Package mailer delivers account emails over SMTP.
package mailer

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/kabuto412rock/microblog/internal/config"
)

// SMTP 透過 SMTP 伺服器寄信
type SMTP struct {
	host       string
	port       int
	username   string
	password   string
	from       string
	requireTLS bool
}

func NewSMTP(settings *config.Config) (*SMTP, error) {
	port, err := strconv.Atoi(settings.Email.SMTPPort)
	if err != nil || port < 1 || port > 65535 || strings.TrimSpace(settings.Email.SMTPHost) == "" {
		return nil, fmt.Errorf("SMTP_HOST and SMTP_PORT must identify a valid server")
	}
	from, err := mail.ParseAddress(settings.Email.SMTPFrom)
	if err != nil || from.Address != settings.Email.SMTPFrom || strings.ContainsAny(settings.Email.SMTPFrom, "\r\n") {
		return nil, fmt.Errorf("SMTP_FROM must be a valid email address")
	}
	return &SMTP{
		host:       settings.Email.SMTPHost,
		port:       port,
		username:   settings.Email.SMTPUsername,
		password:   settings.Email.SMTPPassword,
		from:       settings.Email.SMTPFrom,
		requireTLS: settings.Email.SMTPTLS,
	}, nil
}

func (s *SMTP) SendVerificationEmail(ctx context.Context, recipient, verificationURL string) error {
	return s.sendEmail(ctx, recipient, "Verify your MicroBlog email",
		"Open this link to verify your email address. It expires in 24 hours.\r\n\r\n"+verificationURL)
}

func (s *SMTP) SendPasswordResetEmail(ctx context.Context, recipient, resetURL string) error {
	return s.sendEmail(ctx, recipient, "Reset your MicroBlog password",
		"Open this link to reset your password. It expires in 30 minutes and can only be used once.\r\n"+
			"If you did not request this change, you can ignore this email.\r\n\r\n"+resetURL)
}

func (s *SMTP) sendEmail(ctx context.Context, recipient, subject, text string) error {
	address, err := mail.ParseAddress(recipient)
	if err != nil || address.Address != recipient {
		return fmt.Errorf("invalid recipient email address")
	}
	to := net.JoinHostPort(s.host, strconv.Itoa(s.port))
	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", to)
	if err != nil {
		return fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	}
	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return fmt.Errorf("start SMTP session: %w", err)
	}
	defer client.Close()
	if s.requireTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("SMTP server does not offer required STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{MinVersion: tls.VersionTLS12, ServerName: s.host}); err != nil {
			return fmt.Errorf("enable SMTP TLS: %w", err)
		}
	}
	if s.username != "" {
		state, ok := client.TLSConnectionState()
		if !ok || !state.HandshakeComplete {
			return fmt.Errorf("SMTP authentication requires TLS")
		}
		if err := client.Auth(smtp.PlainAuth("", s.username, s.password, s.host)); err != nil {
			return fmt.Errorf("authenticate to SMTP server: %w", err)
		}
	}
	from, err := mail.ParseAddress(s.from)
	if err != nil {
		return fmt.Errorf("invalid sender address")
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}
	if err := client.Rcpt(address.Address); err != nil {
		return fmt.Errorf("set SMTP recipient: %w", err)
	}
	body, err := client.Data()
	if err != nil {
		return fmt.Errorf("start SMTP message: %w", err)
	}
	message := "From: " + (&mail.Address{Address: from.Address}).String() + "\r\n" +
		"To: " + (&mail.Address{Address: address.Address}).String() + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" +
		text + "\r\n"
	if _, err := io.WriteString(body, message); err != nil {
		_ = body.Close()
		return fmt.Errorf("write SMTP message: %w", err)
	}
	if err := body.Close(); err != nil {
		return fmt.Errorf("send SMTP message: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("finish SMTP session: %w", err)
	}
	return nil
}
