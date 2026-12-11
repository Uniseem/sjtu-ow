package markdown

import (
	"strings"
	"testing"
)

func TestMarkdownFactsSecurityAndEmbeds(t *testing.T) {
	md := "# 一级\n### 三级\n<script>alert(1)</script>\n\n~~删~~ https://ow.sjtu.edu.cn\n\n![图](/media/a.webp)\n\nhttps://www.bilibili.com/video/BV1xx411c7mD\n\n> 引用\n> ——出处\n"
	html, plain, words, mins, hdgs, err := Facts(md, "https://ow.sjtu.edu.cn", nil)
	if err != nil || strings.Contains(html, "<script>") || !strings.Contains(html, "<s>删</s>") || !strings.Contains(html, "<figure><img") || !strings.Contains(html, "player.bilibili.com") || !strings.Contains(html, "<footer>——出处</footer>") || len(hdgs) != 2 || words == 0 || mins < 1 || plain == "" {
		t.Fatalf("html=%s\nhdgs=%+v words=%d mins=%d err=%v", html, hdgs, words, mins, err)
	}
}
