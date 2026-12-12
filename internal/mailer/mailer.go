// Package mailer sends the app's two emails (new-post alerts and connection tests) through
// Resend's SMTP endpoint, using the configuration stored in mail_settings, and runs the jobs
// that deliver them.
package mailer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"time"

	gomail "github.com/wneessen/go-mail"

	"github.com/bcosta19/gblog/internal/db"
	"github.com/bcosta19/gblog/internal/i18n"
	"github.com/bcosta19/gblog/internal/laravelcompat"
	"github.com/bcosta19/gblog/internal/store"
)

const fromName = "gblog"

// Message is a rendered email.
type Message struct {
	From    string
	To      string
	Subject string
	Text    string
	HTML    string // optional
}

// Sender delivers one message.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// SMTPSender sends through Resend's SMTPS endpoint with the stored API key.
type SMTPSender struct {
	APIKey string
	Host   string
	Port   int
}

func (s SMTPSender) Send(ctx context.Context, m Message) error {
	msg := gomail.NewMsg()
	if err := msg.FromFormat(fromName, m.From); err != nil {
		return err
	}
	if err := msg.To(m.To); err != nil {
		return err
	}
	msg.Subject(m.Subject)
	msg.SetDate()
	msg.SetMessageID()
	msg.SetBodyString(gomail.TypeTextPlain, m.Text)
	if m.HTML != "" {
		msg.AddAlternativeString(gomail.TypeTextHTML, m.HTML)
	}
	host, port := s.Host, s.Port
	if host == "" {
		host, port = "smtp.resend.com", 465
	}
	client, err := gomail.NewClient(host, gomail.WithPort(port), gomail.WithSSL(),
		gomail.WithSMTPAuth(gomail.SMTPAuthPlain), gomail.WithUsername("resend"), gomail.WithPassword(s.APIKey),
		gomail.WithTimeout(15*time.Second))
	if err != nil {
		return err
	}
	return client.DialAndSendWithContext(ctx, msg)
}

// LogSender writes messages to the log instead of sending them (local development).
type LogSender struct{}

func (LogSender) Send(_ context.Context, m Message) error {
	slog.Info("mail (log mailer)", "to", m.To, "subject", m.Subject, "body", m.Text)
	return nil
}

// ErrNotConfigured means there is no mail_settings row.
var ErrNotConfigured = errors.New("mail settings are missing")

// Mailer resolves the sender from the stored settings.
type Mailer struct {
	DB         *db.DB
	Encrypter  *laravelcompat.Encrypter
	Production bool
	// NewSender builds the sender for stored settings; tests replace it.
	NewSender func(apiKey string) Sender
}

// sender returns the configured sender and from address. Without settings it falls back to
// the log mailer outside production, like the Laravel app's default MAIL_MAILER=log.
func (m *Mailer) sender(ctx context.Context) (Sender, string, error) {
	settings, err := store.GetMailSetting(ctx, m.DB.R)
	if errors.Is(err, store.ErrNotFound) {
		if m.Production {
			return nil, "", ErrNotConfigured
		}
		return LogSender{}, "hello@example.com", nil
	}
	if err != nil {
		return nil, "", err
	}
	key, err := m.Encrypter.DecryptString(settings.APIKey)
	if err != nil {
		return nil, "", fmt.Errorf("decrypt mail api key: %w", err)
	}
	newSender := m.NewSender
	if newSender == nil {
		newSender = func(k string) Sender { return SMTPSender{APIKey: k} }
	}
	return newSender(key), settings.FromAddress, nil
}

var testMessages = map[i18n.Locale][2]string{
	"pt-BR": {"gblog: teste de conexão de e-mail", "A configuração de e-mail do gblog foi aceita pelo serviço. Novas publicações serão verificadas pelo agendador."},
	"en":    {"gblog: email connection test", "Your gblog email settings were accepted by the service. The scheduler will check for new posts."},
	"es":    {"gblog: prueba de conexión de correo", "El servicio aceptó la configuración de correo de gblog. El programador comprobará las nuevas publicaciones."},
	"fr":    {"gblog : test de connexion e-mail", "Le service a accepté la configuration e-mail de gblog. Le planificateur recherchera les nouvelles publications."},
	"de":    {"gblog: E-Mail-Verbindungstest", "Der Dienst hat die E-Mail-Einstellungen von gblog akzeptiert. Der Zeitplaner prüft auf neue Beiträge."},
}

