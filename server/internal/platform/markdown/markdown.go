package markdown

import (
	"bytes"
	"fmt"
	htmlpkg "html"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const trailing = ".,;:!?)]}'\""

var (
	bareURL      = regexp.MustCompile(`https?://[^\s<>"'（）【】「」『』《》，。！？；：、]+`)
	bvPattern    = regexp.MustCompile(`BV[0-9A-Za-z]+`)
	bvExact      = regexp.MustCompile(`^BV[0-9A-Za-z]+$`)
	digitsExact  = regexp.MustCompile(`^\d+$`)
	badScheme    = regexp.MustCompile(`(?i)^(vbscript|javascript|file|data):`)
	okData       = regexp.MustCompile(`(?i)^data:image/(gif|png|jpeg|webp);`)
	biliHosts    = map[string]bool{"bilibili.com": true, "www.bilibili.com": true, "m.bilibili.com": true, "player.bilibili.com": true}
	b23Hosts     = map[string]bool{"b23.tv": true, "www.b23.tv": true}
	headingsMap  = map[int]int{1: 2, 2: 2, 3: 3, 4: 3, 5: 3, 6: 3}
	cjkRegex     = regexp.MustCompile(`[\p{Han}\x{3400}-\x{4DBF}\x{F900}-\x{FAFF}]`)
	latinRegex   = regexp.MustCompile(`[A-Za-z0-9]+(?:['’.-][A-Za-z0-9]+)*`)
	headingRegex = regexp.MustCompile(`(?i)<(h[23])(\s[^>]*)?>(.*?)</(h[23])\s*>`)
	idAttrRegex  = regexp.MustCompile(`(?i)\sid=(".*?"|'.*?'|\S+)`)
	tagRegex     = regexp.MustCompile(`<[^>]*>`)
	escReplacer  = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

	kindRaw  = ast.NewNodeKind("SiteRawBlock")
	kindWrap = ast.NewNodeKind("SiteTableWrap")
)

type (
	Stats   struct{ Images, Videos int }
	Heading struct {
		Level  int    `json:"level"`
		Anchor string `json:"anchor"`
		Text   string `json:"text"`
	}
	site struct {
		siteURL string
		stats   Stats
		short   map[string]string
	}
	rawBlock struct {
		ast.BaseBlock
		HTML string
	}
	tableWrap struct{ ast.BaseBlock }
)

func (n *rawBlock) Kind() ast.NodeKind          { return kindRaw }
func (n *rawBlock) Dump(src []byte, level int)  { ast.DumpHelper(n, src, level, nil, nil) }
func (n *rawBlock) IsRaw() bool                 { return true }
func (n *tableWrap) Kind() ast.NodeKind         { return kindWrap }
func (n *tableWrap) Dump(src []byte, level int) { ast.DumpHelper(n, src, level, nil, nil) }
func esc(s string) string                       { return escReplacer.Replace(s) }

func plain(n ast.Node, src []byte) string {
	var b strings.Builder
	var walk func(ast.Node)
	walk = func(n ast.Node) {
		switch t := n.(type) {
		case *ast.Text:
			b.Write(util.ResolveEntityNames(util.UnescapePunctuations(t.Segment.Value(src))))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte('\n')
			}
			return
		case *ast.String:
			b.Write(t.Value)
			return
		case *ast.CodeSpan:
			return
		}
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func (s *site) ownImage(src string) bool {
	u, err := url.Parse(src)
	if err != nil {
		return false
	}
	if u.Scheme == "" && u.Host == "" {
		return strings.HasPrefix(src, "/")
	}
	su, _ := url.Parse(s.siteURL)
	return (u.Scheme == "http" || u.Scheme == "https") && su.Host != "" && u.Host == su.Host
}

func validLink(dest string) bool {
	d := strings.TrimSpace(dest)
	return !badScheme.MatchString(d) || okData.MatchString(d)
}

func (s *site) videoSrc(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if b23Hosts[host] {
		return s.short[raw]
	}
	if !biliHosts[host] {
		return ""
	}
	q := u.Query()
	bvid := q.Get("bvid")
	if bvid != "" && !bvExact.MatchString(bvid) {
		bvid = ""
	}
	if bvid == "" {
		if bvid = bvPattern.FindString(u.Path); bvid == "" {
			bvid = bvPattern.FindString(raw)
		}
	}
	if bvid == "" {
		return ""
	}
	src := "https://player.bilibili.com/player.html?bvid=" + bvid
	for _, k := range []string{"p", "page"} {
		if v := q.Get(k); v != "" {
			if n, err := strconv.Atoi(v); err == nil && digitsExact.MatchString(v) && n > 1 {
				src += "&page=" + strconv.Itoa(n)
			}
			break
		}
	}
	return src
}

func (s *site) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	src := reader.Source()
	var hdgs []*ast.Heading
	var paras, tables, inlines []ast.Node
	var quotes []*ast.Blockquote
	var links []*ast.Link
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := n.(type) {
		case *ast.Heading:
			hdgs = append(hdgs, t)
		case *ast.Paragraph:
			paras = append(paras, t)
		case *extast.Table:
			tables = append(tables, t)
		case *ast.Blockquote:
			quotes = append(quotes, t)
		case *ast.Link:
			links = append(links, t)
		}
		switch n.(type) {
		case *ast.Paragraph, *ast.TextBlock, *ast.Heading, *extast.TableCell:
			inlines = append(inlines, n)
		}
		return ast.WalkContinue, nil
	})
	for _, h := range hdgs {
		h.Level = headingsMap[h.Level]
	}
	for _, l := range links {
		if !validLink(string(l.Destination)) {
			lit := ast.NewString([]byte("[" + plain(l, src) + "](" + string(l.Destination) + ")"))
			lit.SetRaw(false)
			l.Parent().ReplaceChild(l.Parent(), l, lit)
		}
	}
	for _, p := range paras {
		if p.Parent() != nil {
			if blk := s.standalone(p, src); blk != nil {
				p.Parent().ReplaceChild(p.Parent(), p, blk)
			}
		}
	}
	for _, p := range inlines {
		if p.Parent() != nil || p.Kind() == ast.KindDocument {
			s.linkBareURLs(p, src)
		}
	}
	for _, q := range quotes {
		attribution(q, src)
	}
	for _, t := range tables {
		wrap, par := &tableWrap{}, t.Parent()
		par.ReplaceChild(par, t, wrap)
		wrap.AppendChild(wrap, t)
	}
}

