package mailer

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"

	"foodshop/api/internal/config"
	mail "github.com/wneessen/go-mail"
)

type PasswordLinkMail struct {
	RecipientEmail, RecipientName, Link string
	ExpiresAt                           time.Time
}
type PasswordMailer interface {
	SendPasswordInvitation(context.Context, PasswordLinkMail) error
	SendPasswordReset(context.Context, PasswordLinkMail) error
}

const ContactSubject = "FoodShop — Nouveau message de contact"

type ContactMail struct {
	Company, LastName, FirstName, Address, PostalLocality, Phone, Email, Message string
}

type ContactMailer interface {
	SendContactMessage(context.Context, ContactMail) error
}

// SMTPMailer is the transport boundary shared by the FoodShop workflows that
// send email. Callers decide who may receive which message and what a delivery
// failure means; this adapter only builds the corresponding MIME message and
// submits it to SMTP.
type SMTPMailer struct {
	client                                       *mail.Client
	fromAddress, fromName, contactRecipientEmail string
}

func NewSMTP(cfg config.MailerConfig) (*SMTPMailer, error) {
	// The client-level timeout bounds the complete SMTP exchange independently
	// of the request context supplied by each workflow.
	opts := []mail.Option{mail.WithPort(cfg.Port), mail.WithTimeout(10 * time.Second)}
	if cfg.StartTLS {
		opts = append(opts, mail.WithTLSPolicy(mail.TLSMandatory))
	} else {
		opts = append(opts, mail.WithTLSPolicy(mail.NoTLS))
	}
	if cfg.Auth {
		opts = append(opts, mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover), mail.WithUsername(cfg.Username), mail.WithPassword(cfg.Password))
	}
	c, err := mail.NewClient(cfg.Host, opts...)
	if err != nil {
		return nil, errors.New("mailer: configuration SMTP invalide")
	}
	return &SMTPMailer{client: c, fromAddress: cfg.FromAddress, fromName: cfg.FromName, contactRecipientEmail: cfg.ContactRecipientEmail}, nil
}

func (s *SMTPMailer) SendContactMessage(ctx context.Context, contact ContactMail) error {
	if s == nil || s.client == nil || s.contactRecipientEmail == "" || contact.Email == "" {
		return errors.New("mailer: envoi impossible")
	}
	m, err := s.buildContactMessage(contact)
	if err != nil {
		return err
	}
	if err := s.client.DialAndSendWithContext(ctx, m); err != nil {
		return errors.New("mailer: livraison échouée")
	}
	return nil
}

func (s *SMTPMailer) buildContactMessage(contact ContactMail) (*mail.Msg, error) {
	var body strings.Builder
	body.WriteString("Nouveau message depuis FoodShop\n\n")
	if contact.Company != "" {
		fmt.Fprintf(&body, "Entreprise : %s\n", contact.Company)
	}
	fmt.Fprintf(&body, "Nom : %s\nPrénom : %s\nAdresse : %s\nNPA / Localité : %s\n", contact.LastName, contact.FirstName, contact.Address, contact.PostalLocality)
	if contact.Phone != "" {
		fmt.Fprintf(&body, "Téléphone : %s\n", contact.Phone)
	}
	fmt.Fprintf(&body, "E-mail : %s\n\nMessage :\n%s", contact.Email, contact.Message)
	m := mail.NewMsg()
	if err := m.FromFormat(s.fromName, s.fromAddress); err != nil {
		return nil, errors.New("mailer: expéditeur invalide")
	}
	if err := m.To(s.contactRecipientEmail); err != nil {
		return nil, errors.New("mailer: destinataire invalide")
	}
	if err := m.ReplyTo(contact.Email); err != nil {
		return nil, errors.New("mailer: reply-to invalide")
	}
	// The configured FoodShop address remains the envelope author while Reply-To
	// sends an operator's answer to the already validated visitor address.
	m.Subject(ContactSubject)
	m.SetBodyString(mail.TypeTextPlain, body.String())
	return m, nil
}

func BuildPasswordLink(publicURL, path, rawToken string) (string, error) {
	u, err := url.Parse(publicURL)
	if err != nil || u.Host == "" || rawToken == "" {
		return "", errors.New("mailer: lien invalide")
	}
	u.Path = strings.TrimRight(u.Path, "/") + path
	u.RawQuery = ""
	// A URL fragment is handled by the Angular client and is not sent to the HTTP
	// server in the initial request, unlike a query parameter.
	u.Fragment = "token=" + url.QueryEscape(rawToken)
	return u.String(), nil
}

func (s *SMTPMailer) SendPasswordInvitation(ctx context.Context, p PasswordLinkMail) error {
	return s.send(ctx, p, "Définissez votre mot de passe FoodShop", 48)
}
func (s *SMTPMailer) SendPasswordReset(ctx context.Context, p PasswordLinkMail) error {
	return s.send(ctx, p, "Réinitialisez votre mot de passe FoodShop", 0)
}
func (s *SMTPMailer) send(ctx context.Context, p PasswordLinkMail, subject string, invitation int) error {
	if s == nil || s.client == nil || p.RecipientEmail == "" || p.Link == "" {
		return errors.New("mailer: envoi impossible")
	}
	verb := "réinitialiser"
	duration := "30 minutes"
	if invitation > 0 {
		verb = "définir"
		duration = "48 heures"
	}
	plain := fmt.Sprintf("Bonjour %s,\n\nUtilisez ce lien pour %s votre mot de passe FoodShop :\n%s\n\nCe lien expire dans %s. Si vous n’attendiez pas ce message, ignorez-le.\n", p.RecipientName, verb, p.Link, duration)
	htmlBody := fmt.Sprintf("<p>Bonjour %s,</p><p><a href=\"%s\">Utilisez ce lien</a> pour %s votre mot de passe FoodShop.</p><p>Ce lien expire dans %s. Si vous n’attendiez pas ce message, ignorez-le.</p>", html.EscapeString(p.RecipientName), html.EscapeString(p.Link), verb, duration)
	m := mail.NewMsg()
	if err := m.FromFormat(s.fromName, s.fromAddress); err != nil {
		return errors.New("mailer: expéditeur invalide")
	}
	if err := m.To(p.RecipientEmail); err != nil {
		return errors.New("mailer: destinataire invalide")
	}
	m.Subject(subject)
	// Password messages provide a plain-text body and an escaped HTML alternative;
	// go-mail selects the multipart representation and performs the SMTP exchange.
	m.SetBodyString(mail.TypeTextPlain, plain)
	m.AddAlternativeString(mail.TypeTextHTML, htmlBody)
	if err := s.client.DialAndSendWithContext(ctx, m); err != nil {
		// Transport details stay inside this boundary. The calling workflow receives
		// a stable error and decides whether to revoke, compensate, or report failure.
		return errors.New("mailer: livraison échouée")
	}
	return nil
}
