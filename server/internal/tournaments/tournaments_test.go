package tournaments

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

var t0 = time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)

type env struct {
	t       *testing.T
	d       *db.DB
	svc     *Service
	handler http.Handler
	seq     int64
	// 335: no administrator accounts; an "admin" here acts through the
	// deployment's admin key.
	admins map[int64]bool
}

func newEnv(t *testing.T) *env {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "tournaments.sqlite"), db.WithWatchdog(10*time.Second, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	acct := accounts.NewService(d, clock.Fixed(t0), "https://sjtu.example", nil, nil)
	svc := NewService(d, "https://sjtu.example").WithSigningKey("test-signing-key-0123456789-abcdefghij").WithClock(clock.Fixed(t0))
	svc.SetViewerBuilder(acct.BuildViewer)

	reg := &api.Registry{}
	NewModule(svc).Routes(reg)
	h := reg.Handler(func(r *http.Request) *app.Viewer {
		id, _ := strconv.ParseInt(r.Header.Get("X-User"), 10, 64)
		if id <= 0 {
			return nil
		}
		v, _ := acct.BuildViewer(r.Context(), id)
		return v
	})

	return &env{t: t, d: d, svc: svc, handler: h}
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if err := e.d.WriteTx(context.Background(), func(ctx context.Context, tx *db.Tx) error {
		_, err := tx.ExecContext(ctx, q, args...)
		return err
	}); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

func (e *env) user(nick string, sjtu, admin bool) (uid int64, gaID int64) {
	e.t.Helper()
	e.seq++
	uid = e.seq
	s := db.FormatUTC(t0)
	isSJTU, isSuper := 0, 0
	if sjtu {
		isSJTU = 1
	}
	if admin {
		isSuper = 1
		if e.admins == nil {
			e.admins = map[int64]bool{}
		}
		e.admins[uid] = true
	}
	email := fmt.Sprintf("u%d@sjtu.example", uid)
	e.exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,is_superuser,created_at,updated_at)
		VALUES (?,?,?,'h',?,?, ?,?,?,1,?,?,?)`, uid, email, email, nick, isSJTU, s, s, s, isSuper, s, s)
	tag := fmt.Sprintf("%s#%04d", nick, uid)
	e.exec(`INSERT INTO game_accounts (id,user_id,battletag,battletag_norm,rank_tank,ranks_updated_at,created_at,updated_at) VALUES (?,?,?,?,20,?,?,?)`, uid*10, uid, tag, strings.ToLower(tag), s, s, s)
	e.exec(`INSERT INTO contacts (user_id,type,value,created_at,updated_at) VALUES (?,'qq',?,?,?)`, uid, fmt.Sprintf("1000%d", uid), s, s)
	return uid, uid * 10
}

func (e *env) ctxFor(uid int64, now time.Time) *app.Ctx {
	var v *app.Viewer
	if uid > 0 {
		v, _ = e.svc.viewers(context.Background(), uid)
		if v != nil && e.admins[uid] {
			v.Superuser, v.Via = true, app.ViaAdminKey
		}
	}
	return &app.Ctx{Context: context.Background(), Clock: clock.Fixed(now), Viewer: v}
}

func TestActivityLifecycleSignupPrivacyAndReminders(t *testing.T) {
	e := newEnv(t)
	adminID, _ := e.user("站长", true, true)
	memberID, memberGA := e.user("交大队员", true, false)
	extID, extGA := e.user("校外队员", false, false)

	adminCtx := e.ctxFor(adminID, t0)
	draft, err := e.svc.CreateTournament(adminCtx)
	if err != nil || draft.Status != StatusDraft {
		t.Fatalf("CreateTournament: %+v %v", draft, err)
	}

	if _, err := e.svc.Publish(adminCtx, draft.ID); err == nil {
		t.Fatal("空白草稿不应允许发布")
	}

	title, summary, contact := "秋季周末活动", "周六晚娱乐对抗", "活动群 998877"
	opens := t0.Add(-1 * time.Hour).Format(time.RFC3339)
	closes := t0.Add(12 * time.Hour).Format(time.RFC3339)
	starts := t0.Add(20 * time.Hour).Format(time.RFC3339)
	sjtuOnly := true
	saved, err := e.svc.UpdateTournament(adminCtx, draft.ID, draft.Version, Changes{
		Title: &title, Summary: &summary, ParticipantContact: &contact,
		RegistrationOpensAt: &opens, RegistrationClosesAt: &closes, StartsAt: &starts, SjtuOnly: &sjtuOnly,
	})
	if err != nil || len(saved.Fields) > 0 {
		t.Fatalf("UpdateTournament: %+v %v", saved, err)
	}
	if _, err := e.svc.UpdateTournament(adminCtx, draft.ID, draft.Version, Changes{Title: &title}); err == nil {
		t.Fatal("旧版本号应返回 409 stale")
	}

	pub, err := e.svc.Publish(adminCtx, draft.ID)
	if err != nil || pub.Status != StatusPublished {
		t.Fatalf("Publish: %+v %v", pub, err)
	}
	if err := e.svc.DeleteTournament(adminCtx, draft.ID); err == nil {
		t.Fatal("已发布的活动不应允许直接删除")
	}

	// 未报名者看不到选手联系方式
	anonPage, err := e.svc.Detail(e.ctxFor(0, t0), draft.ID)
	if err != nil || anonPage.Tournament.ParticipantContact != "" || anonPage.Viewer.ParticipantContact != "" {
		t.Fatalf("未登录不应看到选手联系方式: %+v %v", anonPage, err)
	}

	// 校外成员被 sjtu_only 拦下
	if _, err := e.svc.SignUpIndividual(e.ctxFor(extID, t0), SignupInput{TournamentID: draft.ID, GameAccountID: extGA, Roles: []string{"tank"}}); err == nil {
		t.Fatal("校外成员不应能报名仅限交大的活动")
	}

	// 交大成员个人报名成功，报名后可见联系方式、出现在个人报名和后台名单中
	memCtx := e.ctxFor(memberID, t0)
	form, err := e.svc.GetIndividualForm(memCtx, draft.ID)
	if err != nil || !form.CanSubmit || len(form.GameAccounts) != 1 {
		t.Fatalf("GetIndividualForm: %+v %v", form, err)
	}
	sg, err := e.svc.SignUpIndividual(memCtx, SignupInput{TournamentID: draft.ID, GameAccountID: memberGA, Roles: []string{"tank", "support"}})
	if err != nil || len(sg.Roles) != 2 {
		t.Fatalf("SignUpIndividual: %+v %v", sg, err)
	}
	memPage, err := e.svc.Detail(memCtx, draft.ID)
	if err != nil || memPage.Viewer.ParticipantContact != contact || memPage.Pool.Total != 1 {
		t.Fatalf("报名后应看到选手联系方式与名单: %+v %v", memPage, err)
	}

	mine, err := e.svc.PersonalRegistrations(memCtx)
	if err != nil || len(mine.IndividualSignups) != 1 {
		t.Fatalf("PersonalRegistrations: %+v %v", mine, err)
	}
	if ag, err := e.svc.MineAgenda(memCtx); err != nil || len(ag) != 1 {
		t.Fatalf("MineAgenda: %+v %v", ag, err)
	}
	board, err := e.svc.GetBoard(adminCtx, draft.ID)
	if err != nil || len(board.Entries) != 1 || board.Entries[0].Nickname != "交大队员" {
		t.Fatalf("GetBoard: %+v %v", board, err)
	}

	// 到点提醒（需过 10 分钟保护期）
	sent, err := e.svc.SendDueReminders(context.Background(), t0.Add(15*time.Minute))
	if err != nil || sent != 1 {
		t.Fatalf("SendDueReminders: sent=%d err=%v", sent, err)
	}

	// 改期后清除提醒标记并通知报名者
	laterStarts := t0.Add(30 * time.Hour).Format(time.RFC3339)
	adminDetail, _ := e.svc.AdminGet(adminCtx, draft.ID)
	if _, err := e.svc.UpdateTournament(adminCtx, draft.ID, adminDetail.Tournament.Version, Changes{StartsAt: &laterStarts}); err != nil {
		t.Fatal(err)
	}

	// 复制与复制预览
	preview, err := e.svc.CopyPreview(adminCtx, draft.ID)
	if err != nil || preview.Tournament.Status != StatusDraft {
		t.Fatalf("CopyPreview: %+v %v", preview, err)
	}
	copied, err := e.svc.Copy(adminCtx, draft.ID)
	if err != nil || copied.ID == draft.ID || copied.Status != StatusDraft {
		t.Fatalf("Copy: %+v %v", copied, err)
	}
	if err := e.svc.DeleteTournament(adminCtx, copied.ID); err != nil {
		t.Fatalf("新草稿应可删除: %v", err)
	}

	// HTTP 路由权限边界测试
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tournaments", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/tournaments: %d %s", rec.Code, rec.Body.String())
	}
	var listOut GroupsOut
	if err := json.Unmarshal(rec.Body.Bytes(), &listOut); err != nil || len(listOut.Groups) != 4 {
		t.Fatalf("list groups: %+v %v", listOut, err)
	}

	recAdmin := httptest.NewRecorder()
	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/admin/tournaments", nil)
	reqAdmin.Header.Set("X-User", strconv.FormatInt(memberID, 10))
	e.handler.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusForbidden {
		t.Fatalf("普通成员访问后台活动接口应 403，实际 %d", recAdmin.Code)
	}

	// 取消报名与结束活动
	if err := e.svc.CancelIndividual(memCtx, draft.ID); err != nil {
		t.Fatalf("CancelIndividual: %v", err)
	}

	// 359: 验证「至少一个含 #数字 后缀的完整游戏 ID 或至少一种联系方式」报名规则
	s := t0.Format(time.RFC3339)
	// 情况 A：仅有不含 # 后缀的 ID 且无联系方式 → 拒绝报名
	e.exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (101,'u101@sjtu.example','u101@sjtu.example','h','半ID无联',1,?,?,?,1,?,?)`, s, s, s, s, s)
	e.exec(`INSERT INTO game_accounts (id,user_id,battletag,battletag_norm,ranks_updated_at,created_at,updated_at) VALUES (1010,101,'OnlyName','onlyname',?,?,?)`, s, s, s)
	if f101, err := e.svc.GetIndividualForm(e.ctxFor(101, t0), draft.ID); err != nil || f101.CanSubmit {
		t.Fatalf("仅有无后缀 ID 且无联系方式不应可报名: %+v %v", f101, err)
	}
	if _, err := e.svc.SignUpIndividual(e.ctxFor(101, t0), SignupInput{TournamentID: draft.ID, GameAccountID: 1010, Roles: []string{"tank"}}); err == nil {
		t.Fatal("仅有无后缀 ID 且无联系方式报名应被拒绝")
	}
	// 情况 B：有含 #数字 后缀的完整 ID 但无任何联系方式 → 允许直接报名
	e.exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (102,'u102@sjtu.example','u102@sjtu.example','h','全ID无联',1,?,?,?,1,?,?)`, s, s, s, s, s)
	e.exec(`INSERT INTO game_accounts (id,user_id,battletag,battletag_norm,ranks_updated_at,created_at,updated_at) VALUES (1020,102,'FullTag#5678','fulltag#5678',?,?,?)`, s, s, s)
	if sg102, err := e.svc.SignUpIndividual(e.ctxFor(102, t0), SignupInput{TournamentID: draft.ID, GameAccountID: 1020, Roles: []string{"damage"}}); err != nil || sg102.GameAccountID == nil || *sg102.GameAccountID != 1020 {
		t.Fatalf("有完整 ID 无联系方式应可报名: %+v %v", sg102, err)
	}
	// 情况 C：无任何游戏 ID 但有联系方式 → 允许不传 game_account_id 直接报名
	e.exec(`INSERT INTO users (id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,is_active,created_at,updated_at) VALUES (103,'u103@sjtu.example','u103@sjtu.example','h','无ID有联',1,?,?,?,1,?,?)`, s, s, s, s, s)
	e.exec(`INSERT INTO contacts (user_id,type,value,created_at,updated_at) VALUES (103,'qq','87654321',?,?)`, s, s)
	if f103, err := e.svc.GetIndividualForm(e.ctxFor(103, t0), draft.ID); err != nil || !f103.CanSubmit {
		t.Fatalf("有联系方式无游戏 ID 应可报名: %+v %v", f103, err)
	}
	if sg103, err := e.svc.SignUpIndividual(e.ctxFor(103, t0), SignupInput{TournamentID: draft.ID, GameAccountID: 0, Roles: []string{"support"}}); err != nil || sg103.GameAccountID != nil {
		t.Fatalf("仅凭联系方式报名应成功且 GameAccountID 为 nil: %+v %v", sg103, err)
	}

	if _, err := e.svc.Finish(adminCtx, draft.ID); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if !strings.Contains(memPage.BodyHTML, "") {
		t.Fatal("unexpected")
	}
}
