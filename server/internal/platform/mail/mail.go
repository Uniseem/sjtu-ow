package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"net/textproto"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed letter.tmpl
var letterTmplSrc string

//go:embed art/mark.png
var markPNG []byte

//go:embed art/horizon.png
var horizonPNG []byte

const (
	Closing       = "祝好！"
	Signature     = "SJTU-OW"
	NoReply       = "这封邮件由系统自动发送，请不要直接回复。"
	DefaultPrefix = "[SJTU-OW]"
	SMTPTimeout   = 20 * time.Second
)

var (
	ErrNotConfigured = errors.New("后台尚未配置 SMTP，无法发信。请在「设置 → 全站设置」中填写 SMTP 服务器和发件地址。")
	shanghai         = time.FixedZone("Asia/Shanghai", 8*3600)
	escapedText      = regexp.MustCompile(`(?:%[89A-Fa-f][0-9A-Fa-f])+`)
	letterTmpl       = template.Must(template.New("letter").Parse(letterTmplSrc))
)

type (
	Letter struct {
		Subject     string      `json:"subject"`
		Lead        string      `json:"lead"`
		Paragraphs  []string    `json:"paragraphs"`
		Facts       [][2]string `json:"facts"`
		Items       [][2]string `json:"items"`
		ItemLink    string      `json:"item_link"`
		Code        string      `json:"code"`
		Action      []string    `json:"action"`
		Note        string      `json:"note"`
		Reason      string      `json:"reason"`
		Unsubscribe string      `json:"unsubscribe"`
		Notice      string      `json:"notice"`
	}
	Person struct {
		Address string `json:"address"`
		Name    string `json:"name"`
	}
	Message struct {
		Subject, From, To string
		Header            textproto.MIMEHeader
		Raw               []byte
	}
	SMTP struct {
		Host, Username, Password, FromName, FromAddr, Security, Prefix string
		Port                                                           int
		Allowlist                                                      []string
		Timeout                                                        time.Duration
	}
	lineWrap struct {
		w io.Writer
		n int
	}
)

func Art() map[string][]byte {
	return map[string][]byte{"ow-mark": append([]byte(nil), markPNG...), "ow-horizon": append([]byte(nil), horizonPNG...)}
}

func Greeting(name string) string {
	if name == "" {
		return "你好："
	}
	return name + "，你好："
}

func Dated(now time.Time) string {
	t := now.In(shanghai)
	return fmt.Sprintf("%d 年 %d 月 %d 日", t.Year(), int(t.Month()), t.Day())
}

func SiteRoot(siteURL string) string { return strings.TrimRight(strings.TrimSpace(siteURL), "/") + "/" }

func SiteHost(siteURL string) string {
	if u, err := url.Parse(strings.TrimSpace(siteURL)); err == nil && u.Host != "" {
		return u.Host
	}
	return strings.TrimRight(strings.TrimSpace(siteURL), "/")
}

func PrefixSubject(subject, prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" || strings.HasPrefix(subject, prefix) {
		return subject
	}
	return strings.TrimSpace(prefix + " " + subject)
}

func FormatFrom(name, addr string) string {
	if name == "" {
		return addr
	}
	return fmt.Sprintf("%s <%s>", name, addr)
}

func People(in []Person) []Person {
	found, order := map[string]string{}, []string{}
	for _, p := range in {
		addr := strings.TrimSpace(p.Address)
		if addr == "" || strings.HasSuffix(addr, ".invalid") {
			continue
		}
		if _, ok := found[addr]; !ok {
			found[addr], order = p.Name, append(order, addr)
		}
	}
	sort.Strings(order)
	out := make([]Person, len(order))
	for i, addr := range order {
		out[i] = Person{Address: addr, Name: found[addr]}
	}
	return out
}

func ReadableURL(raw string) string {
	return escapedText.ReplaceAllStringFunc(raw, func(s string) string {
		dec, err := url.PathUnescape(s)
		if err != nil || dec == s || strings.ContainsRune(dec, '\uFFFD') {
			return s
		}
		return dec
	})
}

