package content

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
)

func homeFixture(t *testing.T) (*db.DB, *Service, *app.Ctx) {
	t.Helper()
	d, svc := newsFixture(t)
	projectionExec(t, d, `UPDATE site_settings SET founded_on='2020-02-29',qq_group_url='https://qm.qq.com/test',hero_image_id=20 WHERE id=1;
 UPDATE users SET email_verified_at=NULL WHERE id=2;
 INSERT INTO users (id,email,email_norm,nickname,password_hash,is_active,email_verified_at,agreed_terms_at,agreed_cross_border_at,created_at,updated_at) VALUES
 (3,'closed@test.example','closed@test.example','停用','h',0,'2026-10-10','2026-10-10','2026-10-10','2026-10-10','2026-10-10');
 INSERT INTO home_pins VALUES (101,0),(109,1),(104,2),(105,3);
 UPDATE pages SET first_published_at='2026-10-10T09:00:00Z' WHERE id=104;
 INSERT INTO individual_signups (tournament_id,user_id,role_tank,created_at,updated_at) VALUES (2,1,1,'2026-10-10','2026-10-10');`)
	ctx := &app.Ctx{Context: context.Background(), Clock: clock.Fixed(time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC))}
	return d, svc, ctx
}

func TestHomeProjectionAndAgenda(t *testing.T) {
	_, svc, ctx := homeFixture(t)
	out, err := svc.HomePage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if out.Stats.MemberCount != 1 || out.Stats.HeroImageID == nil || *out.Stats.HeroImageID != 20 || out.Stats.QQGroupURL != "https://qm.qq.com/test" {
		t.Fatalf("stats=%+v", out.Stats)
	}
	if len(out.News) != 4 || out.News[0].ID != 101 || !out.News[0].Pinned || out.News[1].ID != 109 || out.News[2].ID != 112 || out.News[3].ID != 108 {
		t.Fatalf("news=%+v", out.News)
	}
	if len(out.Notices) != 3 || out.Notices[0].ID != 112 || out.Notices[1].ID != 101 || out.Notices[2].ID != 113 {
		t.Fatalf("notices=%+v", out.Notices)
	}
	if out.FeatureTournament == nil || out.FeatureTournament.ID != 2 || out.FeatureTournament.Phase != "open" || out.FeatureTournament.SignupCount != 1 {
		t.Fatalf("feature=%+v", out.FeatureTournament)
	}
	if out.Agenda == nil || len(out.Agenda) != 0 {
		t.Fatal("visitor has agenda")
	}
	ctx.Viewer = &app.Viewer{ID: 1}
	out, err = svc.HomePage(ctx)
	if err != nil || len(out.Agenda) != 1 || out.Agenda[0].URL != "/tournaments/2/" {
		t.Fatalf("agenda=%+v err=%v", out.Agenda, err)
	}
	ctx.Viewer.Disabled = true
	out, err = svc.HomePage(ctx)
	if err != nil || len(out.Agenda) != 0 {
		t.Fatal("disabled viewer has agenda")
	}

	reg := &api.Registry{}
	NewModule(svc).Routes(reg)
	rec := httptest.NewRecorder()
	reg.Handler(func(*http.Request) *app.Viewer { return nil }).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/page/home", nil))
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"news", "notices", "agenda"} {
		if _, ok := raw[key].([]any); !ok {
			t.Fatalf("%s=%v", key, raw[key])
		}
	}
}

func TestHomeFeatureChoiceAndLimits(t *testing.T) {
	d, svc, ctx := homeFixture(t)
	projectionExec(t, d, `UPDATE tournaments SET registration_closes_at='2026-10-20T00:00:00Z',starts_at='2026-10-25T00:00:00Z' WHERE id=2;
 INSERT INTO tournaments (id,title,status,registration_mode,starts_at,registration_opens_at,registration_closes_at,created_at,updated_at) VALUES
 (3,'最先截止','published','individual','2026-10-26T00:00:00Z','2026-10-01T00:00:00Z','2026-10-15T00:00:00Z','2026-10-10','2026-10-10'),
 (4,'即将开始','published','individual','2026-10-13T00:00:00Z','2026-10-12T00:00:00Z','2026-10-13T00:00:00Z','2026-10-10','2026-10-10'),
 (5,'最近结束','finished','individual','2026-10-09T00:00:00Z','2026-10-01T00:00:00Z','2026-10-05T00:00:00Z','2026-10-10','2026-10-10');`)
	out, err := svc.HomePage(ctx)
	if err != nil || out.FeatureTournament == nil || out.FeatureTournament.ID != 3 || out.FeatureTournament.Phase != "open" {
		t.Fatalf("feature=%+v err=%v", out, err)
	}
	for i := 0; i < 7; i++ {
		projectionExec(t, d, `INSERT INTO pages (id,kind,slug,title,live,parent_id,first_published_at,created_at,updated_at) VALUES (?,'article',?,?,1,900,?,'2026-10-10','2026-10-10'); INSERT INTO articles (page_id,category_id,author_id) VALUES (?,2,1)`, 200+i, fmt.Sprintf("notice-%d", i), fmt.Sprintf("notice %d", i), fmt.Sprintf("2090-10-%02dT00:00:00Z", i+1), 200+i)
	}
	out, err = svc.HomePage(ctx)
	if err != nil || len(out.Notices) != 5 || len(out.News) != 4 {
		t.Fatalf("limits=%+v err=%v", out, err)
	}
}
