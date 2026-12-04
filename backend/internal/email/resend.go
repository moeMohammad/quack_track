package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultResendBaseURL = "https://api.resend.com"

type Config struct {
	APIKey     string
	FromEmail  string
	BaseURL    string
	UserAgent  string
	HTTPClient *http.Client
}

type ResendSender struct {
	config Config
	client *http.Client
}

func NewResendSender(config Config) *ResendSender {
	if config.BaseURL == "" {
		config.BaseURL = defaultResendBaseURL
	}
	if config.UserAgent == "" {
		config.UserAgent = "quacktrack-go"
	}
	client := config.HTTPClient
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.MaxIdleConnsPerHost = 16
		client = &http.Client{
			Timeout:   10 * time.Second,
			Transport: transport,
		}
	}
	return &ResendSender{config: config, client: client}
}

func (s *ResendSender) Enabled() bool {
	return strings.TrimSpace(s.config.APIKey) != "" && strings.TrimSpace(s.config.FromEmail) != ""
}

func (s *ResendSender) SendPasswordResetEmail(ctx context.Context, to string, resetURL string) error {
	if !s.Enabled() {
		return fmt.Errorf("Resend password reset email is not configured")
	}
	return s.send(ctx, "password reset", resendPayload{
		From:    s.config.FromEmail,
		To:      to,
		Subject: "Reset your QuackTrack password",
		HTML:    passwordResetHTML(resetURL),
		Text:    passwordResetText(resetURL),
	})
}

func (s *ResendSender) SendVerificationEmail(ctx context.Context, to string, verificationURL string) error {
	if !s.Enabled() {
		return fmt.Errorf("Resend email verification is not configured")
	}
	return s.send(ctx, "verification", resendPayload{
		From:    s.config.FromEmail,
		To:      to,
		Subject: "Verify your QuackTrack email",
		HTML:    verificationHTML(verificationURL),
		Text:    verificationText(verificationURL),
	})
}

func (s *ResendSender) SendWarningEmail(ctx context.Context, to string, username string, reason string, warningCount int) error {
	if !s.Enabled() {
		return fmt.Errorf("Resend moderation email is not configured")
	}
	return s.send(ctx, "moderation warning", resendPayload{
		From:    s.config.FromEmail,
		To:      to,
		Subject: "QuackTrack warning notice",
		HTML:    moderationWarningHTML(username, reason, warningCount),
		Text:    moderationWarningText(username, reason, warningCount),
	})
}

func (s *ResendSender) SendSuspensionEmail(ctx context.Context, to string, username string, reason string, suspendedUntil time.Time, supportEmail string) error {
	if !s.Enabled() {
		return fmt.Errorf("Resend moderation email is not configured")
	}
	until := suspendedUntil.Format(time.RFC1123)
	return s.send(ctx, "moderation suspension", resendPayload{
		From:    s.config.FromEmail,
		To:      to,
		Subject: "Your QuackTrack account has been suspended",
		HTML:    moderationSuspensionHTML(username, reason, until, supportEmail),
		Text:    moderationSuspensionText(username, reason, until, supportEmail),
	})
}

func (s *ResendSender) SendBanEmail(ctx context.Context, to string, username string, reason string, deleteAfter time.Time, supportEmail string) error {
	if !s.Enabled() {
		return fmt.Errorf("Resend moderation email is not configured")
	}
	deadline := deleteAfter.Format(time.RFC1123)
	return s.send(ctx, "moderation ban", resendPayload{
		From:    s.config.FromEmail,
		To:      to,
		Subject: "Your QuackTrack account has been banned",
		HTML:    moderationBanHTML(username, reason, deadline, supportEmail),
		Text:    moderationBanText(username, reason, deadline, supportEmail),
	})
}

func (s *ResendSender) send(ctx context.Context, kind string, payload resendPayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint := strings.TrimRight(s.config.BaseURL, "/") + "/emails"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+s.config.APIKey)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", s.config.UserAgent)

	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("could not send %s email: %w", kind, err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("could not send %s email: resend returned %d", kind, response.StatusCode)
	}
	return nil
}

type resendPayload struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Subject string `json:"subject"`
	HTML    string `json:"html"`
	Text    string `json:"text"`
}

func passwordResetHTML(resetURL string) string {
	body := paragraph("We received a request to reset the password for your QuackTrack account.") +
		paragraph("Click the button below to choose a new password.") +
		button(resetURL, "Reset Password") +
		mutedParagraph("This link expires soon. If you didn't request a password reset, your account is safe &mdash; you can ignore this email.")
	return wrap(iconReset, "Reset Your Password", body)
}

func passwordResetText(resetURL string) string {
	return fmt.Sprintf(`We received a request to reset your QuackTrack password.

Reset your password:
%s

This link expires soon. If you did not request it, you can ignore this email.
`, resetURL)
}

