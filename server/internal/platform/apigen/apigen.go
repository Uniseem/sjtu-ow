package apigen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
)

const (
	header  = "// 由 sjtuow apigen 生成。不要手改。\n\n"
	imports = "import type { CallExtras, Requester } from \"../client.ts\"\n\n"
)

var rawMessage = reflect.TypeOf(json.RawMessage{})

func sortedRoutes(reg *api.Registry) []*api.Route {
	routes := append([]*api.Route(nil), reg.Routes()...)
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Method != routes[j].Method {
			return routes[i].Method < routes[j].Method
		}
		return routes[i].Pattern < routes[j].Pattern
	})
	return routes
}

func Write(dir string, reg *api.Registry) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	index, nav := Render(reg)
	if err := os.WriteFile(filepath.Join(dir, "index.ts"), []byte(index), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "nav.ts"), []byte(nav), 0o644)
}

func Render(reg *api.Registry) (index, nav string) {
	routes := sortedRoutes(reg)
	var b strings.Builder
	b.WriteString(header + imports)
	var types []reflect.Type
	for _, rt := range routes {
		types = append(types, rt.InType, rt.OutType)
	}
	names := recursiveStructs(types)
	ordered := make([]reflect.Type, 0, len(names))
	for t := range names {
		ordered = append(ordered, t)
	}
	sort.Slice(ordered, func(i, j int) bool { return names[ordered[i]] < names[ordered[j]] })
	for _, t := range ordered {
		writeInterface(&b, names[t], structFields(t, map[reflect.Type]bool{}, names))
	}
	var navItems []string
	for _, rt := range routes {
		name := funcName(rt.Method, rt.Pattern)
		typeName := export(name)
		inName, qName, outName := "", "", typeName+"Out"
		if hasJSON(rt.InType) {
			inName = typeName + "In"
			writeInterface(&b, inName, bodyFields(rt.InType, names))
		}
		if q := queryFields(rt.InType); q != "" {
			qName = typeName + "Query"
			writeInterface(&b, qName, q)
		}
		if rt.OutType != nil && deref(rt.OutType).Kind() == reflect.Struct && !isTime(deref(rt.OutType)) {
			writeInterface(&b, outName, structFields(deref(rt.OutType), map[reflect.Type]bool{}, names))
		} else {
			fmt.Fprintf(&b, "export type %s = %s\n\n", outName, tsType(rt.OutType, map[reflect.Type]bool{}, names))
		}
		writeFunc(&b, name, inName, qName, outName, rt)
		if sec, tab, ok := strings.Cut(rt.Nav, "/"); ok && sec != "" && tab != "" {
			navItems = append(navItems, fmt.Sprintf("  { section: %q, tab: %q, method: %q, path: %q },", sec, tab, rt.Method, rt.Pattern))
		}
	}
	navFile := header + "export const nav: { section: string; tab: string; method: string; path: string }[] = [\n" + strings.Join(navItems, "\n")
	if len(navItems) > 0 {
		navFile += "\n"
	}
	return b.String(), navFile + "]\n"
}

func writeInterface(b *strings.Builder, name, body string) {
	b.WriteString("export interface " + name + " {\n" + body + "}\n\n")
}

func writeFunc(b *strings.Builder, name, inName, qName, outName string, rt *api.Route) {
	params, parts := []string{"r: Requester"}, []string{}
	var keys []string
	if rt.InType != nil && deref(rt.InType).Kind() == reflect.Struct {
		t := deref(rt.InType)
		for i := range t.NumField() {
			if p, ok := t.Field(i).Tag.Lookup("path"); ok {
				keys = append(keys, p)
				params = append(params, p+": string | number")
			}
		}
	}
	if len(keys) > 0 {
		parts = append(parts, "params: { "+strings.Join(keys, ", ")+" }")
	}
	if inName != "" {
		params, parts = append(params, "body: "+inName), append(parts, "body")
	}
	if qName != "" {
		params, parts = append(params, "query: "+qName+" = {}"), append(parts, "query: { ...query }")
	}
	params = append(params, "extras: CallExtras = {}")
	parts = append([]string{"...extras"}, parts...)
	fmt.Fprintf(b, "export function %s(%s): Promise<%s> {\n  return r<%s>(%q, %q, { %s })\n}\n\n",
		name, strings.Join(params, ", "), outName, outName, rt.Method, rt.Pattern, strings.Join(parts, ", "))
}