func (s *site) standalone(p ast.Node, src []byte) ast.Node {
	var kids []ast.Node
	for c := p.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); !ok || strings.TrimSpace(string(t.Segment.Value(src))) != "" {
			kids = append(kids, c)
		}
	}
	if len(kids) == 0 {
		return nil
	}
	allImg, allTxt := true, true
	for _, k := range kids {
		_, isImg := k.(*ast.Image)
		_, isTxt := k.(*ast.Text)
		allImg, allTxt = allImg && isImg, allTxt && isTxt
	}
	if allImg {
		var out strings.Builder
		for _, k := range kids {
			if !s.ownImage(string(k.(*ast.Image).Destination)) {
				return nil
			}
		}
		for _, k := range kids {
			img := k.(*ast.Image)
			capText, note := plain(img, src), ""
			if capText != "" {
				note = "<figcaption>" + esc(capText) + "</figcaption>"
			}
			fmt.Fprintf(&out, `<figure><img src="%s" alt="%s" loading="lazy">%s</figure>`+"\n", esc(string(img.Destination)), esc(capText), note)
		}
		s.stats.Images += len(kids)
		return &rawBlock{HTML: out.String()}
	}
	link := ""
	if allTxt {
		var b strings.Builder
		for _, k := range kids {
			b.Write(k.(*ast.Text).Segment.Value(src))
		}
		if cand := strings.TrimSpace(b.String()); cand != "" && bareURL.FindString(cand) == cand {
			link = cand
		}
	} else if len(kids) == 1 {
		if l, ok := kids[0].(*ast.Link); ok {
			link = string(l.Destination)
		}
	}
	if player := s.videoSrc(link); player != "" {
		s.stats.Videos++
		return &rawBlock{HTML: `<figure class="c-prose__video"><iframe src="` + esc(player) + `" title="B 站视频" allowfullscreen loading="lazy" referrerpolicy="strict-origin-when-cross-origin"></iframe></figure>` + "\n"}
	}
	return nil
}