func verificationHTML(verificationURL string) string {
	body := paragraph("Welcome to QuackTrack. We're excited to have you join.") +
		paragraph("Click the button below to verify your email address and activate your account.") +
		button(verificationURL, "Verify Email Address") +
		mutedParagraph("This link expires in 60&nbsp;minutes. If you didn't create a QuackTrack account, you can safely ignore this email.")
	return wrap(iconVerify, "Verify Your Email Address", body)
}

func verificationText(verificationURL string) string {
	return fmt.Sprintf(`Welcome to QuackTrack.

Verify your email address:
%s

If you did not create this account, you can ignore this email.
`, verificationURL)
}

func moderationWarningHTML(username string, reason string, warningCount int) string {
	body := paragraph(`Hi <strong style="color:#f5b342;">`+html.EscapeString(username)+`</strong>,`) +
		paragraph("Your account has received an official warning from our moderation team.") +
		infoBox("Reason", html.EscapeString(reason)) +
		mutedParagraph(fmt.Sprintf("You currently have %d warning%s. Three warnings lead to a one-week suspension. Five warnings lead to a ban.", warningCount, pluralS(warningCount)))
	return wrap(iconWarning, "Account Warning", body)
}

func moderationWarningText(username string, reason string, warningCount int) string {
	return fmt.Sprintf(`Hi %s,

Your account has received a warning.

Reason: %s

You currently have %d warning%s. Three warnings lead to a one-week suspension. Five warnings lead to a ban.
`, username, reason, warningCount, pluralS(warningCount))
}

func moderationSuspensionHTML(username string, reason string, until string, supportEmail string) string {
	body := paragraph(`Hi <strong style="color:#f5b342;">`+html.EscapeString(username)+`</strong>,`) +
		paragraph("Your QuackTrack account has been temporarily suspended.") +
		infoBox("Reason", html.EscapeString(reason)) +
		infoBox("Suspended Until", html.EscapeString(until)) +
		mutedParagraph(`If you believe this action was taken in error, contact <a href="mailto:`+html.EscapeString(supportEmail)+`" style="color:#f5b342;">`+html.EscapeString(supportEmail)+`</a> to appeal.`)
	return wrap(iconSuspension, "Account Suspended", body)
}

func moderationSuspensionText(username string, reason string, until string, supportEmail string) string {
	return fmt.Sprintf(`Hi %s,

Your account has been suspended until %s.

Reason: %s

If you think this is a mistake, email %s.
`, username, until, reason, supportEmail)
}

func moderationBanHTML(username string, reason string, deadline string, supportEmail string) string {
	body := paragraph(`Hi <strong style="color:#f5b342;">`+html.EscapeString(username)+`</strong>,`) +
		paragraph("Your QuackTrack account has been permanently banned.") +
		infoBox("Reason", html.EscapeString(reason)) +
		infoBox("Data Deletion Deadline", html.EscapeString(deadline)) +
		paragraph("You have until the deadline above to appeal before your account and all associated data are permanently deleted.") +
		mutedParagraph(`To submit an appeal, contact <a href="mailto:`+html.EscapeString(supportEmail)+`" style="color:#f5b342;">`+html.EscapeString(supportEmail)+`</a>.`)
	return wrap(iconBan, "Account Banned", body)
}

func moderationBanText(username string, reason string, deadline string, supportEmail string) string {
	return fmt.Sprintf(`Hi %s,

Your account has been banned.

Reason: %s

You have until %s to appeal before your account and data are fully deleted.

To appeal, email %s.
`, username, reason, deadline, supportEmail)
}

func infoBox(label string, value string) string {
	return `<table cellpadding="0" cellspacing="0" border="0" width="100%" style="margin:12px 0;">` +
		`<tr><td style="background-color:#202833;border-radius:8px;border-left:3px solid #f5b342;padding:14px 18px;">` +
		`<p style="margin:0 0 4px;font-family:Arial,Helvetica,sans-serif;font-size:11px;color:#8a96a8;text-transform:uppercase;">` + html.EscapeString(label) + `</p>` +
		`<p style="margin:0;font-family:Arial,Helvetica,sans-serif;font-size:15px;color:#e8edf3;">` + value + `</p>` +
		`</td></tr></table>`
}

