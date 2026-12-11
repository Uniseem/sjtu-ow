package apigen

import (
	"strings"
	"testing"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
)

type node struct {
	ID       int64  `json:"id"`
	Children []node `json:"children"`
}

func TestRenderTSNavAndMarkdown(t *testing.T) {
	reg := &api.Registry{}
	api.Get(reg, "/api/tree/{id}", api.Public, func(_ *app.Ctx, _ struct {
		ID api.ID `path:"id"`
		Q  string `query:"q"`
	}) (node, error) {
		return node{}, nil
	}, api.Nav("content", "tree"))
	idx, nav := Render(reg)
	if !strings.Contains(idx, "export function getApiTreeId") || !strings.Contains(idx, "ApiApigenNode_") || !strings.Contains(nav, `section: "content"`) {
		t.Fatalf("idx=%s\nnav=%s", idx, nav)
	}
	md := RenderMarkdown(reg)
	if !strings.Contains(md, "`/api/tree/{id}`") {
		t.Fatalf("md=%s", md)
	}
}