func (s *site) linkBareURLs(parent ast.Node, src []byte) {
	rawStr := func(v string) *ast.String { n := ast.NewString([]byte(v)); n.SetRaw(true); return n }
	var run []*ast.Text
	flush := func() {
		if len(run) == 0 {
			return
		}
		defer func() { run = nil }()
		var b strings.Builder
		for _, t := range run {
			b.Write(t.Segment.Value(src))
		}
		joined := b.String()
		if !strings.Contains(joined, "://") {
			return
		}
		last := run[len(run)-1]
		soft, hard := last.SoftLineBreak(), last.HardLineBreak()
		var pieces []ast.Node
		pos, hit := 0, false
		for _, m := range bareURL.FindAllStringIndex(joined, -1) {
			addr := strings.TrimRight(joined[m[0]:m[1]], trailing)
			if addr == "" || !validLink(addr) {
				continue
			}
			hit = true
			if m[0] > pos {
				pieces = append(pieces, rawStr(joined[pos:m[0]]))
			}
			lnk := ast.NewLink()
			lnk.Destination = []byte(addr)
			lnk.AppendChild(lnk, rawStr(addr))
			pieces, pos = append(pieces, lnk), m[0]+len(addr)
		}
		if !hit {
			return
		}
		if pos < len(joined) {
			pieces = append(pieces, rawStr(joined[pos:]))
		}
		for _, p := range pieces {
			parent.InsertBefore(parent, run[0], p)
		}
		for _, t := range run {
			parent.RemoveChild(parent, t)
		}
		if soft || hard {
			br := ast.NewTextSegment(text.NewSegment(0, 0))
			br.SetSoftLineBreak(soft)
			br.SetHardLineBreak(hard)
			parent.InsertAfter(parent, pieces[len(pieces)-1], br)
		}
	}
	for c := parent.FirstChild(); c != nil; {
		next := c.NextSibling()
		if t, ok := c.(*ast.Text); ok {
			run = append(run, t)
			if t.SoftLineBreak() || t.HardLineBreak() {
				flush()
			}
		} else {
			flush()
		}
		c = next
	}
	flush()
}

func attribution(q *ast.Blockquote, src []byte) {
	last, ok := q.LastChild().(*ast.Paragraph)
	if !ok {
		return
	}
	var kids []ast.Node
	breakAt := -1
	for c := last.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok && (t.SoftLineBreak() || t.HardLineBreak()) {
			breakAt = len(kids)
		}
		kids = append(kids, c)
	}
	tail := kids[breakAt+1:]
	if len(tail) == 0 {
		return
	}
	var b strings.Builder
	for _, c := range tail {
		t, ok := c.(*ast.Text)
		if !ok {
			return
		}
		b.Write(util.ResolveEntityNames(util.UnescapePunctuations(t.Segment.Value(src))))
	}
	source := strings.TrimSpace(b.String())
	if !strings.HasPrefix(source, "——") {
		return
	}
	footer := &rawBlock{HTML: "<footer>" + esc(source) + "</footer>\n"}
	if breakAt >= 0 {
		for _, c := range tail {
			last.RemoveChild(last, c)
		}
		if t, ok := kids[breakAt].(*ast.Text); ok {
			t.SetSoftLineBreak(false)
			t.SetHardLineBreak(false)
		}
		q.InsertAfter(q, last, footer)
	} else {
		q.ReplaceChild(q, last, footer)
	}
}

type siteRenderer struct{ s *site }

func (r *siteRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindRaw, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString(n.(*rawBlock).HTML)
		}
		return ast.WalkSkipChildren, nil
	})
	reg.Register(kindWrap, func(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString(`<div class="c-prose__table">`)
		} else {
			_, _ = w.WriteString("</div>\n")
		}
		return ast.WalkContinue, nil
	})
	reg.Register(ast.KindHTMLBlock, func(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			hb := n.(*ast.HTMLBlock)
			lines := hb.Lines()
			parts := make([]string, 0, lines.Len()+1)
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				parts = append(parts, strings.TrimRight(string(seg.Value(src)), "\n"))
			}
			if cl := hb.ClosureLine; cl.Len() > 0 {
				parts = append(parts, strings.TrimRight(string(cl.Value(src)), "\n"))
			}
			_, _ = w.WriteString("<p>" + strings.ReplaceAll(esc(strings.Join(parts, "\n")), "\n", "<br>\n") + "</p>\n")
		}
		return ast.WalkSkipChildren, nil
	})
	reg.Register(ast.KindRawHTML, func(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			segs := n.(*ast.RawHTML).Segments
			for i := 0; i < segs.Len(); i++ {
				seg := segs.At(i)
				_, _ = w.WriteString(esc(string(seg.Value(src))))
			}
		}
		return ast.WalkSkipChildren, nil
	})
	reg.Register(ast.KindString, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString(esc(string(n.(*ast.String).Value)))
		}
		return ast.WalkContinue, nil
	})
	reg.Register(extast.KindStrikethrough, func(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString("<s>")
		} else {
			_, _ = w.WriteString("</s>")
		}
		return ast.WalkContinue, nil
	})
	reg.Register(ast.KindImage, func(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			img := n.(*ast.Image)
			dest, alt := string(img.Destination), plain(img, src)
			switch {
			case r.s.ownImage(dest):
				r.s.stats.Images++
				_, _ = w.WriteString(`<img src="` + esc(dest) + `" alt="` + esc(alt) + `" loading="lazy">`)
			case strings.HasPrefix(strings.ToLower(dest), "http://"), strings.HasPrefix(strings.ToLower(dest), "https://"):
				if alt == "" {
					alt = "图片"
				}
				_, _ = w.WriteString(`<a href="` + esc(dest) + `">` + esc(alt) + `</a>`)
			default:
				_, _ = w.WriteString(esc(alt))
			}
		}
		return ast.WalkSkipChildren, nil
	})
}

