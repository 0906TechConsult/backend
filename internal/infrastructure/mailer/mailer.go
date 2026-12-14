// Package mailer renders and delivers transactional and campaign HTML emails over SMTP.
package mailer

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"html/template"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/domain"
)

// Message represents a transactional email payload.
type Message struct {
	To      string
	Subject string
	HTML    string
}

// Mailer abstracts transactional email delivery.
type Mailer interface {
	Send(ctx context.Context, msg Message) error
}

// SMTPMailer sends emails via SMTP (Mailpit in dev, SES/Resend/Postmark SMTP in prod).
type SMTPMailer struct {
	cfg config.EmailConfig
}

// NewSMTPMailer constructs an SMTPMailer from email configuration.
func NewSMTPMailer(cfg config.EmailConfig) *SMTPMailer {
	return &SMTPMailer{cfg: cfg}
}

// Send delivers an HTML email message over SMTP with STARTTLS/TLS support.
func (m *SMTPMailer) Send(ctx context.Context, msg Message) error {
	addr := fmt.Sprintf("%s:%d", m.cfg.SMTPHost, m.cfg.SMTPPort)

	var body bytes.Buffer
	fmt.Fprintf(&body, "From: %s\r\n", m.cfg.From)
	fmt.Fprintf(&body, "To: %s\r\n", msg.To)
	fmt.Fprintf(&body, "Subject: %s\r\n", sanitizeHeader(msg.Subject))
	body.WriteString("MIME-Version: 1.0\r\n")
	body.WriteString("Content-Type: text/html; charset=\"UTF-8\"\r\n\r\n")
	body.WriteString(msg.HTML)

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("smtp dial %s: %w", addr, err)
	}

	client, err := smtp.NewClient(conn, m.cfg.SMTPHost)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp client: %w", err)
	}
	defer func() {
		_ = client.Close()
	}()

	if m.cfg.TLS {
		if err := client.StartTLS(&tls.Config{
			ServerName: m.cfg.SMTPHost,
			MinVersion: tls.VersionTLS12,
		}); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}

	if m.cfg.Username != "" && m.cfg.Password != "" {
		auth := smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.SMTPHost)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}

	if err := client.Mail(m.cfg.From); err != nil {
		return fmt.Errorf("smtp MAIL FROM: %w", err)
	}
	if err := client.Rcpt(msg.To); err != nil {
		return fmt.Errorf("smtp RCPT TO: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA: %w", err)
	}
	if _, err := w.Write(body.Bytes()); err != nil {
		return fmt.Errorf("smtp write body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close body: %w", err)
	}
	return client.Quit()
}

func sanitizeHeader(v string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(v)
}

