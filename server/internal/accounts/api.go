package accounts

import (
	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/ratelimit"
)

type SessionIn struct {
	Refresh bool `query:"refresh"`
}

type SessionUser struct {
	PersonalContext
	ID               int64    `json:"id"`
	Nickname         string   `json:"nickname"`
	Email            string   `json:"email"`
	Admin            bool     `json:"admin"`
	Superuser        bool     `json:"superuser"`
	Caps             []string `json:"caps"`
	EmailVerified    bool     `json:"email_verified"`
	IsSJTU           bool     `json:"is_sjtu"`
	CanSubmitArticle bool     `json:"can_submit_article"`
	CanComment       bool     `json:"can_comment"`
}

type SessionSite struct {
	SocialLogin         bool   `json:"social_login,omitempty"`
	URL                 string `json:"url"`
	Description         string `json:"description"`
	DefaultShareImageID *int64 `json:"default_share_image_id"`
}

type SessionOut struct {
	FontCSSPath string       `json:"font_css_path,omitempty"`
	Site        SessionSite  `json:"site,omitempty"`
	User        *SessionUser `json:"user"`
	Flash       string       `json:"flash,omitempty"`
}

type PathIDIn struct {
	ID api.ID `path:"id"`
}

type UploadAvatarIn struct {
	FileName string `json:"file_name"`
	DataURL  string `json:"data_url"`
}

type UploadAvatarOut struct {
	Image *media.Image `json:"image"`
}

type SimpleResultOut struct {
	Result string `json:"result"`
}

type ListAvatarsIn struct {
	Status   string `query:"status"`
	Page     int    `query:"page"`
	PageSize int    `query:"page_size"`
}

type ListAvatarsOut struct {
	Counts   map[string]int     `json:"counts"`
	Items    []AvatarSubmission `json:"items"`
	Total    int                `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"page_size"`
}

type TakeDownAvatarIn struct {
	Reason string `json:"reason"`
	ID     api.ID `path:"id"`
	Note   string `json:"note"`
}

type Module struct{ svc *Service }

func NewModule(svc *Service) *Module { return &Module{svc: svc} }

