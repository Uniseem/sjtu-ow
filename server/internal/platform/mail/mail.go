package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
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
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/jobs"
)

//go:embed letter.tmpl
var letterTmplSrc string

//go:embed art/mark.png
var markPNG []byte

//go:embed art/horizon.png
var horizonPNG []byte

const (
	Closing, Signature, DefaultPrefix = "祝好！", "SJTU-OW", "[SJTU-OW]"
	NoReply, KindLetter               = "这封邮件由系统自动发送，请不要直接回复。", "mail.letter"
	SMTPTimeout, Wait                 = 20 * time.Second, 7 * 24 * time.Hour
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
	if prefix = strings.TrimSpace(prefix); prefix == "" || strings.HasPrefix(subject, prefix) {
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
		if addr := strings.TrimSpace(p.Address); addr != "" && !strings.HasSuffix(addr, ".invalid") {
			if _, ok := found[addr]; !ok {
				found[addr], order = p.Name, append(order, addr)
			}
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
		if dec, err := url.PathUnescape(s); err == nil && dec != s && !strings.ContainsRune(dec, '\uFFFD') {
			return dec
		}
		return s
	})
}
func (l Letter) action() (string, string) {
	switch len(l.Action) {
	case 0:
		return "", ""
	case 1:
		return l.Action[0], ""
	default:
		return l.Action[0], l.Action[1]
	}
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
		lines := make([]string, len(l.Items))
		for i, it := range l.Items {
			lines[i] = "- " + it[0]
			if it[1] != "" {
				lines[i] += "\n  " + it[1]
			}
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
	}{l.Subject, l.Lead, Greeting(name), l.Notice, l.Code, il, l.Facts, l.Items, l.Paragraphs, label != "" || href != "", label, href, ReadableURL(href), l.Note, l.Reason, l.Unsubscribe, Dated(now), SiteRoot(siteURL), SiteHost(siteURL), "cid:ow-mark", "cid:ow-horizon"})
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
		l.n, p, written = l.n+n, p[n:], written+n
	}
	return written, nil
}
func writeQPPart(mw *multipart.Writer, ct, body string) error {
	pw, err := mw.CreatePart(textproto.MIMEHeader{"Content-Type": {ct}, "Content-Transfer-Encoding": {"quoted-printable"}})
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
	var related, alt, buf bytes.Buffer
	rw := multipart.NewWriter(&related)
	if err := writeQPPart(rw, "text/html; charset=utf-8", html); err != nil {
		return Message{}, err
	}
	art := Art()
	for _, cid := range []string{"ow-mark", "ow-horizon"} {
		pw, err := rw.CreatePart(textproto.MIMEHeader{"Content-Type": {"image/png"}, "Content-Transfer-Encoding": {"base64"}, "Content-ID": {"<" + cid + ">"}, "Content-Disposition": {"inline"}})
		if err != nil {
			return Message{}, err
		}
		enc := base64.NewEncoder(base64.StdEncoding, &lineWrap{w: pw})
		if _, err := enc.Write(art[cid]); err != nil || enc.Close() != nil {
			return Message{}, errors.New("encode cid image")
		}
	}
	if err := rw.Close(); err != nil {
		return Message{}, err
	}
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
	subject := PrefixSubject(letter.Subject, prefix)
	h := textproto.MIMEHeader{"Subject": {mime.QEncoding.Encode("utf-8", subject)}, "From": {from}, "To": {to.Address}, "MIME-Version": {"1.0"}, "Content-Type": {mime.FormatMediaType("multipart/alternative", map[string]string{"boundary": aw.Boundary()})}}
	if letter.Unsubscribe != "" {
		h.Set("List-Unsubscribe", "<"+letter.Unsubscribe+">")
		h.Set("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
	}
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
	if len(ps) == 0 || (len(cfg.Allowlist) > 0 && !slices.ContainsFunc(cfg.Allowlist, func(it string) bool { return strings.EqualFold(strings.TrimSpace(it), ps[0].Address) })) {
		return true, nil
	}
	to = ps[0]
	if cfg.Host == "" || cfg.FromAddr == "" {
		return false, ErrNotConfigured
	}
	msg, err := Build(letter, to, FormatFrom(cfg.FromName, cfg.FromAddr), siteURL, cfg.Prefix, now)
	if err != nil {
		return false, err
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = SMTPTimeout
	}
	if cfg.Port == 0 {
		cfg.Port = 587
	}
	addr, dialer := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), net.Dialer{Timeout: cfg.Timeout}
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
	_ = conn.SetDeadline(time.Now().Add(cfg.Timeout))
	c, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return false, err
	}
	defer c.Close()
	if strings.EqualFold(cfg.Security, "starttls") {
		err = c.StartTLS(&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12})
	}
	if err == nil && cfg.Username != "" {
		err = c.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host))
	}
	db.Run(&err, func() error { return c.Mail(cfg.FromAddr) })
	db.Run(&err, func() error { return c.Rcpt(to.Address) })
	var w io.WriteCloser
	db.Assign(&err, &w, c.Data)
	if err != nil {
		return false, err
	}
	if _, err = w.Write(msg.Raw); err != nil {
		_ = w.Close()
		return false, err
	}
	return false, errors.Join(w.Close(), c.Quit())
}

type outboxPayload struct {
	Letter  Letter `json:"letter"`
	To      Person `json:"to"`
	SiteURL string `json:"site_url"`
}

