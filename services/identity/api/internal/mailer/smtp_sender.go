package mailer

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"html/template"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

type SMTPConfig struct {
	Host        string
	Port        int
	Username    string
	Password    string
	From        string
	DisableTLS  bool
	SendTimeout time.Duration
}

type SMTPSender struct {
	cfg SMTPConfig
}

func NewSMTPSender(cfg SMTPConfig) *SMTPSender {
	if cfg.SendTimeout <= 0 {
		cfg.SendTimeout = 10 * time.Second
	}
	return &SMTPSender{cfg: cfg}
}

func (s *SMTPSender) SendVerificationEmail(ctx context.Context, msg VerificationEmail) error {
	if err := validateVerificationEmail(msg); err != nil {
		return err
	}

	fromAddr, err := mail.ParseAddress(s.cfg.From)
	if err != nil {
		return fmt.Errorf("invalid smtp from address: %w", err)
	}
	toAddr, err := mail.ParseAddress(msg.To)
	if err != nil {
		return fmt.Errorf("invalid recipient address: %w", err)
	}

	subject := "Verify your Campus+ email"
	textBody, htmlBody, err := renderVerificationBodies(msg)
	if err != nil {
		return err
	}
	raw := buildMIMEMessage(fromAddr.String(), toAddr.String(), subject, textBody, htmlBody)

	sendCtx, cancel := context.WithTimeout(ctx, s.cfg.SendTimeout)
	defer cancel()
	return s.send(sendCtx, fromAddr.Address, toAddr.Address, raw)
}

func validateVerificationEmail(msg VerificationEmail) error {
	if strings.TrimSpace(msg.To) == "" {
		return fmt.Errorf("recipient is required")
	}
	if strings.TrimSpace(msg.VerifyURL) == "" {
		return fmt.Errorf("verify URL is required")
	}
	u, err := url.Parse(msg.VerifyURL)
	if err != nil || !u.IsAbs() || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("verify URL must be an absolute http/https URL")
	}
	if u.Fragment == "" {
		return fmt.Errorf("verify URL must include token fragment")
	}
	return nil
}

func (s *SMTPSender) send(ctx context.Context, from, to string, msg []byte) error {
	addr := net.JoinHostPort(s.cfg.Host, fmt.Sprintf("%d", s.cfg.Port))
	dialer := &net.Dialer{}

	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(s.cfg.SendTimeout)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp set deadline: %w", err)
	}

	client, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp client: %w", err)
	}
	defer func() {
		_ = client.Quit()
		_ = client.Close()
	}()

	if !s.cfg.DisableTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("smtp server does not support STARTTLS")
		}
		tlsCfg := &tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}
		if err := client.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
		if err := conn.SetDeadline(deadline); err != nil {
			return fmt.Errorf("smtp set deadline after starttls: %w", err)
		}
	}

	if s.cfg.Username != "" {
		auth := smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(auth); err != nil {
				return fmt.Errorf("smtp auth: %w", err)
			}
		}
	}

	if err := client.Mail(from); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("smtp rcpt to: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		_ = w.Close()
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close data: %w", err)
	}
	return nil
}

var verificationHTMLTmpl = template.Must(template.New("verify_email_html").Parse(`<!doctype html>
<html>
  <body>
    <p>Hello {{.Name}},</p>
    <p>Verify your Campus+ email address by opening this link:</p>
    <p><a href="{{.VerifyURL}}">Verify email</a></p>
    <p>This link expires in {{.ExpiresIn}}.</p>
    <p>If you didn't create this account, ignore this email.</p>
  </body>
</html>`))

var verificationTextTmpl = template.Must(template.New("verify_email_text").Parse(`Hello {{.Name}},

Verify your Campus+ email address by opening this link:
{{.VerifyURL}}

This link expires in {{.ExpiresIn}}.
If you didn't create this account, ignore this email.
`))

func renderVerificationBodies(msg VerificationEmail) (string, string, error) {
	name := strings.TrimSpace(msg.Name)
	if name == "" {
		name = "there"
	}
	data := struct {
		Name      string
		VerifyURL string
		ExpiresIn string
	}{
		Name:      name,
		VerifyURL: msg.VerifyURL,
		ExpiresIn: msg.ExpiresIn.String(),
	}

	var textBuf, htmlBuf bytes.Buffer
	if err := verificationTextTmpl.Execute(&textBuf, data); err != nil {
		return "", "", fmt.Errorf("render text email: %w", err)
	}
	if err := verificationHTMLTmpl.Execute(&htmlBuf, data); err != nil {
		return "", "", fmt.Errorf("render html email: %w", err)
	}
	return textBuf.String(), htmlBuf.String(), nil
}

func buildMIMEMessage(from, to, subject, textBody, htmlBody string) []byte {
	boundary := "campuspp-verification-boundary"
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&b, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n", boundary)
	fmt.Fprintf(&b, "\r\n")
	fmt.Fprintf(&b, "--%s\r\n", boundary)
	fmt.Fprintf(&b, "Content-Type: text/plain; charset=\"utf-8\"\r\n\r\n")
	fmt.Fprintf(&b, "%s\r\n", textBody)
	fmt.Fprintf(&b, "--%s\r\n", boundary)
	fmt.Fprintf(&b, "Content-Type: text/html; charset=\"utf-8\"\r\n\r\n")
	fmt.Fprintf(&b, "%s\r\n", htmlBody)
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes()
}
