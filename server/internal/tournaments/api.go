package tournaments

import (
	"context"
	"strings"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/notify"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
)

type Module struct{ svc *Service }

func NewModule(svc *Service) *Module { return &Module{svc: svc} }

type OkOut struct {
	Result string `json:"result"`
}
type IDIn struct {
	ID api.ID `path:"id"`
}
type GroupsOut struct {
	BannerImageID *int64  `json:"banner_image_id"`
	Groups        []Group `json:"groups"`
}
type SignupIn struct {
	ID            api.ID   `path:"id"`
	GameAccountID int64    `json:"game_account_id"`
	Roles         []string `json:"roles"`
}
type SignupOut struct {
	Signup *SignupView `json:"signup"`
}
type MineOut struct {
	IndividualSignups []PersonalIndividualSignup `json:"individual_signups"`
	Calendar          *CalendarAddress           `json:"calendar,omitempty"`
}
type PatchIn struct {
	ID          api.ID  `path:"id"`
	BaseVersion int64   `json:"base_version"`
	Changes     Changes `json:"changes"`
}
type TournamentOut struct {
	Tournament *Tournament `json:"tournament"`
}
type AdminListOut struct {
	Tournaments []AdminRow `json:"tournaments"`
}
type ReasonIn struct {
	ID     api.ID `path:"id"`
	Reason string `json:"reason"`
}
type NoteIn struct {
	ID   api.ID `path:"id"`
	Note string `json:"note"`
}
type NotifyOut struct {
	Recipients int `json:"recipients"`
}
type EditorDefaults struct {
	Values EditValues `json:"values"`
}
type PublishNoticeIn struct {
	ID             api.ID `path:"id"`
	Announce       bool   `json:"announce"`
	PreviewVersion string `json:"preview_version"`
}
type PublishNoticeOut struct {
	Tournament *Tournament    `json:"tournament"`
	Notice     *notify.Result `json:"notice,omitempty"`
}

func (m *Module) Routes(r *api.Registry) {
	reg := api.Feature(accounts.FeatureTournamentRegister)
	api.Get(r, "/api/tournaments", api.Public, func(ctx *app.Ctx, _ struct{}) (GroupsOut, error) {
		g, err := m.svc.List(ctx.Context, ctx.Now().UTC())
		if err != nil {
			return GroupsOut{}, err
		}
		banner, err := media.Banner(ctx.Context, m.svc.d.ReadPool(), "tournaments")
		return GroupsOut{Groups: g, BannerImageID: banner}, err
	})
	api.Get(r, "/api/tournaments/{id}", api.Public, func(ctx *app.Ctx, in IDIn) (*Page, error) { return m.svc.Detail(ctx, int64(in.ID)) })
	api.Get(r, "/api/tournaments/{id}/signup", api.Member, func(ctx *app.Ctx, in IDIn) (*IndividualForm, error) {
		return m.svc.GetIndividualForm(ctx, int64(in.ID))
	})
	api.Post(r, "/api/tournaments/{id}/signup", reg, func(ctx *app.Ctx, in SignupIn) (SignupOut, error) {
		s, err := m.svc.SignUpIndividual(ctx, SignupInput{TournamentID: int64(in.ID), GameAccountID: in.GameAccountID, Roles: in.Roles})
		return SignupOut{Signup: s}, err
	}, api.NoLimit("每人每项活动一条，更新同一条"))
	api.Delete(r, "/api/tournaments/{id}/signup", api.Member, func(ctx *app.Ctx, in IDIn) (OkOut, error) {
		return OkOut{Result: "ok"}, m.svc.CancelIndividual(ctx, int64(in.ID))
	}, api.NoLimit("只能取消自己的"))
	api.Get(r, "/api/me/registrations", api.Member, func(ctx *app.Ctx, _ struct{}) (*MineOut, error) { return m.svc.PersonalRegistrations(ctx) })

	cap, list, board := api.Cap(accounts.CapTournamentsManage), api.Nav("tournaments", "list"), api.Nav("tournaments", "board")
	api.Get(r, "/api/admin/tournaments", cap, func(ctx *app.Ctx, _ struct{}) (AdminListOut, error) {
		rows, err := m.svc.AdminList(ctx)
		return AdminListOut{Tournaments: rows}, err
	}, list)
	api.Get(r, "/api/admin/tournaments/editor-defaults", cap, func(ctx *app.Ctx, _ struct{}) (*EditorDefaults, error) {
		if _, err := requireManager(ctx); err != nil {
			return nil, err
		}
		return &EditorDefaults{Values: EditValues{}}, nil
	}, list)
	api.Post(r, "/api/admin/tournaments", cap, func(ctx *app.Ctx, _ struct{}) (TournamentOut, error) {
		t, err := m.svc.CreateTournament(ctx)
		return TournamentOut{Tournament: t}, err
	}, list, api.NoLimit("后台，有能力的门"))
	api.Get(r, "/api/admin/tournaments/{id}", cap, func(ctx *app.Ctx, in IDIn) (*AdminDetail, error) { return m.svc.AdminGet(ctx, int64(in.ID)) }, list)
	api.Get(r, "/api/admin/tournaments/{id}/copy-preview", cap, func(ctx *app.Ctx, in IDIn) (*AdminDetail, error) { return m.svc.CopyPreview(ctx, int64(in.ID)) }, list)
	api.Patch(r, "/api/admin/tournaments/{id}", cap, func(ctx *app.Ctx, in PatchIn) (*SaveResult, error) {
		return m.svc.UpdateTournament(ctx, int64(in.ID), in.BaseVersion, in.Changes)
	}, list, api.NoLimit("后台自动保存"))
	api.Delete(r, "/api/admin/tournaments/{id}", cap, func(ctx *app.Ctx, in IDIn) (OkOut, error) {
		return OkOut{Result: "ok"}, m.svc.DeleteTournament(ctx, int64(in.ID))
	}, list, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/tournaments/{id}/publish", cap, func(ctx *app.Ctx, in IDIn) (TournamentOut, error) {
		t, err := m.svc.Publish(ctx, int64(in.ID))
		return TournamentOut{Tournament: t}, err
	}, list, api.NoLimit("后台，有能力的门"))
	api.Get(r, "/api/admin/tournaments/{id}/publish-preview", cap, m.publishPreview, list)
	api.Post(r, "/api/admin/tournaments/{id}/publish-confirm", cap, m.publishNotice, list, api.NoLimit("确认发布与通知在同一事务"))
	api.Post(r, "/api/admin/tournaments/{id}/finish", cap, func(ctx *app.Ctx, in IDIn) (TournamentOut, error) {
		t, err := m.svc.Finish(ctx, int64(in.ID))
		return TournamentOut{Tournament: t}, err
	}, list, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/tournaments/{id}/cancel", cap, func(ctx *app.Ctx, in ReasonIn) (TournamentOut, error) {
		t, err := m.svc.Cancel(ctx, int64(in.ID), in.Reason)
		return TournamentOut{Tournament: t}, err
	}, list, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/tournaments/{id}/copy", cap, func(ctx *app.Ctx, in IDIn) (TournamentOut, error) {
		t, err := m.svc.Copy(ctx, int64(in.ID))
		return TournamentOut{Tournament: t}, err
	}, list, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/tournaments/{id}/notify", cap, func(ctx *app.Ctx, in NoteIn) (NotifyOut, error) {
		n, err := m.svc.NotifyParticipants(ctx, int64(in.ID), in.Note)
		return NotifyOut{Recipients: n}, err
	}, list, api.NoLimit("后台，有能力的门"))
	api.Get(r, "/api/admin/tournaments/{id}/board", cap, func(ctx *app.Ctx, in IDIn) (*Board, error) { return m.svc.GetBoard(ctx, int64(in.ID)) }, board)
}