func bodyFields(t reflect.Type, named map[reflect.Type]string) string {
	t = deref(t)
	var b strings.Builder
	for i := range t.NumField() {
		f := t.Field(i)
		if f.PkgPath != "" || isPath(f) || isQuery(f) {
			continue
		}
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		fmt.Fprintf(&b, "  %s%s: %s;\n", name, optional(opts), tsType(f.Type, map[reflect.Type]bool{}, named))
	}
	return b.String()
}

func queryFields(t reflect.Type) string {
	if t == nil || deref(t).Kind() != reflect.Struct {
		return ""
	}
	t = deref(t)
	var b strings.Builder
	for i := range t.NumField() {
		f := t.Field(i)
		key, ok := f.Tag.Lookup("query")
		if !ok || f.PkgPath != "" {
			continue
		}
		ts := "string"
		switch deref(f.Type).Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			ts = "number"
		case reflect.Bool:
			ts = "boolean"
		}
		fmt.Fprintf(&b, "  %s?: %s;\n", key, ts)
	}
	return b.String()
}

func structFields(t reflect.Type, visited map[reflect.Type]bool, named map[reflect.Type]string) string {
	cp := make(map[reflect.Type]bool, len(visited)+1)
	for k, v := range visited {
		cp[k] = v
	}
	cp[t] = true
	var b strings.Builder
	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" || isPath(f) || isQuery(f) {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if name == "" && f.Anonymous && deref(f.Type).Kind() == reflect.Struct && !isTime(deref(f.Type)) {
			b.WriteString(structFields(deref(f.Type), cp, named))
			continue
		}
		if f.PkgPath != "" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		fmt.Fprintf(&b, "  %s%s: %s;\n", name, optional(opts), tsType(f.Type, cp, named))
	}
	return b.String()
}

func tsType(t reflect.Type, visited map[reflect.Type]bool, named map[reflect.Type]string) string {
	if t == nil {
		return "unknown"
	}
	nullable := t.Kind() == reflect.Pointer
	t = deref(t)
	out := "unknown"
	switch t.Kind() {
	case reflect.String:
		out = "string"
	case reflect.Bool:
		out = "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		out = "number"
	case reflect.Slice, reflect.Array:
		switch {
		case t == rawMessage:
			out = "unknown"
		case t.Elem().Kind() == reflect.Uint8:
			out = "string"
		default:
			elem := tsType(t.Elem(), visited, named)
			if strings.Contains(elem, " | ") {
				elem = "(" + elem + ")"
			}
			out = elem + "[]"
		}
	case reflect.Map:
		out = "Record<" + tsType(t.Key(), visited, named) + ", " + tsType(t.Elem(), visited, named) + ">"
	case reflect.Struct:
		switch {
		case isTime(t):
			out = "string"
		case named[t] != "":
			out = named[t]
		case visited[t]:
			out = "unknown"
		default:
			if body := structFields(t, visited, named); body == "" {
				out = "Record<string, never>"
			} else {
				out = "{ " + strings.ReplaceAll(strings.TrimRight(body, "\n"), "\n", " ") + " }"
			}
		}
	}
	if nullable {
		return out + " | null"
	}
	return out
}

func recursiveStructs(types []reflect.Type) map[reflect.Type]string {
	names, seen, active, stack := map[reflect.Type]string{}, map[reflect.Type]bool{}, map[reflect.Type]int{}, []reflect.Type{}
	var walk func(reflect.Type)
	walk = func(t reflect.Type) {
		if t == nil {
			return
		}
		t = deref(t)
		if at, ok := active[t]; ok {
			for _, it := range stack[at:] {
				if it.Kind() == reflect.Struct && it.Name() != "" && !isTime(it) {
					sum := sha256.Sum256([]byte(it.PkgPath()))
					names[it] = fmt.Sprintf("Api%s%s_%x", export(path.Base(it.PkgPath())), export(it.Name()), sum[:3])
				}
			}
			return
		}
		if seen[t] || isTime(t) {
			return
		}
		seen[t], active[t], stack = true, len(stack), append(stack, t)
		switch t.Kind() {
		case reflect.Struct:
			for i := range t.NumField() {
				if f := t.Field(i); f.PkgPath == "" && f.Tag.Get("json") != "-" && !isPath(f) && !isQuery(f) {
					walk(f.Type)
				}
			}
		case reflect.Slice, reflect.Array:
			walk(t.Elem())
		case reflect.Map:
			walk(t.Key())
			walk(t.Elem())
		}
		stack = stack[:len(stack)-1]
		delete(active, t)
	}
	for _, t := range types {
		walk(t)
	}
	return names
}

func hasJSON(t reflect.Type) bool {
	if t == nil || deref(t).Kind() != reflect.Struct {
		return false
	}
	t = deref(t)
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name != "" && name != "-" && !isPath(f) && !isQuery(f) {
			return true
		}
	}
	return false
}