func Open(actorID int64) *app.LetterBatch {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return &app.LetterBatch{Key: hex.EncodeToString(b[:]), ActorID: actorID}
}
func recipientsJSON(ps []Person) string {
	pairs := make([][2]string, len(ps))
	for i, p := range ps {
		pairs[i] = [2]string{p.Address, p.Name}
	}
	b, _ := json.Marshal(pairs)
	return string(b)
}
func ParseRecipients(raw string) []Person {
	var pairs [][2]string
	if json.Unmarshal([]byte(raw), &pairs) != nil {
		return nil
	}
	out := make([]Person, len(pairs))
	for i, p := range pairs {
		out[i] = Person{Address: p[0], Name: p[1]}
	}
	return out
}
func enqueueOutbox(ctx context.Context, tx *db.Tx, siteURL string, letter Letter, people []Person, now time.Time) (int, error) {
	for i, p := range people {
		raw, err := json.Marshal(outboxPayload{Letter: letter, To: p, SiteURL: siteURL})
		if err == nil {
			_, err = jobs.Enqueue(ctx, tx, jobs.Job{Kind: KindLetter, Lane: jobs.LaneMail, Args: string(raw)}, now)
		}
		if err != nil {
			return i, err
		}
	}
	return len(people), nil
}
func Send(ctx context.Context, tx *db.Tx, batch *app.LetterBatch, siteURL string, l Letter, recipients []Person, now time.Time) (int, error) {
	people := People(recipients)
	if len(people) == 0 {
		return 0, nil
	}
	l.Paragraphs, l.Facts, l.Items = append([]string{}, l.Paragraphs...), append([][2]string{}, l.Facts...), append([][2]string{}, l.Items...)
	if len(l.Action) == 0 {
		l.Action = nil
	}
	if l.ItemLink == "" {
		l.ItemLink = "打开"
	}
	if batch == nil || batch.ActorID == 0 {
		return enqueueOutbox(ctx, tx, siteURL, l, people, now)
	}
	body, err := json.Marshal(l)
	if err != nil {
		return 0, err
	}
	var existingID int64
	var existingRecs string
	if err = tx.QueryRowContext(ctx, `SELECT id, recipients FROM held_letters WHERE batch = ? AND state = 'waiting' AND letter = ?`, batch.Key, string(body)).Scan(&existingID, &existingRecs); err == nil {
		have := ParseRecipients(existingRecs)
		for _, p := range people {
			if !slices.ContainsFunc(have, func(x Person) bool { return x.Address == p.Address }) {
				have = append(have, p)
			}
		}
		return 0, db.Exec(ctx, tx, `UPDATE held_letters SET recipients = ? WHERE id = ?`, recipientsJSON(have), existingID)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if err := db.Exec(ctx, tx, `INSERT INTO held_letters (batch, actor_id, letter, recipients, state, created_at) VALUES (?, ?, ?, ?, 'waiting', ?)`, batch.Key, batch.ActorID, string(body), recipientsJSON(people), db.FormatUTC(now)); err != nil {
		return 0, err
	}
	batch.Held++
	return 0, nil
}
func Decide(ctx context.Context, tx *db.Tx, actorID int64, batchKey string, keep []int64, anyone bool, siteURL string, now time.Time) (int, int, error) {
	q, args := `SELECT id, letter, recipients FROM held_letters WHERE batch = ?`, []any{batchKey}
	if !anyone {
		q, args = q+` AND actor_id = ? AND created_at >= ?`, append(args, actorID, db.FormatUTC(now.Add(-Wait)))
	}
	type row struct {
		id           int64
		letter, recs string
	}
	list, err := db.QueryAll(ctx, tx, func(sc db.Scanner) (r row, err error) { return r, sc.Scan(&r.id, &r.letter, &r.recs) }, q, args...)
	if err != nil {
		return 0, 0, err
	}
	letters, people := 0, 0
	for _, r := range list {
		state := "skipped"
		if slices.Contains(keep, r.id) {
			state = "sent"
		}
		n, err := db.ExecRows(ctx, tx, `UPDATE held_letters SET state = ?, decided_at = ? WHERE id = ? AND state = 'waiting'`, state, db.FormatUTC(now), r.id)
		if err != nil {
			return letters, people, err
		}
		if n > 0 && state == "sent" {
			var letter Letter
			if err := json.Unmarshal([]byte(r.letter), &letter); err != nil {
				return letters, people, err
			}
			queued, err := enqueueOutbox(ctx, tx, siteURL, letter, ParseRecipients(r.recs), now)
			if err != nil {
				return letters, people, err
			}
			letters, people = letters+1, people+queued
		}
	}
	return letters, people, nil
}
func SendAll(ctx context.Context, tx *db.Tx, batchKey, siteURL string, now time.Time) (int, int, error) {
	ids, err := db.QueryCol[int64](ctx, tx, `SELECT id FROM held_letters WHERE batch = ? AND state = 'waiting'`, batchKey)
	if err != nil {
		return 0, 0, err
	}
	return Decide(ctx, tx, 0, batchKey, ids, true, siteURL, now)
}
func MarkBack(ctx context.Context, tx *db.Tx, batchKey, back string, inBackOffice bool) error {
	return db.Exec(ctx, tx, `UPDATE held_letters SET back = ?, in_back_office = ? WHERE batch = ? AND state = 'waiting'`, back[:min(len(back), 500)], db.BoolInt(inBackOffice), batchKey)
}
func DynamicHandler(reader func(context.Context) (SMTP, error)) jobs.Handler {
	return func(ctx context.Context, _ *db.DB, j jobs.Job) error {
		cfg, err := reader(ctx)
		var p outboxPayload
		if err == nil {
			err = json.Unmarshal([]byte(j.Args), &p)
		}
		if err == nil {
			_, err = Deliver(ctx, cfg, p.Letter, p.To, p.SiteURL, time.Now())
		}
		return err
	}
}
