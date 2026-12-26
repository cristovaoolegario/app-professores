// Package mail envia e-mails de texto simples por SMTP.
package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/textproto"
	"time"
)

const timeout = 10 * time.Second

// Sender é um servidor SMTP. Sem User não há autenticação (Mailpit local).
type Sender struct {
	Addr       string // host:porta
	From       string
	User       string
	Password   string
	RequireTLS bool // recusa enviar se o servidor não oferecer STARTTLS
}

// ParseAddress aceita só um endereço simples, sem nome nem comentários.
func ParseAddress(s string) (string, error) {
	a, err := netmail.ParseAddress(s)
	if err != nil || a.Address != s || a.Name != "" || len(s) > 254 {
		return "", errors.New("e-mail inválido")
	}
	return s, nil
}

// Send envia uma mensagem. to tem de vir de ParseAddress. O erro pode ir para o
// log: a resposta de um servidor SMTP costuma repetir o endereço, por isso fica
// só o código.
func (s Sender) Send(ctx context.Context, to, subject, body string) error {
	err := s.send(ctx, to, subject, body)
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return fmt.Errorf("o servidor SMTP respondeu %d", reply.Code)
	}
	return err
}

func (s Sender) send(ctx context.Context, to, subject, body string) (err error) {
	msg, err := s.message(to, subject, body)
	if err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(s.Addr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return err
	}
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return errors.Join(err, conn.Close())
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return errors.Join(err, conn.Close())
	}
	// Depois do Quit o Close devolve erro por já estar fechado; não interessa.
	defer func() { _ = c.Close() }()

	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	} else if s.RequireTLS {
		return errors.New("servidor SMTP sem STARTTLS")
	}
	if s.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Password, host)); err != nil {
			return err
		}
	}
	if err := c.Mail(s.From); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func (s Sender) message(to, subject, body string) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n",
		s.From, to, mime.QEncoding.Encode("utf-8", subject), time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	w := quotedprintable.NewWriter(&b)
	if _, err := w.Write([]byte(body)); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
