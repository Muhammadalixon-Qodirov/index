package legal

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Mailer — xabarnomani elektron pochtaga yuboruvchi.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// SMTP — idora pochta serveri orqali yuborish. STARTTLS majburiy: parol ochiq uzatilmaydi.
type SMTP struct {
	Addr     string // host:port
	From     string
	User     string
	Password string
}

func (m SMTP) Send(ctx context.Context, to, subject, body string) error {
	host, _, err := net.SplitHostPort(m.Addr)
	if err != nil {
		return err
	}
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("manzil: %w", err)
	}
	from, err := mail.ParseAddress(m.From)
	if err != nil {
		return fmt.Errorf("jo'natuvchi: %w", err)
	}
	dialer := net.Dialer{Timeout: 15 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", m.Addr)
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(time.Minute))
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); !ok {
		return errors.New("pochta serveri STARTTLS ni qo'llamaydi")
	}
	if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if m.User != "" {
		if err := c.Auth(smtp.PlainAuth("", m.User, m.Password, host)); err != nil {
			return err
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(rcpt.Address); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	msg := "From: " + from.String() + "\r\nTo: " + rcpt.String() +
		"\r\nSubject: " + mime.QEncoding.Encode("utf-8", subject) +
		"\r\nDate: " + time.Now().Format(time.RFC1123Z) +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" +
		strings.ReplaceAll(body, "\n", "\r\n")
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

var mailSubject = map[string]string{
	"new":     "Yangi topshiriq",
	"changed": "Hujjat o'zgardi",
	"unread":  "Hujjat bilan hali tanishilmagan",
	"due":     "Topshiriq muddati yaqinlashmoqda",
}

// Deliver yuborilmagan xabarnomalarni pochtaga jo'natadi. Pochta sozlanmagan bo'lsa yoki
// foydalanuvchining manzili bo'lmasa, xabarnoma faqat tizim ichida ko'rinadi.
func (s *Service) Deliver(ctx context.Context) (int, error) {
	if s.mailer == nil {
		return 0, nil
	}
	type letter struct {
		ID                             int64
		Email, Kind, Number, Title     string
		Clause, Deadline, DeadlineText *string
	}
	rows, err := s.db.Query(ctx, `
		SELECT n.id, u.email, n.kind, d.number, d.title, t.clause, to_char(t.deadline, 'DD.MM.YYYY'), t.deadline_text
		FROM legal.notice n JOIN iam.app_user u ON u.id = n.user_id AND u.active AND u.email <> ''
		JOIN legal.document d ON d.id = n.document AND d.status = 'sent' AND d.revision = n.revision
		LEFT JOIN legal.task t ON t.id = n.task
		WHERE n.mailed_at IS NULL AND n.read_at IS NULL AND n.created_at > $1 ORDER BY n.id LIMIT 200`, s.now().AddDate(0, 0, -2))
	if err != nil {
		return 0, err
	}
	letters, err := pgx.CollectRows(rows, pgx.RowToStructByPos[letter])
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, l := range letters {
		body := fmt.Sprintf("%s\n\n%s-son: %s\n", mailSubject[l.Kind], l.Number, l.Title)
		if l.Clause != nil && l.Deadline != nil {
			body += fmt.Sprintf("Band: %s. Muddat: %s.\n", *l.Clause, *l.Deadline)
		}
		body += "\nBatafsil INDEX tizimining «Topshiriqlar» bo'limida.\nBu rasmiy matn emas. Rasmiy matn lex.uz saytida.\n"
		if err := s.mailer.Send(ctx, l.Email, "INDEX: "+mailSubject[l.Kind]+" — "+l.Number+"-son", body); err != nil {
			return sent, fmt.Errorf("xabarnoma %d: %w", l.ID, err) // keyingi soatda qayta urinadi
		}
		if _, err := s.db.Exec(ctx, `UPDATE legal.notice SET mailed_at = $2 WHERE id = $1`, l.ID, s.now()); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}