func (m *Module) Routes(r *api.Registry) {
	if m.svc.oidcLogin == nil {
		api.Get(r, "/api/auth/verify-email/state", api.Public, func(ctx *app.Ctx, _ struct{}) (CodeFlowState, error) {
			return m.svc.codeFlowState(ctx.Context, "signup", ctx.CodeFlowTokens["signup"])
		})
		api.Get(r, "/api/auth/reset-password/code-state", api.Public, func(ctx *app.Ctx, _ struct{}) (CodeFlowState, error) {
			return m.svc.codeFlowState(ctx.Context, "password_reset", ctx.CodeFlowTokens["password_reset"])
		})
		api.Post(r, "/api/auth/reset-password/verify", api.Public, m.verifyResetCode, api.Limit(ratelimit.AuthResetPasswordConfirm))
		api.Get(r, "/api/auth/reset-password/state", api.Public, func(ctx *app.Ctx, _ struct{}) (*ResetState, error) {
			return m.svc.PasswordResetState(ctx.Context, ctx.ResetToken)
		}, api.Limit(ratelimit.AuthResetPasswordConfirm))
		api.Post(r, "/api/auth/reset-password/complete", api.Public, m.completeReset, api.Limit(ratelimit.AuthResetPasswordConfirm))

		api.Post(r, "/api/auth/register", api.Public, m.register, api.Limit(ratelimit.AuthSignup))
		api.Post(r, "/api/auth/verify-email", api.Public, m.verifyEmail, api.Limit(ratelimit.AuthVerifyEmail))
		api.Post(r, "/api/auth/resend-code", api.Public, m.resendCode, api.Limit(ratelimit.AuthResendEmailCode))
		api.Post(r, "/api/auth/reset-password", api.Public, m.resetPassword, api.Limit(ratelimit.AuthResetPassword))
		api.Post(r, "/api/auth/reset-password/confirm", api.Public, m.resetPasswordConfirm, api.Limit(ratelimit.AuthResetPasswordConfirm))
		api.Post(r, "/api/auth/change-password", api.Member, m.svc.ChangePassword, api.Limit(ratelimit.AuthChangePassword))
		api.Post(r, "/api/auth/login", api.Public, m.login, api.Limit(ratelimit.AuthLogin))
		api.Post(r, "/api/auth/reauthenticate", api.Member, m.svc.Reauthenticate, api.Limit(ratelimit.AuthReauthenticate))
	}

	api.Get(r, "/api/session", api.Public, m.getSession)
	api.Post(r, "/api/auth/logout", api.Member, func(ctx *app.Ctx, _ struct{}) (*ActionOut, error) { return m.svc.Logout(ctx) }, api.NoLimit("退出登录无需限流"))
	api.Get(r, "/api/auth/email/state", api.Member, func(ctx *app.Ctx, _ struct{}) (*EmailState, error) { return m.svc.EmailChangeState(ctx) })
	api.Delete(r, "/api/auth/email/change", api.Member, func(ctx *app.Ctx, _ struct{}) (*ActionOut, error) { return m.svc.CancelEmailChange(ctx) }, api.NoLimit("只删除当前账号的待验证邮箱"))
	api.Post(r, "/api/auth/email/change", api.Member, m.svc.RequestEmailChange, api.Limit(ratelimit.AuthManageEmail))
	api.Post(r, "/api/auth/email/change/confirm", api.Member, m.svc.ConfirmEmailChange, api.Limit(ratelimit.AuthManageEmail))

	api.Post(r, "/api/auth/delete-account", api.Member, m.svc.DeleteAccount, api.Limit(ratelimit.AccountDeleteTry))
	api.Get(r, "/api/me/export", api.Member, func(ctx *app.Ctx, _ struct{}) (*AccountExportData, error) { return m.svc.ExportAccount(ctx) }, api.Limit(ratelimit.AccountExport))

	api.Get(r, "/api/me/profile", api.Member, func(ctx *app.Ctx, _ struct{}) (*ProfileResult, error) { return m.svc.GetProfile(ctx) })
	api.Patch(r, "/api/me/profile", api.Member, m.svc.UpdateProfile, api.NoLimit("修改个人资料无需限流"))

	api.Post(r, "/api/me/game-accounts", api.Member, m.svc.AddGameAccount, api.NoLimit("绑定游戏ID由上限5个控制"))
	api.Patch(r, "/api/me/game-accounts/{id}", api.Member, m.svc.UpdateGameAccount, api.NoLimit("更新段位无需限流"))
	api.Delete(r, "/api/me/game-accounts/{id}", api.Member, func(ctx *app.Ctx, in PathIDIn) (*ActionOut, error) { return m.svc.DeleteGameAccount(ctx, int64(in.ID)) }, api.NoLimit("删除游戏ID无需限流"))

	api.Post(r, "/api/me/contacts", api.Member, m.svc.AddContact, api.NoLimit("添加联系方式由类型唯一约束控制"))
	api.Patch(r, "/api/me/contacts/{id}", api.Member, m.svc.UpdateContact, api.NoLimit("编辑本人联系方式按版本逐组保存"))
	api.Delete(r, "/api/me/contacts/{id}", api.Member, func(ctx *app.Ctx, in PathIDIn) (*ActionOut, error) { return m.svc.DeleteContact(ctx, int64(in.ID)) }, api.NoLimit("删除联系方式无需限流"))

	api.Get(r, "/api/admin/users", api.Superuser, m.svc.ListUsers, api.Nav("users", "list"))
	api.Get(r, "/api/admin/users/{id}", api.Superuser, m.svc.GetUserDetail, api.Nav("users", "detail"))
	api.Post(r, "/api/admin/users/{id}/deactivate", api.Superuser, m.svc.DeactivateUser, api.NoLimit("管理员停用用户"))
	api.Post(r, "/api/admin/users/{id}/activate", api.Superuser, m.svc.ReactivateUser, api.NoLimit("管理员启用用户"))
	api.Patch(r, "/api/admin/users/{id}/roles", api.Superuser, m.svc.UpdateUserRoles, api.NoLimit("管理员分配角色"))
	api.Patch(r, "/api/admin/users/{id}/rules", api.Superuser, m.svc.UpdateUserRules, api.NoLimit("管理员修改单人规则"))
	api.Get(r, "/api/admin/feature-role-restrictions", api.Superuser, func(ctx *app.Ctx, _ struct{}) (*FeatureRoleRestrictionsResult, error) {
		return m.svc.GetFeatureRoleRestrictions(ctx)
	}, api.Nav("roles", "restrictions"))
	api.Put(r, "/api/admin/feature-role-restrictions", api.Superuser, m.svc.SetFeatureRoleRestrictions, api.NoLimit("管理员修改角色限制"))

	api.Post(r, "/api/me/avatar", api.Member, m.uploadAvatar, api.BodyLimit(16<<20), api.Limit(ratelimit.AvatarUpload))
	api.Delete(r, "/api/me/avatar", api.Member, m.deleteAvatar, api.NoLimit("移除头像无需限流"))

	api.Get(r, "/api/admin/avatars", api.Cap(CapModerationReview), m.listAvatars, api.Nav("review", "avatars"))
	api.Post(r, "/api/admin/avatars/{id}/take-down", api.Cap(CapModerationReview), m.takeDownAvatar, api.Nav("review", "avatars"), api.NoLimit("下架头像"))
}