// SendTest sends the connection test email.
func (m *Mailer) SendTest(ctx context.Context, recipient string, l i18n.Locale) error {
	s, from, err := m.sender(ctx)
	if err != nil {
		return err
	}
	text, ok := testMessages[l]
	if !ok {
		text = testMessages["en"]
	}
	return s.Send(ctx, Message{From: from, To: recipient, Subject: text[0], Text: text[1]})
}

// SendNewPost sends the alert for a new post, in the blog's language.
func (m *Mailer) SendNewPost(ctx context.Context, blog store.Blog, post store.Post) error {
	s, from, err := m.sender(ctx)
	if err != nil {
		return err
	}
	msg, err := NewPostMessage(blog, post)
	if err != nil {
		return err
	}
	msg.From = from
	return s.Send(ctx, msg)
}

var newPostHTML = template.Must(template.New("post").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Subject}}</title></head>
<body style="margin:0;padding:24px;background:#fbf9f5;color:#2c2825;font-family:Georgia,serif">
<div style="max-width:560px;margin:auto;background:#ffffff;border:1px solid #e7e1d8;border-radius:6px;padding:32px">
<p style="font-size:15px;line-height:1.6;margin:0 0 16px">{{.Intro}}</p>
<p style="font-size:20px;line-height:1.4;margin:0 0 16px"><strong>{{.Title}}</strong></p>
{{if .Published}}<p style="font-size:14px;color:#756d63;margin:0 0 24px">{{.Published}}</p>{{end}}
<p style="margin:0"><a href="{{.URL}}" style="display:inline-block;padding:12px 20px;background:#2c2825;color:#fbf9f5;text-decoration:none;border-radius:4px">{{.Action}}</a></p>
<p style="font-size:12px;color:#948b80;margin:24px 0 0;word-break:break-all">{{.URL}}</p>
</div></body></html>`))

// NewPostMessage renders the alert (subject, text and HTML).
func NewPostMessage(blog store.Blog, post store.Post) (Message, error) {
	l := i18n.Locale(blog.Locale)
	if !i18n.Valid(blog.Locale) {
		l = "en"
	}
	subject := "[gblog] " + i18n.B(l, "New post in :blog: :title", "blog", blog.Title, "title", post.Title)
	intro := i18n.B(l, "A new article was published in :blog.", "blog", blog.Title)
	published := ""
	if post.PublishedAt.Valid() {
		published = i18n.B(l, "Published: :date UTC", "date", FormatLLL(post.PublishedAt.UTC(), l))
	}
	action := i18n.B(l, "Read the article")

	text := intro + "\n\n" + post.Title + "\n\n"
	if published != "" {
		text += published + "\n\n"
	}
	text += action + ": " + post.URL + "\n"

	var buf bytes.Buffer
	err := newPostHTML.Execute(&buf, map[string]any{
		"Lang": string(l), "Subject": subject, "Intro": intro, "Title": post.Title,
		"Published": published, "Action": action, "URL": template.URL(safeHref(post.URL)),
	})
	return Message{To: blog.NotifyEmail, Subject: subject, Text: text, HTML: buf.String()}, err
}

// safeHref keeps only http(s) links; anything else becomes "#".
func safeHref(u string) string {
	if len(u) > 7 && (u[:7] == "http://" || (len(u) > 8 && u[:8] == "https://")) {
		return u
	}
	return "#"
}

var months = map[i18n.Locale][12]string{
	"pt-BR": {"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"},
	"en":    {"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	"es":    {"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"},
	"fr":    {"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"},
	"de":    {"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"},
}

// FormatLLL renders Carbon's isoFormat('LLL') for the supported locales.
func FormatLLL(t time.Time, l i18n.Locale) string {
	m, ok := months[l]
	if !ok {
		m, l = months["en"], "en"
	}
	month := m[t.Month()-1]
	switch l {
	case "en":
		return fmt.Sprintf("%s %d, %d %s", month, t.Day(), t.Year(), t.Format("3:04 PM"))
	case "pt-BR":
		return fmt.Sprintf("%d de %s de %d às %s", t.Day(), month, t.Year(), t.Format("15:04"))
	case "es":
		return fmt.Sprintf("%d de %s de %d %d:%s", t.Day(), month, t.Year(), t.Hour(), t.Format("04"))
	case "fr":
		return fmt.Sprintf("%d %s %d %s", t.Day(), month, t.Year(), t.Format("15:04"))
	default: // de
		return fmt.Sprintf("%d. %s %d %s", t.Day(), month, t.Year(), t.Format("15:04"))
	}
}