func (l Letter) action() (string, string) {
	if len(l.Action) >= 2 {
		return l.Action[0], l.Action[1]
	}
	if len(l.Action) == 1 {
		return l.Action[0], ""
	}
	return "", ""
}

func (l Letter) Text(name, siteURL string, now time.Time) string {
	var parts []string
	add := func(s string) {
		if s != "" {
			parts = append(parts, s)
		}
	}
	add(Greeting(name))
	add(l.Notice)
	add(l.Lead)
	if len(l.Facts) > 0 {
		lines := make([]string, len(l.Facts))
		for i, f := range l.Facts {
			lines[i] = f[0] + "：" + f[1]
		}
		add(strings.Join(lines, "\n"))
	}
	if l.Code != "" {
		add("验证码：" + l.Code)
	}
	if len(l.Items) > 0 {
		var lines []string
		for _, it := range l.Items {
			line := "- " + it[0]
			if it[1] != "" {
				line += "\n  " + it[1]
			}
			lines = append(lines, line)
		}
		add(strings.Join(lines, "\n"))
	}
	for _, p := range l.Paragraphs {
		add(p)
	}
	if label, href := l.action(); href != "" || label != "" {
		add(label + "：" + href)
	}
	add(l.Note)
	add(Closing)
	add(Signature + "\n" + Dated(now))
	unsub := ""
	if l.Unsubscribe != "" {
		unsub = "\n退订活动通知：" + l.Unsubscribe
	}
	add("——\n" + l.Reason + NoReply + unsub + "\n" + SiteRoot(siteURL))
	return strings.Join(parts, "\n\n")
}

func (l Letter) HTML(name, siteURL string, now time.Time) (string, error) {
	label, href := l.action()
	il := l.ItemLink
	if il == "" {
		il = "打开"
	}
	var b strings.Builder
	err := letterTmpl.Execute(&b, struct {
		Subject, Lead, Greeting, Notice, Code, ItemLink                                            string
		Facts, Items                                                                               [][2]string
		Paragraphs                                                                                 []string
		HasAction                                                                                  bool
		ActionLabel, ActionURL, ActionReadable, Note, Reason, Unsubscribe, Date, SiteURL, SiteHost string
		MarkCID, HorizonCID                                                                        template.URL
	}{
		l.Subject, l.Lead, Greeting(name), l.Notice, l.Code, il, l.Facts, l.Items, l.Paragraphs,
		label != "" || href != "", label, href, ReadableURL(href), l.Note, l.Reason, l.Unsubscribe,
		Dated(now), SiteRoot(siteURL), SiteHost(siteURL), "cid:ow-mark", "cid:ow-horizon",
	})
	return b.String(), err
}

func (l *lineWrap) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		if l.n == 76 {
			if _, err := l.w.Write([]byte("\r\n")); err != nil {
				return written, err
			}
			l.n = 0
		}
		n := min(76-l.n, len(p))
		if _, err := l.w.Write(p[:n]); err != nil {
			return written, err
		}
		l.n += n
		p = p[n:]
		written += n
	}
	return written, nil
}

func writeQPPart(mw *multipart.Writer, ct, body string) error {
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", ct)
	h.Set("Content-Transfer-Encoding", "quoted-printable")
	pw, err := mw.CreatePart(h)
	if err != nil {
		return err
	}
	qp := quotedprintable.NewWriter(pw)
	if _, err := qp.Write([]byte(body)); err != nil {
		return err
	}
	return qp.Close()
}

