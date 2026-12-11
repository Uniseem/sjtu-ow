package tournaments

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/accounts"
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/notify"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
)

func moment(t time.Time) string { return t.In(shanghai).Format("2006-01-02 15:04") }

func contactFact(t *Tournament) [][2]string {
	if t.ParticipantContact == "" {
		return nil
	}
	return [][2]string{{"选手联系方式", t.ParticipantContact}}
}

func (s *Service) participants(ctx context.Context, q db.DBTX, tournamentID int64) ([]mail.Person, error) {
	rows, err := q.QueryContext(ctx, `SELECT u.nickname, u.email FROM users u
		WHERE u.is_active = 1 AND u.email <> '' AND u.id IN (SELECT user_id FROM individual_signups WHERE tournament_id = ?)
		ORDER BY u.id`, tournamentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []mail.Person
	for rows.Next() {
		var p mail.Person
		if err := rows.Scan(&p.Name, &p.Address); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) notifyCancelled(ctx context.Context, tx *db.Tx, c *app.Ctx, t *Tournament, to []mail.Person, reason string, now time.Time) error {
	if len(to) == 0 {
		return nil
	}
	var facts [][2]string
	if reason != "" {
		facts = [][2]string{{"说明", reason}}
	}
	return s.send(ctx, tx, c, mail.Letter{
		Subject:    "活动已取消：" + t.Title,
		Lead:       fmt.Sprintf("「%s」已经取消，你的报名不再有效。", t.Title),
		Facts:      facts,
		Paragraphs: []string{"给你带来不便，抱歉。之后有新的活动会在网站上公布。"},
		Action:     []string{"查看活动页面", s.tournamentURL(t.ID)},
		Reason:     fmt.Sprintf("你收到这封邮件，是因为你报名了「%s」。", t.Title),
	}, to, now)
}

func (s *Service) updateLetter(t *Tournament, movedFrom *time.Time, note string) mail.Letter {
	moved := movedFrom != nil && t.StartsAt != nil && !movedFrom.Equal(*t.StartsAt)
	lead := fmt.Sprintf("「%s」的信息有更新，请以活动页面上的为准。", t.Title)
	if moved {
		lead = fmt.Sprintf("「%s」的时间改了：原来 %s，现在 %s。", t.Title, moment(*movedFrom), moment(*t.StartsAt))
	}
	var paragraphs []string
	if note != "" {
		paragraphs = append(paragraphs, "管理员的说明："+note)
	}
	if moved {
		paragraphs = append(paragraphs, "开始前会按新的时间再提醒一次。新时间来不了的话，请尽早联系活动管理员。")
	}
	when := "待定"
	if t.StartsAt != nil {
		when = moment(*t.StartsAt)
	}
	return mail.Letter{
		Subject:    "活动有更新：" + t.Title,
		Lead:       lead,
		Facts:      append([][2]string{{"活动时间", when}}, contactFact(t)...),
		Paragraphs: paragraphs,
		Action:     []string{"查看活动页面", s.tournamentURL(t.ID)},
		Reason:     fmt.Sprintf("你收到这封邮件，是因为你报名了「%s」。", t.Title),
	}
}

func (s *Service) AnnounceKind() notify.Kind {
	return notify.Kind{
		Key:  notify.KindTournament,
		Noun: "这场活动",
		CanSend: func(v *app.Viewer) bool {
			return v != nil && !v.Disabled && v.HasCap(accounts.CapTournamentsManage)
		},
		Load: func(ctx context.Context, q db.DBTX, id int64) (*notify.Subject, error) {
			t, err := GetTournament(ctx, q, id)
			if err != nil || t == nil {
				return nil, err
			}
			return &notify.Subject{StartsAt: t.StartsAt, MovedFrom: t.MovedFrom, Title: t.Title, Live: t.Status == StatusPublished, SJTUOnly: t.SjtuOnly}, nil
		},
		Letter: func(ctx context.Context, q db.DBTX, id int64, unsubscribe string, now time.Time) (mail.Letter, error) {
			t, err := GetTournament(ctx, q, id)
			if err != nil || t == nil {
				return mail.Letter{}, err
			}
			lead := "社团发布了新的活动「" + t.Title + "」，现在可以报名了。"
			if t.RegistrationOpensAt != nil && t.RegistrationOpensAt.After(now) {
				lead = "社团发布了新的活动「" + t.Title + "」，" + moment(*t.RegistrationOpensAt) + " 开始报名。"
			}
			var facts [][2]string
			if t.StartsAt != nil {
				facts = append(facts, [2]string{"活动时间", moment(*t.StartsAt)})
			}
			if t.RegistrationClosesAt != nil {
				facts = append(facts, [2]string{"报名截止", moment(*t.RegistrationClosesAt)})
			}
			if t.SjtuOnly {
				facts = append(facts, [2]string{"参与范围", "仅限交大成员"})
			}
			var paragraphs []string
			if t.Summary != "" {
				paragraphs = []string{t.Summary}
			}
			return mail.Letter{
				Subject: "新活动：" + t.Title, Lead: lead, Facts: facts, Paragraphs: paragraphs,
				Action:      []string{"查看并报名", s.tournamentURL(t.ID)},
				Reason:      "你收到这封邮件，是因为你在社区开着「活动通知」。",
				Unsubscribe: unsubscribe,
			}, nil
		},
		Participants: func(ctx context.Context, q db.DBTX, id int64, note string, _ time.Time) (*notify.ParticipantDraft, error) {
			t, err := GetTournament(ctx, q, id)
			if err != nil {
				return nil, err
			}
			if t == nil {
				return nil, api.NotFound("活动不存在")
			}
			people, err := s.participants(ctx, q, id)
			if err != nil {
				return nil, err
			}
			problem := ""
			if t.Status != StatusPublished {
				problem = "只有已发布的活动可以通知报名的人。"
			}
			return &notify.ParticipantDraft{Letter: s.updateLetter(t, t.MovedFrom, note), People: people, Problem: problem}, nil
		},
		ParticipantsSent: func(ctx context.Context, tx *db.Tx, id int64) error {
			_, err := tx.ExecContext(ctx, `UPDATE tournaments SET moved_from = NULL WHERE id = ?`, id)
			return err
		},
	}
}

func (s *Service) NotifyParticipants(ctx *app.Ctx, id int64, note string) (int, error) {
	if _, err := requireManager(ctx); err != nil {
		return 0, err
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > NotifyNoteMax {
		return 0, api.InvalidFields(map[string][]string{"note": {fmt.Sprintf("说明最多 %d 字。", NotifyNoteMax)}})
	}
	now := ctx.Now().UTC()
	count := 0
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		t, err := GetTournament(txCtx, tx, id)
		if err != nil {
			return err
		}
		if t == nil {
			return api.NotFound("活动不存在")
		}
		if t.Status != StatusPublished {
			return refuse("只有已发布的活动可以通知报名的人。")
		}
		people, err := s.participants(txCtx, tx, id)
		if err != nil {
			return err
		}
		count = len(people)
		letter := s.updateLetter(t, t.MovedFrom, note)
		letter.Notice, err = notify.RecordParticipants(txCtx, tx, notify.ParticipantsNote{
			Kind: notify.KindTournament, ObjectID: id, Noun: "这场活动", Title: t.Title,
			Subject: letter.Subject, Note: note, Actor: ctx.Viewer.ID, Recipients: count,
		}, now)
		if err != nil {
			return err
		}
		if err := s.send(txCtx, tx, ctx, letter, people, now); err != nil {
			return err
		}
		_, err = tx.ExecContext(txCtx, `UPDATE tournaments SET moved_from = NULL WHERE id = ?`, id)
		return err
	})
	return count, err
}

func (s *Service) SendDueReminders(ctx context.Context, now time.Time) (int, error) {
	rd := s.d.ReadPool()
	hours := 24
	if err := rd.QueryRowContext(ctx, `SELECT tournament_reminder_hours FROM site_settings WHERE id = 1`).Scan(&hours); err != nil || hours <= 0 {
		hours = 24
	}
	offset := time.Duration(hours) * time.Hour
	ts, err := s.loadTournaments(ctx, rd, `WHERE status = 'published' AND starts_at IS NOT NULL AND reminder_sent_at IS NULL`)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, t0 := range ts {
		if !now.Before(*t0.StartsAt) || now.Before(t0.StartsAt.Add(-offset)) || now.Before(t0.UpdatedAt.Add(ReminderGrace)) {
			continue
		}
		sent := 0
		err := s.d.WriteTx(ctx, func(txCtx context.Context, tx *db.Tx) error {
			t, err := GetTournament(txCtx, tx, t0.ID)
			if err != nil || t == nil || t.Status != StatusPublished || t.StartsAt == nil || t.ReminderSentAt != nil ||
				!now.Before(*t.StartsAt) || now.Before(t.StartsAt.Add(-offset)) || now.Before(t.UpdatedAt.Add(ReminderGrace)) {
				return err
			}
			people, err := s.participants(txCtx, tx, t.ID)
			if err != nil || len(people) == 0 {
				return err
			}
			letter := mail.Letter{
				Subject:    "活动提醒：" + t.Title,
				Lead:       fmt.Sprintf("「%s」将在 %s 开始，你已报名参加。", t.Title, moment(*t.StartsAt)),
				Facts:      append([][2]string{{"活动时间", moment(*t.StartsAt)}}, contactFact(t)...),
				Paragraphs: []string{"请以活动页面上的安排为准。临时无法参加时，请尽早联系活动管理员。"},
				Action:     []string{"查看活动页面", s.tournamentURL(t.ID)},
				Reason:     fmt.Sprintf("你收到这封邮件，是因为你报名了「%s」。", t.Title),
			}
			for _, p := range people {
				if err := s.send(txCtx, tx, nil, letter, []mail.Person{p}, now); err != nil {
					return err
				}
				sent++
			}
			_, err = tx.ExecContext(txCtx, `UPDATE tournaments SET reminder_sent_at = ? WHERE id = ? AND reminder_sent_at IS NULL`, db.FormatUTC(now), t.ID)
			return err
		})
		if err != nil {
			return total, err
		}
		total += sent
	}
	return total, nil
}

// --- HTTP API Module ---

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
	api.Get(r, "/api/tournaments", api.Public, m.list)
	api.Get(r, "/api/tournaments/{id}", api.Public, m.detail)
	api.Get(r, "/api/tournaments/{id}/signup", api.Member, m.individualForm)
	api.Post(r, "/api/tournaments/{id}/signup", reg, m.signup, api.NoLimit("每人每项活动一条，更新同一条"))
	api.Delete(r, "/api/tournaments/{id}/signup", api.Member, m.cancelSignup, api.NoLimit("只能取消自己的"))
	api.Get(r, "/api/me/registrations", api.Member, m.mine)

	cap := api.Cap(accounts.CapTournamentsManage)
	list, board := api.Nav("tournaments", "list"), api.Nav("tournaments", "board")
	api.Get(r, "/api/admin/tournaments", cap, m.adminList, list)
	api.Get(r, "/api/admin/tournaments/editor-defaults", cap, m.editorDefaults, list)
	api.Post(r, "/api/admin/tournaments", cap, m.create, list, api.NoLimit("后台，有能力的门"))
	api.Get(r, "/api/admin/tournaments/{id}", cap, m.adminGet, list)
	api.Get(r, "/api/admin/tournaments/{id}/copy-preview", cap, m.copyPreview, list)
	api.Patch(r, "/api/admin/tournaments/{id}", cap, m.patch, list, api.NoLimit("后台自动保存"))
	api.Delete(r, "/api/admin/tournaments/{id}", cap, m.delete, list, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/tournaments/{id}/publish", cap, m.publish, list, api.NoLimit("后台，有能力的门"))
	api.Get(r, "/api/admin/tournaments/{id}/publish-preview", cap, m.publishPreview, list)
	api.Post(r, "/api/admin/tournaments/{id}/publish-confirm", cap, m.publishNotice, list, api.NoLimit("确认发布与通知在同一事务"))
	api.Post(r, "/api/admin/tournaments/{id}/finish", cap, m.finish, list, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/tournaments/{id}/cancel", cap, m.cancel, list, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/tournaments/{id}/copy", cap, m.copy, list, api.NoLimit("后台，有能力的门"))
	api.Post(r, "/api/admin/tournaments/{id}/notify", cap, m.notify, list, api.NoLimit("后台，有能力的门"))
	api.Get(r, "/api/admin/tournaments/{id}/board", cap, m.board, board)
}

func (m *Module) list(ctx *app.Ctx, _ struct{}) (GroupsOut, error) {
	g, err := m.svc.List(ctx.Context, ctx.Now().UTC())
	if err != nil {
		return GroupsOut{}, err
	}
	banner, err := media.Banner(ctx.Context, m.svc.d.ReadPool(), "tournaments")
	return GroupsOut{Groups: g, BannerImageID: banner}, err
}
func (m *Module) detail(ctx *app.Ctx, in IDIn) (*Page, error) { return m.svc.Detail(ctx, int64(in.ID)) }
func (m *Module) individualForm(ctx *app.Ctx, in IDIn) (*IndividualForm, error) {
	return m.svc.GetIndividualForm(ctx, int64(in.ID))
}
func (m *Module) mine(ctx *app.Ctx, _ struct{}) (*MineOut, error) {
	return m.svc.PersonalRegistrations(ctx)
}
func (m *Module) signup(ctx *app.Ctx, in SignupIn) (SignupOut, error) {
	s, err := m.svc.SignUpIndividual(ctx, SignupInput{TournamentID: int64(in.ID), GameAccountID: in.GameAccountID, Roles: in.Roles})
	return SignupOut{Signup: s}, err
}
func (m *Module) cancelSignup(ctx *app.Ctx, in IDIn) (OkOut, error) {
	return OkOut{Result: "ok"}, m.svc.CancelIndividual(ctx, int64(in.ID))
}
func (m *Module) adminList(ctx *app.Ctx, _ struct{}) (AdminListOut, error) {
	rows, err := m.svc.AdminList(ctx)
	return AdminListOut{Tournaments: rows}, err
}
func (m *Module) editorDefaults(ctx *app.Ctx, _ struct{}) (*EditorDefaults, error) {
	if _, err := requireManager(ctx); err != nil {
		return nil, err
	}
	return &EditorDefaults{Values: EditValues{}}, nil
}
func (m *Module) create(ctx *app.Ctx, _ struct{}) (TournamentOut, error) {
	t, err := m.svc.CreateTournament(ctx)
	return TournamentOut{Tournament: t}, err
}
func (m *Module) adminGet(ctx *app.Ctx, in IDIn) (*AdminDetail, error) {
	return m.svc.AdminGet(ctx, int64(in.ID))
}
func (m *Module) copyPreview(ctx *app.Ctx, in IDIn) (*AdminDetail, error) {
	return m.svc.CopyPreview(ctx, int64(in.ID))
}
func (m *Module) patch(ctx *app.Ctx, in PatchIn) (*SaveResult, error) {
	return m.svc.UpdateTournament(ctx, int64(in.ID), in.BaseVersion, in.Changes)
}
func (m *Module) delete(ctx *app.Ctx, in IDIn) (OkOut, error) {
	return OkOut{Result: "ok"}, m.svc.DeleteTournament(ctx, int64(in.ID))
}
func (m *Module) publish(ctx *app.Ctx, in IDIn) (TournamentOut, error) {
	t, err := m.svc.Publish(ctx, int64(in.ID))
	return TournamentOut{Tournament: t}, err
}
func (m *Module) finish(ctx *app.Ctx, in IDIn) (TournamentOut, error) {
	t, err := m.svc.Finish(ctx, int64(in.ID))
	return TournamentOut{Tournament: t}, err
}
func (m *Module) cancel(ctx *app.Ctx, in ReasonIn) (TournamentOut, error) {
	t, err := m.svc.Cancel(ctx, int64(in.ID), in.Reason)
	return TournamentOut{Tournament: t}, err
}
func (m *Module) copy(ctx *app.Ctx, in IDIn) (TournamentOut, error) {
	t, err := m.svc.Copy(ctx, int64(in.ID))
	return TournamentOut{Tournament: t}, err
}
func (m *Module) notify(ctx *app.Ctx, in NoteIn) (NotifyOut, error) {
	n, err := m.svc.NotifyParticipants(ctx, int64(in.ID), in.Note)
	return NotifyOut{Recipients: n}, err
}
func (m *Module) board(ctx *app.Ctx, in IDIn) (*Board, error) {
	return m.svc.GetBoard(ctx, int64(in.ID))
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