func pluralS(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

func button(rawURL string, label string) string {
	escapedURL := html.EscapeString(rawURL)
	escapedLabel := html.EscapeString(label)
	return `<table cellpadding="0" cellspacing="0" border="0" style="margin:24px 0 8px;">` +
		`<tr><td align="center" style="border-radius:8px;background-color:#f5b342;">` +
		`<a href="` + escapedURL + `" style="display:inline-block;padding:14px 32px;` +
		`font-family:Arial,Helvetica,sans-serif;font-size:15px;font-weight:700;` +
		`color:#0f1419;text-decoration:none;border-radius:8px;">` + escapedLabel + `</a>` +
		`</td></tr></table>`
}

func paragraph(text string) string {
	return `<p style="margin:0 0 16px;font-family:Arial,Helvetica,sans-serif;font-size:15px;` +
		`line-height:1.7;color:#e8edf3;">` + text + `</p>`
}

func mutedParagraph(text string) string {
	return `<p style="margin:24px 0 0;font-family:Arial,Helvetica,sans-serif;font-size:13px;` +
		`line-height:1.6;color:#8a96a8;">` + text + `</p>`
}

func wrap(iconSVG string, heading string, bodyHTML string) string {
	return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <meta name="color-scheme" content="dark">
  <meta name="supported-color-schemes" content="dark">
  <title>QuackTrack</title>
</head>
<body style="margin:0;padding:0;background-color:#0a0e14;">
<table width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#0a0e14;">
  <tr><td align="center" style="padding:40px 20px;">
    <table cellpadding="0" cellspacing="0" border="0" style="max-width:600px;width:100%;">
      <tr><td align="center" style="background-color:#0f1419;padding:28px 36px 24px;border-radius:14px 14px 0 0;border-bottom:2px solid #f5b342;">
        <table cellpadding="0" cellspacing="0" border="0" align="center"><tr>
          <td style="vertical-align:middle;padding-right:12px;line-height:0;">` + duckLogo + `</td>
          <td style="vertical-align:middle;"><span style="font-family:Arial,Helvetica,sans-serif;font-size:26px;font-weight:700;color:#f5b342;">QuackTrack</span></td>
        </tr></table>
      </td></tr>
      <tr><td style="background-color:#151b23;padding:36px 36px 28px;text-align:center;border-bottom:1px solid #242c38;">
        ` + iconSVG + `
        <h1 style="margin:20px 0 0;font-family:Arial,Helvetica,sans-serif;font-size:22px;font-weight:700;color:#e8edf3;">` + html.EscapeString(heading) + `</h1>
      </td></tr>
      <tr><td style="background-color:#1a2029;padding:32px 36px;">
        ` + bodyHTML + `
      </td></tr>
      <tr><td style="background-color:#0f1419;padding:20px 36px;text-align:center;border-top:1px solid #242c38;border-radius:0 0 14px 14px;">
        <p style="margin:0;font-family:Arial,Helvetica,sans-serif;font-size:12px;color:#5a6578;line-height:1.6;">This email was sent by QuackTrack &bull; Do not reply to this email</p>
      </td></tr>
    </table>
  </td></tr>
</table>
</body>
</html>`
}

const duckLogo = `<svg xmlns="http://www.w3.org/2000/svg" width="52" height="52" viewBox="0 0 32 32" fill="none"><ellipse cx="17" cy="22" rx="11" ry="6" fill="#f5b342"/><circle cx="11" cy="11" r="6.5" fill="#f5b342"/><path d="M16 10.5h6.5c0.9 0 1.3 1 0.7 1.7l-1.3 1.5c-0.5 0.6-1.2 0.9-1.9 0.9H16V10.5z" fill="#f5a623"/><circle cx="12" cy="9.5" r="1.3" fill="#ffffff"/><circle cx="12.2" cy="9.6" r="0.7" fill="#0f1419"/></svg>`

const iconVerify = `<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64" fill="none"><circle cx="32" cy="32" r="32" fill="#14291a"/><path d="M20 32l10 10 16-18" stroke="#4ade80" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round" fill="none"/></svg>`

const iconReset = `<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64" fill="none"><circle cx="32" cy="32" r="32" fill="#11243a"/><rect x="22" y="30" width="20" height="16" rx="3" fill="#60a5fa"/><path d="M26 30v-6a6 6 0 0 1 12 0v6" stroke="#60a5fa" stroke-width="2.5" stroke-linecap="round" fill="none"/><circle cx="32" cy="38" r="2.5" fill="#11243a"/></svg>`

const iconWarning = `<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64" fill="none"><circle cx="32" cy="32" r="32" fill="#2e2008"/><path d="M32 20v16" stroke="#f5b342" stroke-width="3.5" stroke-linecap="round"/><circle cx="32" cy="44" r="2.5" fill="#f5b342"/></svg>`

const iconSuspension = `<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64" fill="none"><circle cx="32" cy="32" r="32" fill="#2e1408"/><rect x="22" y="20" width="7" height="24" rx="3" fill="#f97316"/><rect x="35" y="20" width="7" height="24" rx="3" fill="#f97316"/></svg>`

const iconBan = `<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64" fill="none"><circle cx="32" cy="32" r="32" fill="#2e0808"/><path d="M20 20l24 24M44 20L20 44" stroke="#ef4444" stroke-width="3.5" stroke-linecap="round"/></svg>`