func (m *Module) publishPreview(ctx *app.Ctx, in IDIn) (*notify.NoticePreview, error) {
	detail, err := m.svc.AdminGet(ctx, int64(in.ID))
	if err != nil {
		return nil, err
	}
	if m.svc.notifier == nil {
		return nil, api.NewErr(503, "unavailable", "暂时无法预览通知。")
	}
	preview, err := m.svc.notifier.PreviewAfterPublish(ctx, notify.KindTournament, int64(in.ID))
	if err != nil {
		return nil, err
	}
	if detail.Tournament.Status != StatusDraft {
		preview.Problem = "只有草稿可以在这里发布。"
	}
	if len(detail.Missing) > 0 {
		preview.Problem = "还没填好：" + strings.Join(detail.Missing, "、") + "。填好再发布。"
	}
	return preview, nil
}

func (m *Module) publishNotice(ctx *app.Ctx, in PublishNoticeIn) (*PublishNoticeOut, error) {
	if !in.Announce {
		item, err := m.svc.Publish(ctx, int64(in.ID))
		return &PublishNoticeOut{Tournament: item}, err
	}
	if m.svc.notifier == nil {
		return nil, api.NewErr(503, "unavailable", "暂时无法发送通知。")
	}
	var notice *notify.Result
	item, err := m.svc.transition(ctx, int64(in.ID), func(t *Tournament, _ time.Time, tx *db.Tx, txCtx context.Context) (string, error) {
		if t.Status != StatusDraft {
			return "", refuse("只有草稿可以在这里发布。")
		}
		if missing := Missing(t); len(missing) > 0 {
			return "", refuse("还没填好：" + strings.Join(missing, "、") + "。填好再发布。")
		}
		var err error
		notice, err = m.svc.notifier.SendAfterPublish(ctx, txCtx, tx, notify.KindTournament, t.ID, in.PreviewVersion)
		if err != nil {
			return "", err
		}
		return StatusPublished, nil
	})
	if err != nil {
		return nil, err
	}
	return &PublishNoticeOut{Tournament: item, Notice: notice}, nil
}
