package mailer

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	stdmail "net/mail"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/config"
)

func TestBuildPasswordLinkUsesFragment(t *testing.T) {
	link, err := BuildPasswordLink("http://localhost:4200", "/set-password", "a+b/c")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(link)
	if u.Path != "/set-password" || u.RawQuery != "" || !strings.HasPrefix(u.Fragment, "token=") {
		t.Fatal(link)
	}
	if strings.Contains(link, "?token=") {
		t.Fatal("token leaked in query")
	}
}

func TestContactMessageUsesConfiguredHeadersAndPlainTextBody(t *testing.T) {
	smtp := &SMTPMailer{fromAddress: "noreply@foodshop.local", fromName: "FoodShop", contactRecipientEmail: "contact@foodshop.local"}
	message, err := smtp.buildContactMessage(ContactMail{
		Company: "Petracca SA\r\nBcc: attacker@example.invalid", LastName: "Dupont", FirstName: "Jean",
		Address: "Rue Exemple 1", PostalLocality: "1800 Vevey", Phone: "+41 21 000 00 00",
		Email: "client@example.com", Message: "Bonjour été\nJe souhaiterais…",
	})
	if err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	if _, err = message.WriteTo(&raw); err != nil {
		t.Fatal(err)
	}
	text := raw.String()
	parsed, err := stdmail.ReadMessage(bytes.NewReader(raw.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil || parsed.Header.Get("To") != "<contact@foodshop.local>" || parsed.Header.Get("From") != `"FoodShop" <noreply@foodshop.local>` || parsed.Header.Get("Reply-To") != "<client@example.com>" || subject != ContactSubject || parsed.Header.Get("Bcc") != "" {
		t.Fatalf("configured contact headers missing or injected: %#v", parsed.Header)
	}
	decodedBody, err := io.ReadAll(quotedprintable.NewReader(parsed.Body))
	if err != nil {
		t.Fatal(err)
	}
	text = string(decodedBody)
	for _, expected := range []string{"Entreprise : Petracca SA", "Nom : Dupont", "Prénom : Jean", "Adresse : Rue Exemple 1", "NPA / Localité : 1800 Vevey", "Téléphone : +41 21 000 00 00", "E-mail : client@example.com", "Bonjour été"} {
		if !strings.Contains(text, expected) {
			t.Fatalf("missing %q in contact message", expected)
		}
	}
}

func TestContactMessageOmitsAbsentOptionalLines(t *testing.T) {
	smtp := &SMTPMailer{fromAddress: "noreply@foodshop.local", fromName: "FoodShop", contactRecipientEmail: "contact@foodshop.local"}
	message, err := smtp.buildContactMessage(ContactMail{LastName: "Dupont", FirstName: "Jean", Address: "Rue 1", PostalLocality: "1000 Lausanne", Email: "client@example.com", Message: "Bonjour"})
	if err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	_, _ = message.WriteTo(&raw)
	if strings.Contains(raw.String(), "Entreprise :") || strings.Contains(raw.String(), "Téléphone :") {
		t.Fatal("absent optional field rendered")
	}
}

func TestSMTPMailerSendsPlainAndHTMLToLocalTransport(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("local transport unavailable: %v", err)
	}
	defer listener.Close()
	done := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- ""
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		fmt.Fprint(conn, "220 local ESMTP\r\n")
		var data strings.Builder
		inData := false
		for {
			line, readErr := reader.ReadString('\n')
			if readErr != nil {
				break
			}
			if inData {
				if line == ".\r\n" {
					fmt.Fprint(conn, "250 queued\r\n")
					done <- data.String()
					inData = false
					continue
				}
				data.WriteString(line)
				continue
			}
			command := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(command, "EHLO"):
				fmt.Fprint(conn, "250-local\r\n250 8BITMIME\r\n")
			case strings.HasPrefix(command, "MAIL FROM"), strings.HasPrefix(command, "RCPT TO"):
				fmt.Fprint(conn, "250 ok\r\n")
			case command == "DATA":
				inData = true
				fmt.Fprint(conn, "354 end data\r\n")
			case command == "QUIT":
				fmt.Fprint(conn, "221 bye\r\n")
				return
			default:
				fmt.Fprint(conn, "250 ok\r\n")
			}
		}
	}()
	port, _ := strconv.Atoi(strings.Split(listener.Addr().String(), ":")[1])
	smtp, err := NewSMTP(config.MailerConfig{Host: "127.0.0.1", Port: port, FromAddress: "noreply@foodshop.local", FromName: "FoodShop"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err = smtp.SendPasswordInvitation(ctx, PasswordLinkMail{RecipientEmail: "user@example.invalid", RecipientName: "Alice", Link: "http://localhost:4200/set-password#token=opaque", ExpiresAt: time.Now().Add(48 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	select {
	case body := <-done:
		if !strings.Contains(strings.ToLower(body), "multipart/alternative") || !strings.Contains(body, "Subject:") {
			t.Fatal("missing multipart invitation")
		}
	case <-ctx.Done():
		t.Fatal("SMTP timeout")
	}
}