func (m *Module) getSession(ctx *app.Ctx, in SessionIn) (SessionOut, error) {
	site := SessionSite{URL: m.svc.siteURL, SocialLogin: m.svc.oidcLogin != nil}
	if err := m.svc.d.ReadPool().QueryRowContext(ctx.Context, `SELECT site_description,default_share_image_id FROM site_settings WHERE id=1`).Scan(&site.Description, &site.DefaultShareImageID); err != nil {
		return SessionOut{}, err
	}
	cssPath := ""
	if m.svc.fontCSSReader != nil {
		var err error
		if cssPath, err = m.svc.fontCSSReader(ctx.Context); err != nil {
			return SessionOut{}, err
		}
	}
	if ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID == 0 {
		return SessionOut{FontCSSPath: cssPath, Site: site}, nil
	}
	u, err := m.svc.store.GetByID(ctx.Context, ctx.Viewer.ID)
	if err != nil || u == nil || !u.IsActive {
		return SessionOut{FontCSSPath: cssPath, Site: site}, err
	}
	caps := make([]string, 0, len(ctx.Viewer.Caps))
	for c := range ctx.Viewer.Caps {
		caps = append(caps, string(c))
	}
	personal, err := m.svc.personalContext(ctx, u)
	if err != nil {
		return SessionOut{}, err
	}
	var notice string
	if !in.Refresh {
		if notice, err = m.svc.sessions.PopNotice(ctx.Context, ctx.SessionToken); err != nil {
			return SessionOut{}, err
		}
	}
	return SessionOut{
		Site: site, Flash: notice, FontCSSPath: cssPath,
		User: &SessionUser{
			PersonalContext: personal, ID: u.ID, Nickname: u.Nickname, Email: visibleAccountEmail(u.Email),
			Admin: RunsAdmin(u, ctx.Viewer), Superuser: u.IsSuperuser || ctx.Viewer.Superuser,
			Caps: caps, EmailVerified: ctx.Viewer.EmailVerified, IsSJTU: u.IsSJTU,
			CanSubmitArticle: ctx.Viewer.CanUse(FeatureArticleSubmit), CanComment: ctx.Viewer.CanUse(FeatureArticleComment),
		},
	}, nil
}

func (m *Module) register(ctx *app.Ctx, in RegisterInput) (*EmailActionOut, error) {
	res, err := m.svc.Register(ctx.Context, in)
	if err != nil {
		return nil, err
	}
	return res, m.svc.startCodeFlow(ctx, "signup", res.Email)
}

func (m *Module) verifyEmail(ctx *app.Ctx, in VerifyEmailInput) (ActionOut, error) {
	res, err := m.svc.VerifyEmail(ctx.Context, in, ctx.CodeFlowTokens["signup"])
	if err != nil {
		return ActionOut{}, err
	}
	ctx.SetSessionCookie(res.Token)
	return ActionOut{Result: "ok", Message: res.Message}, nil
}