type strikeParser struct{}

func (strikeParser) IsDelimiter(b byte) bool                   { return b == '~' }
func (strikeParser) CanOpenCloser(o, c *parser.Delimiter) bool { return o.Char == c.Char }
func (strikeParser) OnMatch(int) ast.Node                      { return extast.NewStrikethrough() }
func (*strikeParser) Trigger() []byte                          { return []byte{'~'} }
func (sp *strikeParser) Parse(_ ast.Node, block text.Reader, pc parser.Context) ast.Node {
	before := block.PrecendingCharacter()
	line, seg := block.PeekLine()
	node := parser.ScanDelimiter(line, before, 2, *sp)
	if node == nil || node.OriginalLength > 2 || before == '~' {
		return nil
	}
	node.Segment = seg.WithStop(seg.Start + node.OriginalLength)
	block.Advance(node.OriginalLength)
	pc.PushDelimiter(node)
	return node
}

func Render(source, siteURL string, short map[string]string) (string, Stats, error) {
	s := &site{siteURL: siteURL, short: short}
	md := goldmark.New(
		goldmark.WithExtensions(extension.Table),
		goldmark.WithParserOptions(parser.WithASTTransformers(util.Prioritized(s, 100)), parser.WithInlineParsers(util.Prioritized(&strikeParser{}, 500))),
		goldmark.WithRendererOptions(html.WithHardWraps(), renderer.WithNodeRenderers(util.Prioritized(&siteRenderer{s}, 50))),
	)
	var out bytes.Buffer
	err := md.Convert([]byte(source), &out)
	return out.String(), s.stats, err
}

func PlainHTML(renderedHTML string) string {
	var lines []string
	for _, l := range strings.Split(htmlpkg.UnescapeString(tagRegex.ReplaceAllString(renderedHTML, " ")), "\n") {
		if t := strings.TrimSpace(l); t != "" {
			lines = append(lines, t)
		}
	}
	return strings.Join(lines, "\n")
}

func WordCount(plainText string) int {
	return len(cjkRegex.FindAllString(plainText, -1)) + len(latinRegex.FindAllString(plainText, -1))
}

func ReadingMinutes(words, images, videos int) int {
	return int(math.Max(1, math.Ceil((float64(words)/400.0*60.0+float64(images)*10.0+float64(videos)*60.0)/60.0)))
}

func AnchorHeadings(htmlContent string) (string, []Heading) {
	var headings []Heading
	res := headingRegex.ReplaceAllStringFunc(htmlContent, func(m string) string {
		sub := headingRegex.FindStringSubmatch(m)
		if len(sub) < 5 || !strings.EqualFold(sub[1], sub[4]) {
			return m
		}
		tag, anchor := strings.ToLower(sub[1]), fmt.Sprintf("h-%d", len(headings)+1)
		lvl := 2
		if tag == "h3" {
			lvl = 3
		}
		headings = append(headings, Heading{Level: lvl, Anchor: anchor, Text: strings.TrimSpace(tagRegex.ReplaceAllString(sub[3], ""))})
		return fmt.Sprintf(`<%s id="%s"%s>%s</%s>`, tag, anchor, idAttrRegex.ReplaceAllString(sub[2], ""), sub[3], tag)
	})
	return res, headings
}

func Facts(bodyMD, siteURL string, short map[string]string) (string, string, int, int, []Heading, error) {
	rawHTML, stats, err := Render(bodyMD, siteURL, short)
	if err != nil {
		return "", "", 0, 0, nil, err
	}
	anchored, hdgs := AnchorHeadings(rawHTML)
	pl := PlainHTML(anchored)
	w := WordCount(pl)
	return anchored, pl, w, ReadingMinutes(w, stats.Images, stats.Videos), hdgs, nil
}