func isPath(f reflect.StructField) bool  { _, ok := f.Tag.Lookup("path"); return ok }
func isQuery(f reflect.StructField) bool { _, ok := f.Tag.Lookup("query"); return ok }
func isTime(t reflect.Type) bool         { return t == reflect.TypeOf(time.Time{}) }
func optional(opts string) string {
	if strings.Contains(opts, "omitempty") {
		return "?"
	}
	return ""
}
func deref(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}
func funcName(method, pattern string) string {
	parts := []string{strings.ToLower(method)}
	for _, seg := range strings.Split(pattern, "/") {
		if seg = strings.Trim(seg, "{}"); seg != "" {
			parts = append(parts, export(seg))
		}
	}
	return strings.Join(parts, "")
}
func export(s string) string {
	parts := strings.Split(s, "-")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}

func WriteMarkdown(filePath string, reg *api.Registry) error {
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filePath, []byte(RenderMarkdown(reg)), 0o644)
}

func RenderMarkdown(reg *api.Registry) string {
	routes := sortedRoutes(reg)
	pub, mem, admin := 0, 0, 0
	for _, rt := range routes {
		d := rt.Gate.Describe()
		switch {
		case strings.HasPrefix(d, "Public"):
			pub++
		case strings.HasPrefix(d, "Superuser"), strings.HasPrefix(d, "Cap"):
			admin++
		default:
			mem++
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "# SJTU-OW 接口注册表与权限全景手册\n\n> **注意**：本文档由 `sjtuow apigen` 从 Go 服务端注册表自动生成，单向派生，保证代码实现与架构文档 100%% 同步。**严禁手动编辑**。\n\n## 1. 架构概览与指标\n\n- **注册接口总数**：%d 个\n- **公开访问接口 (Public)**：%d 个\n- **登录会员接口 (Member / Verified / Feature)**：%d 个\n- **干部管理接口 (Cap / Superuser)**：%d 个\n- **限流保护**：全量写接口均显式声明 `ratelimit.Decl` 集中限流规则，杜绝内联魔法数字；\n- **查询预算**：关键列表接口显式声明 `api.Budget(n)` 查询上限，防范 N+1 慢查询。\n\n## 2. 全量接口清单与准入门禁\n\n| 方法 | 路径 | 准入门禁 (Gate) | 限流规则 (Rate Limits) | 查询预算 | 后台分类/标签 |\n|---|---|---|---|---|---|\n",
		len(routes), pub, mem, admin)
	for _, rt := range routes {
		var lims []string
		if len(rt.Limits) > 0 {
			for _, l := range rt.Limits {
				lims = append(lims, fmt.Sprintf("%s (%d/%s)", l.Name, l.N, l.Window))
			}
		} else if rt.NoLimitStr != "" {
			lims = append(lims, fmt.Sprintf("不限流 (%s)", rt.NoLimitStr))
		} else {
			lims = append(lims, "默认")
		}
		bud, nav := "-", "-"
		if rt.Budget > 0 {
			bud = fmt.Sprintf("≤ %d 次", rt.Budget)
		}
		if rt.Nav != "" {
			nav = rt.Nav
		}
		fmt.Fprintf(&sb, "| `%s` | `%s` | %s | %s | %s | %s |\n", rt.Method, rt.Pattern, rt.Gate.Describe(), strings.Join(lims, "<br>"), bud, nav)
	}
	sb.WriteString("\n## 3. 干部角色能力对照表 (Who Can Do What)\n\n依据系统设计，后台功能实行细粒度能力权限控制，超级管理员与具备特定能力的角色可进入对应后台标签：\n\n| 干部角色 | 对应后台能力 (Capabilities) | 负责后台大类/标签 |\n|---|---|---|\n| **超级管理员 (Superuser)** | 全量所有能力 (`*`) | 全站后台所有分类与所有页面 |\n| **活动管理员 (Activity Admin)** | `tournaments.manage`<br>`contacts.view` | 活动（活动发布与编辑、个人报名名单、报名者联系方式、活动通知） |\n| **内容编辑 (Content Editor)** | `articles.edit_any`<br>`articles.publish_own`<br>`site_pages.manage`<br>`member_groups.manage` | 内容与成员分组（文章与页面、首页置顶、分类、媒体库、成员分组、内容审核） |\n| **普通会员 (Member)** | 基础身份权限 | 个人中心资料、个人报名活动、文章评论、投稿、头像上传 |\n| **访客 (Visitor)** | 公开访问 | 首页、公开新闻阅读、活动公开展示、校队展示、成员墙浏览 |\n")
	return sb.String()
}