func (m *Module) resendCode(ctx *app.Ctx, in ResendCodeInput) (*EmailActionOut, error) {
	res, err := m.svc.ResendCode(ctx.Context, in)
	if err != nil {
		return nil, err
	}
	return res, m.svc.startCodeFlow(ctx, "signup", res.Email)
}

func (m *Module) resetPassword(ctx *app.Ctx, in ResetPasswordInput) (*EmailActionOut, error) {
	res, err := m.svc.RequestPasswordReset(ctx.Context, in)
	if err != nil {
		return nil, err
	}
	return res, m.svc.startCodeFlow(ctx, "password_reset", res.Email)
}

func (m *Module) resetPasswordConfirm(ctx *app.Ctx, in ResetPasswordConfirmInput) (ActionOut, error) {
	res, err := m.svc.ResetPasswordConfirm(ctx.Context, in)
	if err != nil {
		return ActionOut{}, err
	}
	return ActionOut{Result: res.Result, Message: res.Message}, nil
}

func (m *Module) verifyResetCode(ctx *app.Ctx, in ResetCodeInput) (ActionOut, error) {
	grant, err := m.svc.VerifyPasswordResetCode(ctx.Context, in, ctx.CodeFlowTokens["password_reset"])
	if err != nil {
		return ActionOut{}, err
	}
	ctx.SetResetCookie(grant.Token, grant.ExpiresAt)
	return ActionOut{Result: "ok", Message: "请设置新密码。"}, nil
}

func (m *Module) completeReset(ctx *app.Ctx, in CompleteResetInput) (*ResetPasswordConfirmResult, error) {
	out, err := m.svc.CompletePasswordReset(ctx.Context, ctx.ResetToken, in)
	if err != nil {
		return nil, err
	}
	ctx.ClearResetCookie()
	ctx.ClearSessionCookie()
	return out, nil
}

func (m *Module) login(ctx *app.Ctx, in LoginInput) (ActionOut, error) {
	res, err := m.svc.Login(ctx.Context, in)
	if err != nil {
		return ActionOut{}, err
	}
	if res.Token != "" {
		ctx.SetSessionCookie(res.Token)
	}
	if res.Result == "verify_required" {
		if err := m.svc.startCodeFlow(ctx, "signup", in.Email); err != nil {
			return ActionOut{}, err
		}
	}
	return ActionOut{Result: res.Result, Message: res.Message}, nil
}

func (m *Module) uploadAvatar(ctx *app.Ctx, in UploadAvatarIn) (UploadAvatarOut, error) {
	img, err := m.svc.SubmitAvatar(ctx, in.FileName, in.DataURL)
	return UploadAvatarOut{Image: img}, err
}

func (m *Module) deleteAvatar(ctx *app.Ctx, _ struct{}) (SimpleResultOut, error) {
	return SimpleResultOut{Result: "ok"}, m.svc.RemoveAvatar(ctx)
}

func (m *Module) listAvatars(ctx *app.Ctx, in ListAvatarsIn) (ListAvatarsOut, error) {
	status, page, pageSize := in.Status, in.Page, in.PageSize
	if status != "approved" && status != "taken_down" && status != "rejected" {
		status = "approved"
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 24
	} else if pageSize > 100 {
		pageSize = 100
	}
	items, total, err := m.svc.ListAvatars(ctx, status, page, pageSize)
	if err != nil {
		return ListAvatarsOut{}, err
	}
	counts, err := m.svc.store.AvatarReviewCounts(ctx.Context)
	if err != nil {
		return ListAvatarsOut{}, err
	}
	return ListAvatarsOut{Items: items, Total: total, Page: page, PageSize: pageSize, Counts: counts}, nil
}

func (m *Module) takeDownAvatar(ctx *app.Ctx, in TakeDownAvatarIn) (SimpleResultOut, error) {
	return SimpleResultOut{Result: "ok"}, m.svc.ReviewAvatar(ctx, int64(in.ID), in.Reason, in.Note)
}