var ackTmpl = template.Must(template.New("ack").Parse(`<!DOCTYPE html>
<html>
<body style="font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; color: #111827; line-height: 1.6; max-width: 640px; margin: 0 auto; padding: 24px;">
  <h2 style="margin-bottom: 16px;">Thank you for reaching out to {{.CompanyName}}</h2>
  <p>Hello {{.Inquiry.FullName}},</p>
  <p>We have received your <strong>{{.Inquiry.InquiryType}}</strong> inquiry (Reference ID: <code>{{.Inquiry.ID}}</code>).</p>
  <p>A senior partner from our team will review your message and respond within one business day.</p>
  <p style="margin-top: 24px;">Warm regards,</p>
  {{if .Branding.SignatureImageURL}}
  <div style="margin: 16px 0 24px 0;">
    <img src="{{.Branding.SignatureImageURL}}" alt="{{.Branding.SenderName}} Signature" style="max-width: 100%; height: auto; border-radius: 10px; display: block;" />
  </div>
  {{else if .Branding.SenderName}}
  <p style="margin: 12px 0 24px 0;"><strong>{{.Branding.SenderName}}</strong><br /><span style="color: #6b7280; font-size: 13px;">{{.Branding.SenderTitle}}</span></p>
  {{end}}
  <hr style="border: none; border-top: 1px solid #e5e7eb; margin: 24px 0;" />
  <table width="100%" cellpadding="0" cellspacing="0" style="margin-bottom: 16px;">
    <tr>
      <td style="font-weight: 600; font-size: 14px; color: #111827;">{{.CompanyName}}</td>
      <td align="right">
        {{if .Branding.LogoImageURL}}
        <img src="{{.Branding.LogoImageURL}}" alt="{{.CompanyName}}" style="height: 22px; width: auto; display: inline-block;" />
        {{end}}
      </td>
    </tr>
  </table>
  {{if .Branding.SocialLinks}}
  <p style="font-size: 12px; color: #6b7280; margin: 0 0 16px 0;">
    CONNECT:
    {{range $platform, $url := .Branding.SocialLinks}}
      <a href="{{$url}}" style="color: #111827; text-decoration: none; margin-left: 8px; text-transform: capitalize;">{{$platform}}</a>
    {{end}}
  </p>
  {{end}}
  <p style="font-size: 11px; color: #6b7280; line-height: 1.5; margin: 0;">
    <strong>{{.Branding.CompanyLegalName}}</strong><br />
    {{.Branding.ComplianceNote}}<br />
    {{if .Branding.UnsubscribeURL}}<a href="{{.Branding.UnsubscribeURL}}" style="color: #dc2626; text-decoration: none;">Unsubscribe</a>{{end}}
    {{if and .Branding.UnsubscribeURL .Branding.PrivacyPolicyURL}} &nbsp;|&nbsp; {{end}}
    {{if .Branding.PrivacyPolicyURL}}<a href="{{.Branding.PrivacyPolicyURL}}" style="color: #6b7280; text-decoration: none;">Privacy Policy</a>{{end}}
  </p>
</body>
</html>`))

var teamTmpl = template.Must(template.New("team").Parse(`<!DOCTYPE html>
<html>
<body style="font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; color: #111827; line-height: 1.6;">
  <h2>New {{.InquiryType}} Inquiry Received</h2>
  <ul>
    <li><strong>Reference:</strong> <code>{{.ID}}</code></li>
    <li><strong>Name:</strong> {{.FullName}}</li>
    <li><strong>Email:</strong> {{.Email}}</li>
    <li><strong>Company:</strong> {{.Company}}</li>
    <li><strong>Role:</strong> {{.RoleTitle}}</li>
    <li><strong>Budget Tier:</strong> {{.BudgetTier}}</li>
  </ul>
  <h3>Message</h3>
  <p>{{.Message}}</p>
</body>
</html>`))

type ackTemplateData struct {
	Inquiry     domain.Inquiry
	Branding    domain.EmailBranding
	CompanyName string
}

func defaultBranding(b *domain.EmailBranding) domain.EmailBranding {
	if b == nil {
		return domain.EmailBranding{
			CompanyName:      "0906 Technologies",
			CompanyLegalName: "0906 Technologies Limited",
			ComplianceNote:   "This official communication was transmitted via 0906 Technologies Enterprise Systems. NDPR & GDPR compliant data processing.",
		}
	}
	res := *b
	if res.CompanyName == "" {
		res.CompanyName = "0906 Technologies"
	}
	if res.CompanyLegalName == "" {
		res.CompanyLegalName = res.CompanyName + " Limited"
	}
	return res
}

// RenderInquiryAck renders the confirmation email with default branding.
func RenderInquiryAck(inq domain.Inquiry) (string, error) {
	return RenderInquiryAckWithBranding(inq, nil)
}

// RenderInquiryAckWithBranding renders the confirmation email with uploaded signature banner & footer.
func RenderInquiryAckWithBranding(inq domain.Inquiry, branding *domain.EmailBranding) (string, error) {
	b := defaultBranding(branding)
	var buf bytes.Buffer
	if err := ackTmpl.Execute(&buf, ackTemplateData{
		Inquiry:     inq,
		Branding:    b,
		CompanyName: b.CompanyName,
	}); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// RenderTeamAlert renders the internal notification email sent to the company inbox.
func RenderTeamAlert(inq domain.Inquiry) (string, error) {
	var buf bytes.Buffer
	if err := teamTmpl.Execute(&buf, inq); err != nil {
		return "", err
	}
	return buf.String(), nil
}