func Build(letter Letter, to Person, from, siteURL, prefix string, now time.Time) (Message, error) {
	if prefix == "" {
		prefix = DefaultPrefix
	}
	text := letter.Text(to.Name, siteURL, now)
	html, err := letter.HTML(to.Name, siteURL, now)
	if err != nil {
		return Message{}, err
	}
	var related bytes.Buffer
	rw := multipart.NewWriter(&related)
	if err := writeQPPart(rw, "text/html; charset=utf-8", html); err != nil {
		return Message{}, err
	}
	art := Art()
	for _, cid := range []string{"ow-mark", "ow-horizon"} {
		ih := textproto.MIMEHeader{"Content-Type": {"image/png"}, "Content-Transfer-Encoding": {"base64"}, "Content-ID": {"<" + cid + ">"}, "Content-Disposition": {"inline"}}
		pw, err := rw.CreatePart(ih)
		if err != nil {
			return Message{}, err
		}
		enc := base64.NewEncoder(base64.StdEncoding, &lineWrap{w: pw})
		if _, err := enc.Write(art[cid]); err != nil {
			return Message{}, err
		}
		if err := enc.Close(); err != nil {
			return Message{}, err
		}
	}
	if err := rw.Close(); err != nil {
		return Message{}, err
	}
	var alt bytes.Buffer
	aw := multipart.NewWriter(&alt)
	if err := writeQPPart(aw, "text/plain; charset=utf-8", text); err != nil {
		return Message{}, err
	}
	rp, err := aw.CreatePart(textproto.MIMEHeader{"Content-Type": {"multipart/related; boundary=" + rw.Boundary()}})
	if err != nil {
		return Message{}, err
	}
	if _, err := rp.Write(related.Bytes()); err != nil || aw.Close() != nil {
		return Message{}, errors.New("assemble failed")
	}
	ct := mime.FormatMediaType("multipart/alternative", map[string]string{"boundary": aw.Boundary()})
	subject := PrefixSubject(letter.Subject, prefix)
	h := textproto.MIMEHeader{}
	h.Set("Subject", mime.QEncoding.Encode("utf-8", subject))
	h.Set("From", from)
	h.Set("To", to.Address)
	h.Set("MIME-Version", "1.0")
	h.Set("Content-Type", ct)
	if letter.Unsubscribe != "" {
		h.Set("List-Unsubscribe", "<"+letter.Unsubscribe+">")
		h.Set("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
	}
	var buf bytes.Buffer
	for k, vs := range h {
		for _, v := range vs {
			fmt.Fprintf(&buf, "%s: %s\r\n", k, v)
		}
	}
	buf.WriteString("\r\n")
	buf.Write(alt.Bytes())
	return Message{Subject: subject, From: from, To: to.Address, Header: h, Raw: buf.Bytes()}, nil
}

func Deliver(ctx context.Context, cfg SMTP, letter Letter, to Person, siteURL string, now time.Time) (bool, error) {
	ps := People([]Person{to})
	if len(ps) == 0 {
		return true, nil
	}
	to = ps[0]
	if len(cfg.Allowlist) > 0 {
		ok := false
		for _, it := range cfg.Allowlist {
			if strings.EqualFold(strings.TrimSpace(it), to.Address) {
				ok = true
			}
		}
		if !ok {
			return true, nil
		}
	}
	if cfg.Host == "" || cfg.FromAddr == "" {
		return false, ErrNotConfigured
	}
	msg, err := Build(letter, to, FormatFrom(cfg.FromName, cfg.FromAddr), siteURL, cfg.Prefix, now)
	if err != nil {
		return false, err
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = SMTPTimeout
	}
	if cfg.Port == 0 {
		cfg.Port = 587
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := net.Dialer{Timeout: timeout}
	var conn net.Conn
	if strings.EqualFold(cfg.Security, "ssl") {
		conn, err = tls.DialWithDialer(&dialer, "tcp", addr, &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return false, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	c, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return false, err
	}
	defer c.Close()
	if strings.EqualFold(cfg.Security, "starttls") {
		if err := c.StartTLS(&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return false, err
		}
	}
	if cfg.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)); err != nil {
			return false, err
		}
	}
	if err := c.Mail(cfg.FromAddr); err != nil {
		return false, err
	}
	if err := c.Rcpt(to.Address); err != nil {
		return false, err
	}
	w, err := c.Data()
	if err != nil {
		return false, err
	}
	if _, err := w.Write(msg.Raw); err != nil {
		_ = w.Close()
		return false, err
	}
	if err := w.Close(); err != nil {
		return false, err
	}
	return false, c.Quit()
}
