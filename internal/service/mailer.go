package service

import (
	"encoding/base64"
	"fmt"
	"net/smtp"
	"strings"

	"prayer-reminder/internal/model"
)

// Mailer mengirim email.
type Mailer interface {
	Send(to, subject, htmlBody string) error
}

// SMTPMailer mengirim via SMTP (default Gmail App Password, port 587 STARTTLS).
type SMTPMailer struct {
	Host string
	Port int
	User string
	Pass string
	From string
}

func (m *SMTPMailer) Send(to, subject, htmlBody string) error {
	if m.Host == "" || m.User == "" || m.Pass == "" {
		return fmt.Errorf("smtp belum dikonfigurasi")
	}
	addr := fmt.Sprintf("%s:%d", m.Host, m.Port)
	auth := smtp.PlainAuth("", m.User, m.Pass, m.Host)

	from := m.From
	if from == "" {
		from = m.User
	}
	msg := buildEmail(from, to, subject, htmlBody)
	return smtp.SendMail(addr, auth, m.User, []string{to}, []byte(msg))
}

// buildEmail membuat MIME email sederhana (text/html).
func buildEmail(from, to, subject, html string) string {
	var b strings.Builder
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("Subject: " + encodeHeader(subject) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")
	b.WriteString(html)
	return b.String()
}

// encodeHeader memakai RFC 2047 untuk subject non-ASCII.
func encodeHeader(s string) string {
	ascii := true
	for _, r := range s {
		if r > 127 {
			ascii = false
			break
		}
	}
	if ascii {
		return s
	}
	return "=?UTF-8?B?" + base64Encode(s) + "?="
}

// TemplateEmail membuat HTML statis dari jadwal (fallback tanpa AI).
func TemplateEmail(pt *model.PrayerTimes) string {
	orDash := func(v string) string {
		if strings.TrimSpace(v) == "" {
			return "-"
		}
		return v
	}
	return fmt.Sprintf(`<html><body style="font-family:system-ui,sans-serif">
<h2>Jadwal Sholat Hari Ini</h2>
<p><strong>%s</strong> — %s</p>
<table cellpadding="6">
<tr><td>Imsak</td><td><strong>%s</strong></td></tr>
<tr><td>Subuh</td><td><strong>%s</strong></td></tr>
<tr><td>Terbit</td><td>%s</td></tr>
<tr><td>Dhuha</td><td>%s</td></tr>
<tr><td>Dzuhur</td><td><strong>%s</strong></td></tr>
<tr><td>Ashar</td><td><strong>%s</strong></td></tr>
<tr><td>Maghrib</td><td><strong>%s</strong></td></tr>
<tr><td>Isya</td><td><strong>%s</strong></td></tr>
</table>
<p style="color:#666;font-size:12px">Sumber: %s. Dikirim otomatis oleh Prayer Reminder.</p>
</body></html>`, pt.CityName, pt.Date, orDash(pt.Imsak), orDash(pt.Subuh), orDash(pt.Terbit),
		orDash(pt.Dhuha), orDash(pt.Dzuhur), orDash(pt.Ashar), orDash(pt.Maghrib), orDash(pt.Isya), pt.Provider)
}

func base64Encode(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
