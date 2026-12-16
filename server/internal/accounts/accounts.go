package accounts

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"math/big"
	mrand "math/rand/v2"
	"net/http"
	netmail "net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/mail"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	oidcCallback, oidcStart, oidcError                   = "/api/auth/oidc/callback", "/api/auth/oidc/start", "/accounts/login/?error=provider"
	oidcFlowTTL, rankExpirationDuration                  = 10 * time.Minute, 180 * 24 * time.Hour
	resetGrantPurpose                                    = "password_reset_grant"
	ContactQQ, ContactWeChat, ContactPhone, ContactOther = "qq", "wechat", "phone", "other"
	RoleContentEditor, RoleCertifiedAuthor               = "content_editor", "certified_author"
	RoleTournamentAdmin, RoleSJTU                        = "tournament_admin", "sjtu_user"
	RoleExternal, RoleContributor                        = "external_user", "contributor"

	FeatureTournamentRegister, FeatureArticleSubmit, FeatureArticleComment, FeatureAvatarUpload app.Feature = "tournament_register", "article_submit", "article_comment", "avatar_upload"

	CapAdminEnter, CapArticlesPublishOwn, CapArticlesEditAny, CapArticlesEditAuthor app.Cap = "admin.enter", "articles.publish_own", "articles.edit_any", "articles.edit_author"
	CapArticleCategories, CapSitePages, CapImagesContribute, CapImagesManage        app.Cap = "article_categories.manage", "site_pages.manage", "images.contribute", "images.manage"
	CapTournamentsManage, CapContactsView, CapCommentsModerate, CapModerationReview app.Cap = "tournaments.manage", "contacts.view", "comments.moderate", "moderation.review"
	CapMemberGroups, CapActivityView                                                app.Cap = "member_groups.manage", "activity.view"

	FeatureDeniedMessage                   = "你暂时无法使用此功能，如有疑问请联系管理员"
	Top500Score, emeraldStart, emeraldEnd  = 40, 41, 45
	Top500Tier, UnrankedLabel, Top500Label = "top500", "未定级", "前 500"

	userColumns     = `id,email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,password_changed_at,version,is_active,is_superuser,deactivation_note,motto,main_role,flex_roles,show_rank,show_contacts,avatar_image_id,created_at,updated_at,namecard,heroes_json`
	gameAccountCols = `id,user_id,battletag,battletag_norm,rank_tank,rank_damage,rank_support,ranks_updated_at,created_at,updated_at,version`
	contactCols     = `id,user_id,type,value,created_at,updated_at,version`
)

var (
	errBadCode      = api.FieldErr("code", "验证码不正确。")
	AllContactTypes = map[string]string{ContactQQ: "QQ", ContactWeChat: "微信", ContactPhone: "手机号", ContactOther: "其他"}
	AllStoredRoles  = []string{RoleContentEditor, RoleCertifiedAuthor, RoleTournamentAdmin}
	RoleOrder       = []string{"tank", "damage", "support"}
	RoleLabels      = map[string]string{"tank": "坦克", "damage": "输出", "support": "支援"}
	allFeatures     = map[app.Feature]struct{}{FeatureTournamentRegister: {}, FeatureArticleSubmit: {}, FeatureArticleComment: {}, FeatureAvatarUpload: {}}
	roleCaps        = map[string][]app.Cap{
		RoleContentEditor:   {CapAdminEnter, CapArticlesPublishOwn, CapArticlesEditAny, CapArticlesEditAuthor, CapArticleCategories, CapSitePages, CapImagesContribute, CapImagesManage, CapCommentsModerate, CapModerationReview, CapMemberGroups, CapActivityView},
		RoleCertifiedAuthor: {CapAdminEnter, CapArticlesPublishOwn, CapImagesContribute, CapActivityView},
		RoleTournamentAdmin: {CapAdminEnter, CapTournamentsManage, CapImagesContribute, CapContactsView, CapActivityView},
		RoleContributor:     {CapAdminEnter, CapArticlesPublishOwn, CapImagesContribute},
	}
	linkInText    = regexp.MustCompile(`(?i)https?:|www\.|\.(?:com|cn|net|org|top|xyz)\b`)
	TierDefs      = []TierDef{{"bronze", "青铜", 0}, {"silver", "白银", 5}, {"gold", "黄金", 10}, {"platinum", "白金", 15}, {"emerald", "翡翠", emeraldStart}, {"diamond", "钻石", 20}, {"master", "大师", 25}, {"grandmaster", "宗师", 30}, {"champion", "英杰", 35}}
	avatarReasons = map[string]string{"illegal": "违法违规", "porn": "色情低俗", "attack": "人身攻击", "politics": "政治敏感", "scam": "广告与诈骗", "game_trade": "游戏违规交易", "privacy": "泄露他人隐私", "impersonation": "冒充官方", "other": "其他可疑"}
)

type (
	ActionOut = api.ActionOut
	User      struct {
		ID, Version                                              int64
		Email, EmailNorm                                         string
		PasswordHash                                             string `json:"-"`
		Nickname, DeactivationNote, Motto, MainRole, FlexRoles   string
		Namecard                                                 string
		Heroes                                                   []string
		IsSJTU, IsActive, IsSuperuser, ShowRank, ShowContacts    bool
		AgreedTermsAt, AgreedCrossBorderAt, CreatedAt, UpdatedAt time.Time
		EmailVerifiedAt, PasswordChangedAt                       *time.Time
		AvatarImageID                                            *int64
	}
	AvatarSubmission struct {
		ID               int64      `json:"id"`
		UserID           int64      `json:"user_id"`
		UserNickname     string     `json:"user_nickname"`
		ImageID          *int64     `json:"image_id"`
		Status           string     `json:"status"`
		HandlingNote     string     `json:"handling_note"`
		Note             string     `json:"note"`
		Reason           string     `json:"reason"`
		ReasonDisplay    string     `json:"reason_display"`
		ReviewedBy       *int64     `json:"reviewed_by"`
		ReviewerNickname string     `json:"reviewer_nickname"`
		IsCurrent        bool       `json:"is_current"`
		UserActive       bool       `json:"user_active"`
		TurnedDown       int        `json:"turned_down"`
		ReviewedAt       *time.Time `json:"reviewed_at,omitempty"`
		CreatedAt        time.Time  `json:"created_at"`
	}
	GameAccount struct {
		ID, Version, UserID                  int64
		Battletag, BattletagNorm             string
		RankTank, RankDamage, RankSupport    *int
		RanksUpdatedAt, CreatedAt, UpdatedAt time.Time
	}
	Contact struct {
		ID, Version, UserID  int64
		Type, Value          string
		CreatedAt, UpdatedAt time.Time
	}
	EmailCode struct {
		ID                           int64
		Purpose, EmailNorm, CodeHash string
		Attempts                     int
		CreatedAt, ExpiresAt         time.Time
	}
	EmailChange struct {
		UserID                           int64
		NewEmail, NewEmailNorm, CodeHash string
		Attempts                         int
		CreatedAt, ExpiresAt             time.Time
	}
	TierDef struct {
		Key, Label string
		Start      int
	}
	PublicRankInfo struct {
		Score     *int   `json:"score"`
		Label     string `json:"label"`
		IsExpired bool   `json:"is_expired"`
	}
	PublicRanksResult struct {
		Tank    PublicRankInfo `json:"tank"`
		Damage  PublicRankInfo `json:"damage"`
		Support PublicRankInfo `json:"support"`
	}
	AvatarUploader interface {
		Upload(ctx *app.Ctx, in media.UploadInput) (*media.Image, error)
		RetireUnusedUserAvatar(ctx *app.Ctx, id int64) error
		DeleteImageFiles(id int64)
	}
	Service struct {
		oidcLogin     *oidcLogin
		fontCSSReader func(context.Context) (string, error)
		d             *db.DB
		clock         clock.Clock
		siteURL       string
		sessions      *auth.Store
		mod           app.ModerationSink
		media         AvatarUploader
		limiter       *api.LimitEnforcer
		codeGen       func() (code, codeHash string, err error)
	}
	Module    struct{ svc *Service }
	SessionIn struct {
		Refresh bool `query:"refresh"`
	}
	SessionUser struct {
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
		SocialOnly       bool     `json:"social_only,omitempty"`
	}
	SessionSite struct {
		SocialLogin         bool   `json:"social_login,omitempty"`
		URL                 string `json:"url"`
		Description         string `json:"description"`
		DefaultShareImageID *int64 `json:"default_share_image_id"`
	}
	SessionOut struct {
		FontCSSPath string       `json:"font_css_path,omitempty"`
		Site        SessionSite  `json:"site,omitempty"`
		User        *SessionUser `json:"user"`
		Flash       string       `json:"flash,omitempty"`
	}
	oidcLogin struct {
		config oauth2.Config
		verify *oidc.IDTokenVerifier
		http   *http.Client
		issuer string
	}
	oidcClaims struct {
		Name          string `json:"name"`
		DisplayName   string `json:"displayName"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		AuthTime      int64  `json:"auth_time"`
	}
	EmailActionOut struct {
		Email   string `json:"email"`
		Message string `json:"message"`
	}
	CodeFlowState struct {
		Active bool   `json:"active"`
		Email  string `json:"email,omitempty"`
	}
	RegisterInput struct {
		Email            string `json:"email"`
		Nickname         string `json:"nickname"`
		Password         string `json:"password"`
		ConfirmPassword  string `json:"confirm_password"`
		IsSJTU           *bool  `json:"is_sjtu"`
		AgreeTerms       bool   `json:"agree_terms"`
		AgreeCrossBorder bool   `json:"agree_cross_border,omitempty"`
	}
	ResetPasswordInput struct {
		Email string `json:"email"`
	}
	ResendCodeInput  = ResetPasswordInput
	VerifyEmailInput struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	ResetCodeInput = VerifyEmailInput
	LoginInput     struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	ResetPasswordConfirmResult struct{ Result, Message string }
	CompleteResetInput         struct {
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	ResetState struct {
		Verified bool   `json:"verified"`
		Email    string `json:"email,omitempty"`
	}
	ChangePasswordInput struct {
		OldPassword     string `json:"old_password"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	ReauthInput struct {
		Password string `json:"password"`
	}
	DeleteAccountInput = ReauthInput
	EmailState         struct {
		Email           string `json:"email"`
		PendingEmail    string `json:"pending_email,omitempty"`
		Reauthenticated bool   `json:"reauthenticated"`
	}
	RequestEmailChangeInput struct {
		NewEmail string `json:"new_email"`
	}
	ConfirmEmailChangeInput struct {
		Code string `json:"code"`
	}
	ProfileGap struct {
		Label string `json:"label"`
		Href  string `json:"href"`
		Hint  string `json:"hint"`
	}
	AvatarTurnedDown struct {
		Status        string `json:"status"`
		ReasonDisplay string `json:"reason_display"`
		Note          string `json:"note"`
	}
	PersonalContext struct {
		AvatarImageID        *int64            `json:"avatar_image_id"`
		DefaultAvatarImageID *int64            `json:"default_avatar_image_id"`
		AvatarCanUpload      bool              `json:"avatar_can_upload"`
		AvatarDenied         string            `json:"avatar_denied"`
		AvatarTurnedDown     *AvatarTurnedDown `json:"avatar_turned_down"`
		MaxGameAccounts      int               `json:"max_game_accounts"`
		ProfileGaps          []ProfileGap      `json:"profile_gaps"`
		WaitingLetters       int               `json:"waiting_letters"`
		DeletionBlockers     []string          `json:"deletion_blockers"`
	}
	ProfileChanges struct {
		Nickname     *string   `json:"nickname,omitempty"`
		IsSJTU       *bool     `json:"is_sjtu,omitempty"`
		Motto        *string   `json:"motto,omitempty"`
		MainRole     *string   `json:"main_role,omitempty"`
		FlexRoles    *string   `json:"flex_roles,omitempty"`
		ShowRank     *bool     `json:"show_rank,omitempty"`
		ShowContacts *bool     `json:"show_contacts,omitempty"`
		Namecard     *string   `json:"namecard,omitempty"`
		Heroes       *[]string `json:"heroes,omitempty"`
	}
	ProfileValues struct {
		Nickname     string   `json:"nickname"`
		IsSJTU       bool     `json:"is_sjtu"`
		Motto        string   `json:"motto"`
		MainRole     string   `json:"main_role"`
		FlexRoles    string   `json:"flex_roles"`
		ShowRank     bool     `json:"show_rank"`
		ShowContacts bool     `json:"show_contacts"`
		Namecard     string   `json:"namecard"`
		Heroes       []string `json:"heroes"`
	}
	ProfileResult struct {
		PersonalContext
		ProfileValues
		ID           int64               `json:"id"`
		Email        string              `json:"email"`
		Version      int64               `json:"version"`
		IsComplete   bool                `json:"is_complete"`
		PublicRanks  PublicRanksResult   `json:"public_ranks"`
		GameAccounts []GameAccountResult `json:"game_accounts"`
		Contacts     []ContactResult     `json:"contacts"`
	}
	UpdateProfileResult struct {
		Result  string `json:"result"`
		Message string `json:"message"`
		api.OptPatchOut[ProfileValues]
	}
	GameChanges struct {
		Battletag   *string `json:"battletag,omitempty"`
		RankTank    *int    `json:"rank_tank,omitempty"`
		RankDamage  *int    `json:"rank_damage,omitempty"`
		RankSupport *int    `json:"rank_support,omitempty"`
		present     map[string]bool
	}
	GameValues struct {
		Battletag   string `json:"battletag"`
		RankTank    *int   `json:"rank_tank"`
		RankDamage  *int   `json:"rank_damage"`
		RankSupport *int   `json:"rank_support"`
	}
	AddGameAccountInput = GameValues
	GameAccountResult   struct {
		ID int64 `json:"id"`
		api.OptPatchOut[GameValues]
		GameValues
		TankLabel      string    `json:"tank_label"`
		DamageLabel    string    `json:"damage_label"`
		SupportLabel   string    `json:"support_label"`
		RanksUpdatedAt time.Time `json:"ranks_updated_at"`
	}
	ContactChanges struct {
		Type  *string `json:"type,omitempty"`
		Value *string `json:"value,omitempty"`
	}
	ContactValues struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	}
	AddContactInput = ContactValues
	ContactResult   struct {
		ID int64 `json:"id"`
		api.OptPatchOut[ContactValues]
		ContactValues
		TypeLabel string    `json:"type_label"`
		CreatedAt time.Time `json:"created_at"`
	}
	ExportGroup struct {
		GroupID int64  `json:"group_id"`
		Name    string `json:"name"`
		Title   string `json:"title"`
	}
	AccountExportData struct {
		User         *User               `json:"user"`
		GameAccounts []GameAccountResult `json:"game_accounts"`
		Contacts     []ContactResult     `json:"contacts"`
		Roles        []string            `json:"roles"`
		MemberGroups []ExportGroup       `json:"member_groups"`
		ExportedAt   time.Time           `json:"exported_at"`
	}
	UploadAvatarIn struct {
		FileName string `json:"file_name"`
		DataURL  string `json:"data_url"`
	}
	UploadAvatarOut struct {
		Image *media.Image `json:"image"`
	}
	ListAvatarsIn struct {
		Status   string `query:"status"`
		Page     int    `query:"page"`
		PageSize int    `query:"page_size"`
	}
	ListAvatarsOut struct {
		Counts map[string]int `json:"counts"`
		api.PageOut[AvatarSubmission]
	}
	TakeDownAvatarIn struct {
		api.IDIn
		Reason string `json:"reason"`
		Note   string `json:"note"`
	}
	DeactivateUserInput struct {
		api.IDIn
		Reason string `json:"reason"`
	}
	UserDetailResult struct {
		LastLoginAt  *time.Time          `json:"last_login_at"`
		IsDeleted    bool                `json:"is_deleted"`
		OwnAccount   bool                `json:"own_account"`
		User         *User               `json:"user"`
		Roles        []string            `json:"roles"`
		Rules        map[string]bool     `json:"rules"`
		GameAccounts []GameAccountResult `json:"game_accounts"`
		Contacts     []ContactResult     `json:"contacts"`
	}
	UpdateUserRolesInput struct {
		api.IDIn
		Roles []string `json:"roles"`
	}
	UpdateUserRolesResult struct {
		Result  string   `json:"result"`
		Roles   []string `json:"roles"`
		Message string   `json:"message"`
	}
)

func (u *User) EmailVerified() bool {
	return u != nil && u.EmailVerifiedAt != nil && !u.EmailVerifiedAt.IsZero()
}
func NormalizeEmail(s string) string     { return strings.ToLower(strings.TrimSpace(s)) }
func NormalizeBattletag(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
func IsValidContactType(t string) bool   { _, ok := AllContactTypes[t]; return ok }
func IsValidFeature(f app.Feature) bool  { _, ok := allFeatures[f]; return ok }
func IsProfileComplete(g, c int) bool    { return g >= 1 || c >= 1 }
func CapsForRole(role string) []app.Cap  { return append([]app.Cap(nil), roleCaps[role]...) }
func ValidRankScore(score int) bool      { return score >= 0 && score <= emeraldEnd }
func validRole(role string) bool         { _, ok := RoleLabels[role]; return ok }

// NamecardBanners are the official hero banners a member may pick as the
// name card background (design-next 328). The front end ships one picture
// per slug (web/packages/shared/src/pictures.ts HERO_BANNERS, same order);
// "" means the card is picked by member number.
var NamecardBanners = []string{"ana", "ashe", "baptiste", "bastion", "brigitte", "cassidy", "doomfist", "dva", "echo", "freja", "genji", "hanzo", "hazard", "illari", "junker-queen", "junkrat", "juno", "kiriko", "lucio", "mauga", "mei", "mercy", "moira", "orisa", "pharah", "ramattra", "reaper", "reinhardt", "roadhog", "sigma", "sojourn", "soldier-76", "sombra", "symmetra", "torbjorn", "tracer", "widowmaker", "winston", "wrecking-ball", "zarya", "zenyatta"}

func ValidNamecard(slug string) bool { return slug == "" || slices.Contains(NamecardBanners, slug) }

// UserHeroCatalog maps all 55 official Overwatch heroes (both slug and Chinese
// display name / common variants) to their canonical Chinese display name
// stored in users.heroes_json (design-next 372).
var UserHeroCatalog = []struct{ Slug, Name string }{
	{"dmon", "D.Mon"}, {"domina", "金驭"}, {"doomfist", "末日铁拳"}, {"dva", "D.Va"}, {"hazard", "骇灾"},
	{"junker-queen", "渣客女王"}, {"mauga", "毛加"}, {"orisa", "奥丽莎"}, {"ramattra", "拉玛刹"}, {"reinhardt", "莱因哈特"},
	{"roadhog", "路霸"}, {"sigma", "西格玛"}, {"winston", "温斯顿"}, {"wrecking-ball", "破坏球"}, {"zarya", "查莉娅"},
	{"anran", "安燃"}, {"ashe", "艾什"}, {"bastion", "堡垒"}, {"cassidy", "卡西迪"}, {"doctrine", "血律"},
	{"echo", "回声"}, {"emre", "埃姆雷"}, {"freja", "弗蕾娅"}, {"genji", "源氏"}, {"hanzo", "半藏"},
	{"hudson", "哈德逊"}, {"junkrat", "狂鼠"}, {"mei", "美"}, {"pharah", "法老之鹰"}, {"reaper", "死神"},
	{"shion", "死怨"}, {"sojourn", "索杰恩"}, {"soldier-76", "士兵：76"}, {"sombra", "黑影"}, {"symmetra", "秩序之光"},
	{"torbjorn", "托比昂"}, {"tracer", "猎空"}, {"vendetta", "斩仇"}, {"venture", "探奇"}, {"widowmaker", "黑百合"},
	{"ana", "安娜"}, {"baptiste", "巴蒂斯特"}, {"brigitte", "布丽吉塔"}, {"illari", "伊拉锐"}, {"jetpackcat", "飞天猫"},
	{"juno", "朱诺"}, {"kiriko", "雾子"}, {"lifeweaver", "生命之梭"}, {"lucio", "卢西奥"}, {"mercy", "天使"},
	{"mizuki", "瑞稀"}, {"moira", "莫伊拉"}, {"sierra", "西拉"}, {"wuyang", "无漾"}, {"zenyatta", "禅雅塔"},
}

var userHeroLookup = func() map[string]string {
	m := make(map[string]string, len(UserHeroCatalog)*2+8)
	for _, h := range UserHeroCatalog {
		m[h.Slug] = h.Name
		m[strings.ToLower(h.Name)] = h.Name
		m[h.Name] = h.Name
	}
	m["布里吉塔"] = "布丽吉塔"
	m["士兵76"] = "士兵：76"
	m["士兵:76"] = "士兵：76"
	m["d.va"] = "D.Va"
	m["D.VA"] = "D.Va"
	m["d.mon"] = "D.Mon"
	m["D.MON"] = "D.Mon"
	return m
}()

func CanonicalHeroName(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if name, ok := userHeroLookup[s]; ok {
		return name, true
	}
	name, ok := userHeroLookup[strings.ToLower(s)]
	return name, ok
}

func ValidateUserHeroes(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if strings.TrimSpace(item) == "" {
			continue
		}
		name, ok := CanonicalHeroName(item)
		if !ok {
			return nil, errors.New("请选择列表中的守望先锋英雄。")
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	if len(out) > 3 {
		return nil, errors.New("常用英雄最多选择 3 位。")
	}
	return out, nil
}
func NewModule(svc *Service) *Module { return &Module{svc: svc} }
func NewService(d *db.DB, c clock.Clock, siteURL string, sessions *auth.Store, limiter *api.LimitEnforcer) *Service {
	if c == nil {
		c = clock.System{}
	}
	if sessions == nil {
		sessions = auth.NewStore(d, c)
	}
	return &Service{d: d, clock: c, siteURL: siteURL, sessions: sessions, limiter: limiter, codeGen: generateEmailCode}
}
func (s *Service) SetModeration(m app.ModerationSink)                        { s.mod = m }
func (s *Service) SetMedia(m AvatarUploader)                                 { s.media = m }
func (s *Service) SetFontCSSReader(fn func(context.Context) (string, error)) { s.fontCSSReader = fn }
func (s *Service) baseSiteURL() string {
	return api.If(strings.TrimRight(s.siteURL, "/") != "", strings.TrimRight(s.siteURL, "/"), "https://sjtu.ow-shanghaiuniversity.com")
}
func DerivedRoles(isSJTU, isActive, emailVerified, canSubmitArticle bool) []string {
	role := api.If(isSJTU, RoleSJTU, RoleExternal)
	return api.If(isActive && emailVerified && canSubmitArticle, []string{role, RoleContributor}, []string{role})
}
func CanUse(user *User, feature app.Feature, userRules map[app.Feature]bool, roleRestrictions map[string]map[app.Feature]bool, storedRoles []string) (bool, error) {
	if user == nil || !user.IsActive {
		return false, nil
	}
	if !IsValidFeature(feature) {
		return false, fmt.Errorf("unknown feature: %s", feature)
	}
	if allowed, ok := userRules[feature]; ok {
		return allowed, nil
	}
	for _, r := range append(append([]string(nil), storedRoles...), DerivedRoles(user.IsSJTU, user.IsActive, user.EmailVerified(), true)...) {
		if roleRestrictions[r][feature] {
			return false, nil
		}
	}
	return true, nil
}
func RunsAdmin(user *User, viewer *app.Viewer) bool {
	return user != nil && user.IsActive && viewer != nil && !viewer.Disabled && (viewer.Superuser || viewer.HasCap(CapAdminEnter))
}
func ParseRoles(value string) []string {
	wanted := map[string]bool{}
	for _, code := range strings.Split(value, ",") {
		wanted[strings.TrimSpace(code)] = true
	}
	var out []string
	for _, role := range RoleOrder {
		if wanted[role] {
			out = append(out, role)
		}
	}
	return out
}
func PublicPositions(main, flex string) []string {
	out := []string{}
	if validRole(main) {
		out = append(out, main)
	} else {
		main = ""
	}
	for _, r := range ParseRoles(flex) {
		if r != main {
			out = append(out, r)
		}
	}
	return out
}
func RankStrength(score int) int {
	if score >= emeraldStart && score <= emeraldEnd {
		return score - emeraldStart + 20
	}
	return api.If(score >= 20 && score <= Top500Score, score+5, score)
}
func findTier(score int) *TierDef {
	for i := range TierDefs {
		if score >= TierDefs[i].Start && score < TierDefs[i].Start+5 {
			return &TierDefs[i]
		}
	}
	return nil
}
func DecodeRank(score *int) (string, int, error) {
	if score == nil || *score == Top500Score {
		return api.If(score == nil, "", Top500Tier), 0, nil
	}
	if td := findTier(*score); td != nil {
		return td.Key, 5 - (*score - td.Start), nil
	}
	return "", 0, fmt.Errorf("未知段位分数: %d", *score)
}
func FormatRank(score *int) string {
	if score == nil || *score == Top500Score {
		return api.If(score == nil, UnrankedLabel, Top500Label)
	}
	if td := findTier(*score); td != nil {
		return fmt.Sprintf("%s %d", td.Label, 5-(*score-td.Start))
	}
	return UnrankedLabel
}
func CalculatePublicRanks(gas []GameAccount, showRank bool, now time.Time) PublicRanksResult {
	u := PublicRankInfo{Label: UnrankedLabel}
	if !showRank || len(gas) == 0 {
		return PublicRanksResult{Tank: u, Damage: u, Support: u}
	}
	pick := func(get func(GameAccount) *int) PublicRankInfo {
		var best *int
		var updated time.Time
		for _, ga := range gas {
			if s := get(ga); s != nil && (best == nil || RankStrength(*s) > RankStrength(*best)) {
				best, updated = s, ga.RanksUpdatedAt
			}
		}
		return PublicRankInfo{Score: best, Label: FormatRank(best), IsExpired: best != nil && !updated.IsZero() && now.Sub(updated) > rankExpirationDuration}
	}
	return PublicRanksResult{Tank: pick(func(g GameAccount) *int { return g.RankTank }), Damage: pick(func(g GameAccount) *int { return g.RankDamage }), Support: pick(func(g GameAccount) *int { return g.RankSupport })}
}
func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
func ValidateBattletag(tag string) error {
	tag = strings.TrimSpace(tag)
	name, digits, hasHash := strings.Cut(tag, "#")
	name, digits = strings.TrimSpace(name), strings.TrimSpace(digits)
	l := utf8.RuneCountInString(name)
	var c api.Check
	if c.If(tag == "", errors.New("请填写游戏 ID。")) || c.If(strings.Count(tag, "#") > 1, errors.New("游戏 ID 最多只能包含一个 #。")) || c.If(name == "", errors.New("请填写游戏 ID 名称。")) || c.If(strings.ContainsAny(name, "\r\n\t"), errors.New("游戏 ID 不能包含换行符。")) || c.If(l < 1 || l > 24, errors.New("游戏 ID 名称长度必须是 1 到 24 个字符。")) || c.If(hasHash && (len(digits) < 1 || len(digits) > 8), errors.New("# 后面的数字后缀长度应为 1 到 8 位，不填后缀请不要输入 #。")) || c.If(hasHash && !allDigits(digits), errors.New("# 后面的后缀只能包含数字。")) {
		return c.Err
	}
	return nil
}
func IsCompleteBattletag(tag string) bool {
	tag = strings.TrimSpace(tag)
	if ValidateBattletag(tag) != nil {
		return false
	}
	_, digits, hasHash := strings.Cut(tag, "#")
	digits = strings.TrimSpace(digits)
	return hasHash && len(digits) >= 1 && len(digits) <= 8 && allDigits(digits)
}
func ValidateContact(cType, value string) error {
	t := strings.TrimSpace(value)
	l := utf8.RuneCountInString(t)
	switch cType {
	case ContactQQ:
		return api.If(len(t) < 5 || len(t) > 11 || !allDigits(t), errors.New("QQ 号必须是 5 到 11 位数字。"), nil)
	case ContactWeChat:
		return api.If(l < 6 || l > 20, errors.New("微信号必须是 6 到 20 个字符。"), nil)
	case ContactPhone:
		return api.If(len(t) != 11 || !strings.HasPrefix(t, "1") || !allDigits(t), errors.New("手机号必须是 11 位中国大陆手机号。"), nil)
	case ContactOther:
		return api.If(l < 1 || l > 64, errors.New("其他联系方式最多 64 个字符。"), nil)
	}
	return errors.New("未知的联系方式类型。")
}
func ValidateMotto(motto string) error {
	if motto = strings.TrimSpace(motto); motto == "" {
		return nil
	}
	var c api.Check
	_ = c.If(strings.ContainsAny(motto, "\r\n"), errors.New("个人宣言必须为单行。")) || c.If(utf8.RuneCountInString(motto) > 30, errors.New("个人宣言最多 30 字。")) || c.If(linkInText.MatchString(motto), errors.New("个人宣言里不能放链接。"))
	return c.Err
}
func ValidateNickname(nick string) error {
	l := utf8.RuneCountInString(strings.TrimSpace(nick))
	return api.If(l < 2 || l > 16, errors.New("昵称必须是 2 到 16 个字符。"), nil)
}
func scanUser(row db.Scanner) (*User, error) {
	var u User
	var isSJTU, isActive, isSuperuser, showRank, showContacts int
	var agreedTerms, agreedCB, created, updated, heroesRaw string
	var emailVerified, passwordChanged sql.NullString
	var avatarID sql.NullInt64
	err := row.Scan(&u.ID, &u.Email, &u.EmailNorm, &u.PasswordHash, &u.Nickname, &isSJTU, &agreedTerms, &agreedCB, &emailVerified, &passwordChanged,
		&u.Version, &isActive, &isSuperuser, &u.DeactivationNote, &u.Motto, &u.MainRole, &u.FlexRoles, &showRank, &showContacts, &avatarID, &created, &updated, &u.Namecard, &heroesRaw)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return nil, api.If(errors.Is(err, sql.ErrNoRows), nil, err)
	}
	u.Heroes = decodeStringList(heroesRaw)
	u.IsSJTU, u.IsActive, u.IsSuperuser, u.ShowRank, u.ShowContacts, u.AvatarImageID = isSJTU == 1, isActive == 1, isSuperuser == 1, showRank == 1, showContacts == 1, db.NullInt64(avatarID)
	u.AgreedTermsAt, u.AgreedCrossBorderAt, u.CreatedAt, u.UpdatedAt = db.MustTime(agreedTerms), db.MustTime(agreedCB), db.MustTime(created), db.MustTime(updated)
	u.EmailVerifiedAt, u.PasswordChangedAt = db.NullTime(emailVerified), db.NullTime(passwordChanged)
	return &u, nil
}
func queryUser(ctx context.Context, q db.DBTX, col string, val any) (*User, error) {
	return scanUser(q.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE `+col+`=?`, val))
}
func insertUser(ctx context.Context, tx *db.Tx, u *User) (int64, error) {
	var err error
	u.ID, err = db.InsertID(ctx, tx, `INSERT INTO users (email,email_norm,password_hash,nickname,is_sjtu,agreed_terms_at,agreed_cross_border_at,email_verified_at,password_changed_at,version,is_active,is_superuser,deactivation_note,motto,main_role,flex_roles,show_rank,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.Email, u.EmailNorm, u.PasswordHash, u.Nickname, db.BoolInt(u.IsSJTU), db.FormatUTC(u.AgreedTermsAt), db.FormatUTC(u.AgreedCrossBorderAt), db.TimeArg(u.EmailVerifiedAt), db.TimeArg(u.PasswordChangedAt),
		max(u.Version, 1), db.BoolInt(u.IsActive), db.BoolInt(u.IsSuperuser), u.DeactivationNote, u.Motto, u.MainRole, u.FlexRoles, db.BoolInt(u.ShowRank), db.FormatUTC(u.CreatedAt), db.FormatUTC(u.UpdatedAt))
	return u.ID, err
}
func userRoles(ctx context.Context, q db.DBTX, uid int64) ([]string, error) {
	return db.QueryCol[string](ctx, q, `SELECT role FROM user_roles WHERE user_id=? ORDER BY role`, uid)
}
func featureUserRules(ctx context.Context, q db.DBTX, uid int64) (map[app.Feature]bool, error) {
	rules := map[app.Feature]bool{}
	_, err := db.QueryAll(ctx, q, func(r db.Scanner) (denied int, err error) {
		var feat string
		err = r.Scan(&feat, &denied)
		rules[app.Feature(feat)] = denied == 0
		return denied, err
	}, `SELECT feature,denied FROM feature_user_rules WHERE user_id=?`, uid)
	return rules, err
}
func featureRoleRestrictions(ctx context.Context, q db.DBTX) (map[string]map[app.Feature]bool, error) {
	out := map[string]map[app.Feature]bool{}
	_, err := db.QueryAll(ctx, q, func(r db.Scanner) (_ int, err error) {
		var role, feat string
		err = r.Scan(&role, &feat)
		if out[role] == nil {
			out[role] = map[app.Feature]bool{}
		}
		out[role][app.Feature(feat)] = true
		return 0, err
	}, `SELECT role,feature FROM feature_role_restrictions`)
	return out, err
}
func scanGameAccount(row db.Scanner) (*GameAccount, error) {
	var ga GameAccount
	var tank, damage, support sql.NullInt64
	var stamped, created, updated string
	err := row.Scan(&ga.ID, &ga.UserID, &ga.Battletag, &ga.BattletagNorm, &tank, &damage, &support, &stamped, &created, &updated, &ga.Version)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return nil, api.If(errors.Is(err, sql.ErrNoRows), nil, err)
	}
	ga.RankTank, ga.RankDamage, ga.RankSupport = db.NullInt(tank), db.NullInt(damage), db.NullInt(support)
	ga.RanksUpdatedAt, ga.CreatedAt, ga.UpdatedAt = db.MustTime(stamped), db.MustTime(created), db.MustTime(updated)
	return &ga, nil
}
func LoadGameAccounts(ctx context.Context, q db.DBTX, userIDs []int64) (map[int64][]GameAccount, error) {
	out := map[int64][]GameAccount{}
	ph, args := db.InClause(userIDs)
	if ph == "" {
		return out, nil
	}
	list, err := db.QueryAll(ctx, q, scanGameAccount, `SELECT `+gameAccountCols+` FROM game_accounts WHERE user_id IN (`+ph+`) ORDER BY id`, args...)
	for _, ga := range list {
		if ga != nil {
			out[ga.UserID] = append(out[ga.UserID], *ga)
		}
	}
	return out, err
}
func scanContact(row db.Scanner) (*Contact, error) {
	var c Contact
	var created, updated string
	err := row.Scan(&c.ID, &c.UserID, &c.Type, &c.Value, &created, &updated, &c.Version)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return nil, api.If(errors.Is(err, sql.ErrNoRows), nil, err)
	}
	c.CreatedAt, c.UpdatedAt = db.MustTime(created), db.MustTime(updated)
	return &c, nil
}
func userContacts(ctx context.Context, q db.DBTX, uid int64) ([]Contact, error) {
	return db.QueryAll(ctx, q, func(r db.Scanner) (Contact, error) {
		c, err := scanContact(r)
		if c != nil {
			return *c, err
		}
		return Contact{}, err
	}, `SELECT `+contactCols+` FROM contacts WHERE user_id=? ORDER BY id ASC`, uid)
}
func (m *Module) Routes(r *api.Registry) {
	s := m.svc
	api.Get(r, "/api/auth/verify-email/state", api.Public, func(ctx *app.Ctx, _ struct{}) (CodeFlowState, error) {
		return s.codeFlowState(ctx.Context, "signup", ctx.CodeFlowTokens["signup"])
	})
	api.Get(r, "/api/auth/reset-password/code-state", api.Public, func(ctx *app.Ctx, _ struct{}) (CodeFlowState, error) {
		return s.codeFlowState(ctx.Context, "password_reset", ctx.CodeFlowTokens["password_reset"])
	})
	api.Post(r, "/api/auth/reset-password/verify", api.Public, s.verifyResetCode, api.Limit(api.RLAuthResetPasswordConfirm))
	api.Get(r, "/api/auth/reset-password/state", api.Public, func(ctx *app.Ctx, _ struct{}) (*ResetState, error) {
		return s.passwordResetState(ctx.Context, ctx.ResetToken)
	}, api.Limit(api.RLAuthResetPasswordConfirm))
	api.Post(r, "/api/auth/reset-password/complete", api.Public, s.completeReset, api.Limit(api.RLAuthResetPasswordConfirm))
	api.Post(r, "/api/auth/register", api.Public, s.register, api.Limit(api.RLAuthSignup))
	api.Post(r, "/api/auth/verify-email", api.Public, s.verifyEmail, api.Limit(api.RLAuthVerifyEmail))
	api.Post(r, "/api/auth/resend-code", api.Public, s.resendCode, api.Limit(api.RLAuthResendEmailCode))
	api.Post(r, "/api/auth/reset-password", api.Public, s.resetPassword, api.Limit(api.RLAuthResetPassword))
	api.Post(r, "/api/auth/change-password", api.Member, s.ChangePassword, api.Limit(api.RLAuthChangePassword))
	api.Post(r, "/api/auth/login", api.Public, s.login, api.Limit(api.RLAuthLogin))
	api.Post(r, "/api/auth/reauthenticate", api.Member, s.Reauthenticate, api.Limit(api.RLAuthReauthenticate))
	api.Get(r, "/api/session", api.Public, s.getSession)
	api.Post(r, "/api/auth/logout", api.Member, func(ctx *app.Ctx, _ struct{}) (*ActionOut, error) { return s.Logout(ctx) }, api.NoLimit("退出登录无需限流"))
	api.Get(r, "/api/auth/email/state", api.Member, func(ctx *app.Ctx, _ struct{}) (*EmailState, error) { return s.EmailChangeState(ctx) })
	api.Delete(r, "/api/auth/email/change", api.Member, func(ctx *app.Ctx, _ struct{}) (*ActionOut, error) { return s.CancelEmailChange(ctx) }, api.NoLimit("只删除当前账号的待验证邮箱"))
	api.Post(r, "/api/auth/email/change", api.Member, s.RequestEmailChange, api.Limit(api.RLAuthManageEmail))
	api.Post(r, "/api/auth/email/change/confirm", api.Member, s.ConfirmEmailChange, api.Limit(api.RLAuthManageEmail))
	api.Post(r, "/api/auth/delete-account", api.Member, s.DeleteAccount, api.Limit(api.RLAccountDeleteTry))
	api.Get(r, "/api/me/export", api.Member, func(ctx *app.Ctx, _ struct{}) (*AccountExportData, error) { return s.ExportAccount(ctx) }, api.Limit(api.RLAccountExport))
	api.Get(r, "/api/me/profile", api.Member, func(ctx *app.Ctx, _ struct{}) (*ProfileResult, error) { return s.GetProfile(ctx) })
	api.Patch(r, "/api/me/profile", api.Member, s.UpdateProfile, api.NoLimit("修改个人资料无需限流"))
	api.Post(r, "/api/me/game-accounts", api.Member, s.AddGameAccount, api.NoLimit("绑定游戏ID由上限5个控制"))
	api.Patch(r, "/api/me/game-accounts/{id}", api.Member, s.UpdateGameAccount, api.NoLimit("更新段位无需限流"))
	api.Delete(r, "/api/me/game-accounts/{id}", api.Member, func(ctx *app.Ctx, in api.IDIn) (*ActionOut, error) { return s.DeleteGameAccount(ctx, int64(in.ID)) }, api.NoLimit("删除游戏ID无需限流"))
	api.Post(r, "/api/me/contacts", api.Member, s.AddContact, api.NoLimit("添加联系方式由类型唯一约束控制"))
	api.Patch(r, "/api/me/contacts/{id}", api.Member, s.UpdateContact, api.NoLimit("编辑本人联系方式按版本逐组保存"))
	api.Delete(r, "/api/me/contacts/{id}", api.Member, func(ctx *app.Ctx, in api.IDIn) (*ActionOut, error) { return s.DeleteContact(ctx, int64(in.ID)) }, api.NoLimit("删除联系方式无需限流"))
	api.Get(r, "/api/admin/users/{id}", api.Superuser, s.GetUserDetail, api.Nav("users", "detail"))
	api.Post(r, "/api/admin/users/{id}/deactivate", api.Superuser, s.DeactivateUser, api.NoLimit("管理员停用用户"))
	api.Post(r, "/api/admin/users/{id}/activate", api.Superuser, s.ReactivateUser, api.NoLimit("管理员启用用户"))
	api.Patch(r, "/api/admin/users/{id}/roles", api.Superuser, s.UpdateUserRoles, api.NoLimit("管理员分配角色"))
	api.Post(r, "/api/me/avatar", api.Member, s.uploadAvatar, api.BodyLimit(16<<20), api.Limit(api.RLAvatarUpload))
	api.Delete(r, "/api/me/avatar", api.Member, func(ctx *app.Ctx, _ struct{}) (api.ResultOut, error) { return api.OK(s.RemoveAvatar(ctx)) }, api.NoLimit("移除头像无需限流"))
	s.registerMemberRoutes(r)
}
func (s *Service) getSession(ctx *app.Ctx, in SessionIn) (SessionOut, error) {
	site, err := db.Cached(s.d, "session:site", func() (out SessionSite, err error) {
		return out, s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT site_description,default_share_image_id FROM site_settings WHERE id=1`).Scan(&out.Description, &out.DefaultShareImageID)
	})
	site.URL, site.SocialLogin = s.siteURL, s.oidcLogin != nil
	var cssPath string
	if s.fontCSSReader != nil {
		db.Assign(&err, &cssPath, func() (string, error) { return s.fontCSSReader(ctx.Context) })
	}
	if err != nil || ctx.Viewer == nil || ctx.Viewer.Disabled || ctx.Viewer.ID == 0 {
		return SessionOut{FontCSSPath: cssPath, Site: site}, err
	}
	u, err := queryUser(ctx.Context, s.d.ReadPool(), "id", ctx.Viewer.ID)
	if err != nil || u == nil || !u.IsActive {
		return SessionOut{FontCSSPath: cssPath, Site: site}, err
	}
	caps, personal, notice := make([]string, 0, len(ctx.Viewer.Caps)), PersonalContext{}, ""
	for c := range ctx.Viewer.Caps {
		caps = append(caps, string(c))
	}
	db.Assign(&err, &personal, func() (PersonalContext, error) { return s.personalContext(ctx, u) })
	if !in.Refresh {
		db.Assign(&err, &notice, func() (string, error) { return s.sessions.PopNotice(ctx.Context, ctx.SessionToken) })
	}
	return SessionOut{
		Site: site, Flash: notice, FontCSSPath: cssPath,
		User: &SessionUser{PersonalContext: personal, ID: u.ID, Nickname: u.Nickname, Email: visibleAccountEmail(u.Email), Admin: RunsAdmin(u, ctx.Viewer), Superuser: u.IsSuperuser || ctx.Viewer.Superuser, Caps: caps, EmailVerified: ctx.Viewer.EmailVerified, IsSJTU: u.IsSJTU, CanSubmitArticle: ctx.Viewer.CanUse(FeatureArticleSubmit), CanComment: ctx.Viewer.CanUse(FeatureArticleComment), SocialOnly: !auth.IsUsable(u.PasswordHash) && s.oidcLogin != nil},
	}, err
}
func (s *Service) ConfigureOIDC(ctx context.Context, issuer, clientID, secret string) error {
	if issuer == "" && clientID == "" && secret == "" {
		return nil
	}
	origin, err := url.Parse(issuer)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || clientID == "" || secret == "" {
		return errors.New("OIDC 配置不完整或发行地址无效")
	}
	hc := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, hc), issuer)
	if err != nil {
		return errors.New("无法获取登录提供方配置")
	}
	ep := provider.Endpoint()
	for _, raw := range []string{ep.AuthURL, ep.TokenURL} {
		if v, err := url.Parse(raw); err != nil || v.Scheme != "https" || v.Host != origin.Host || v.User != nil {
			return errors.New("登录提供方地址不匹配")
		}
	}
	s.oidcLogin = &oidcLogin{
		http: hc, issuer: issuer,
		config: oauth2.Config{ClientID: clientID, ClientSecret: secret, Endpoint: ep, RedirectURL: strings.TrimRight(s.siteURL, "/") + oidcCallback, Scopes: []string{oidc.ScopeOpenID, "profile", "email"}},
		verify: provider.Verifier(&oidc.Config{ClientID: clientID, SupportedSigningAlgs: []string{oidc.RS256}}),
	}
	return nil
}
func (s *Service) OIDCRoutes(r *api.Registry) {
	if s.oidcLogin != nil {
		limits := []api.LimitDecl{api.RLAuthLogin}
		api.Raw(r, http.MethodPost, oidcStart, limits, s.startOIDC)
		api.Raw(r, http.MethodGet, oidcCallback, limits, s.finishOIDC)
	}
}
func oidcNext(raw string) string {
	v, err := url.Parse(raw)
	if err != nil || v.IsAbs() || v.Host != "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(v.Path, "//") ||
		strings.ContainsAny(v.Path, "\\ \t\r\n") || strings.IndexFunc(v.Path, unicode.IsControl) >= 0 ||
		strings.HasPrefix(v.Path, "/api/auth/") || strings.HasPrefix(v.Path, "/accounts/login") || strings.HasPrefix(v.Path, "/accounts/signup") {
		return "/"
	}
	return raw
}
func oidcStateCookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: "__Host-ow_oidc", Value: value, Path: "/", MaxAge: age, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
}
func randToken32() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func visibleAccountEmail(email string) string {
	return api.If(strings.HasSuffix(email, "@accounts.ow.invalid"), "", email)
}
func (s *Service) startOIDC(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	api.SetHeaders(w, "Cache-Control", "no-store", "Referrer-Policy", "no-referrer")
	fail := func() { http.Redirect(w, r, oidcError, http.StatusSeeOther) }
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if r.ParseForm() != nil {
		fail()
		return
	}
	provider, sessionHash := r.PostForm.Get("provider"), ""
	var opts []oauth2.AuthCodeOption
	if r.PostForm.Get("mode") == "reauth" {
		tok := auth.TokenFromRequest(r)
		if sess, err := s.sessions.Lookup(ctx, tok); err != nil || sess == nil {
			fail()
			return
		}
		sessionHash, opts = sha256Hex(tok), append(opts, oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("max_age", "0"))
	} else if r.PostForm.Get("agree") != "yes" || (provider != "wechat" && provider != "google" && provider != "github") {
		fail()
		return
	} else {
		opts = append(opts, oauth2.SetAuthURLParam("provider_hint", provider))
	}
	state, nonce, verifier, expiry := randToken32(), randToken32(), oauth2.GenerateVerifier(), s.clock.Now().Add(oidcFlowTTL).Unix()
	if s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		st := tx.Step(ctx)
		st.Exec("DELETE FROM oidc_flows WHERE expires_at <= ?", s.clock.Now().Unix())
		st.Exec(`INSERT INTO oidc_flows(state_hash,nonce,verifier,next_path,session_hash,expires_at) VALUES (?,?,?,?,?,?)`, sha256Hex(state), nonce, verifier, oidcNext(r.PostForm.Get("next")), sessionHash, expiry)
		return st.Err
	}) != nil {
		fail()
		return
	}
	oidcStateCookie(w, state, int(oidcFlowTTL.Seconds()))
	target := s.oidcLogin.config.AuthCodeURL(state, append(opts, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))...)
	if r.Header.Get("Accept") == "application/json" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"url": target})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html><html lang="zh-Hans"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>继续登录 · SJTU-OW</title><p><a href="` + template.HTMLEscapeString(target) + `">继续登录</a></p></html>`))
}
func (s *Service) finishOIDC(w http.ResponseWriter, r *http.Request) {
	ctx := oidc.ClientContext(r.Context(), s.oidcLogin.http)
	api.SetHeaders(w, "Cache-Control", "no-store", "Referrer-Policy", "no-referrer")
	fail := func() { http.Redirect(w, r, oidcError, http.StatusSeeOther) }
	cookie, err := r.Cookie("__Host-ow_oidc")
	state, code := r.URL.Query().Get("state"), r.URL.Query().Get("code")
	if err != nil || len(state) != 43 || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) != 1 {
		fail()
		return
	}
	oidcStateCookie(w, "", -1)
	nonce, verifier, next, sessionHash, expires := "", "", "", "", int64(0)
	if s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		return tx.QueryRowContext(ctx, `DELETE FROM oidc_flows WHERE state_hash=? AND expires_at>? RETURNING nonce,verifier,next_path,session_hash,expires_at`, sha256Hex(state), s.clock.Now().Unix()).Scan(&nonce, &verifier, &next, &sessionHash, &expires)
	}) != nil || code == "" || len(code) > 2048 {
		fail()
		return
	}
	token, err := s.oidcLogin.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	var idToken *oidc.IDToken
	if err == nil {
		raw, _ := token.Extra("id_token").(string)
		idToken, err = s.oidcLogin.verify.Verify(ctx, raw)
	}
	var claims oidcClaims
	if err != nil || idToken.Nonce != nonce || idToken.Subject == "" || len(idToken.Subject) > 256 || idToken.Claims(&claims) != nil {
		fail()
		return
	}
	if sessionHash != "" {
		rawTok, userID := auth.TokenFromRequest(r), int64(0)
		sess, err := s.sessions.Lookup(ctx, rawTok)
		if subtle.ConstantTimeCompare([]byte(sessionHash), []byte(sha256Hex(rawTok))) != 1 || claims.AuthTime < expires-int64(oidcFlowTTL.Seconds()) || claims.AuthTime > s.clock.Now().Add(time.Minute).Unix() || err != nil || sess == nil || s.d.ReadPool().QueryRowContext(ctx, "SELECT user_id FROM oidc_identities WHERE issuer=? AND subject=?", idToken.Issuer, idToken.Subject).Scan(&userID) != nil || sess.UserID != userID || s.sessions.MarkReauth(ctx, rawTok) != nil {
			fail()
			return
		}
		http.Redirect(w, r, oidcNext(next), http.StatusSeeOther)
		return
	}
	userID, err := s.oidcAccount(ctx, idToken.Issuer, idToken.Subject, claims)
	var sessTok string
	db.Assign(&err, &sessTok, func() (string, error) { return s.sessions.CreateLoginWithNotice(ctx, userID, "") })
	if err != nil {
		fail()
		return
	}
	auth.SetCookie(w, sessTok, true)
	http.Redirect(w, r, oidcNext(next), http.StatusSeeOther)
}
func (s *Service) oidcAccount(ctx context.Context, issuer, subject string, claims oidcClaims) (int64, error) {
	var id int64
	return id, s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT user_id FROM oidc_identities WHERE issuer=? AND subject=?", issuer, subject).Scan(&id); !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		email, suffix := "", sha256Hex(issuer+"\x00"+subject)
		if claims.EmailVerified && len(claims.Email) <= 320 {
			if addr, err := netmail.ParseAddress(claims.Email); err == nil && addr.Address == claims.Email && !strings.HasSuffix(NormalizeEmail(claims.Email), ".invalid") {
				if existing, err := queryUser(ctx, tx, "email_norm", NormalizeEmail(claims.Email)); err != nil {
					return err
				} else if existing == nil {
					email = claims.Email
				}
			}
		}
		if email == "" {
			email = suffix + "@accounts.ow.invalid"
		}
		nick := api.If(strings.TrimSpace(claims.Name) != "", strings.TrimSpace(claims.Name), strings.TrimSpace(claims.DisplayName))
		runes := []rune(strings.Map(func(r rune) rune { return api.If(unicode.IsControl(r), rune(-1), r) }, nick))
		if len(runes) > 16 {
			runes = runes[:16]
		}
		if nick = strings.TrimSpace(string(runes)); utf8.RuneCountInString(nick) < 2 {
			nick = "选手" + suffix[:6]
		}
		now := s.clock.Now().UTC()
		var err error
		if id, err = insertUser(ctx, tx, &User{Email: email, EmailNorm: NormalizeEmail(email), PasswordHash: "!", Nickname: nick, IsActive: true, ShowRank: true, EmailVerifiedAt: &now, AgreedTermsAt: now, AgreedCrossBorderAt: now, CreatedAt: now, UpdatedAt: now}); err != nil {
			return err
		}
		return db.Exec(ctx, tx, "INSERT INTO oidc_identities(issuer,subject,user_id) VALUES(?,?,?)", issuer, subject, id)
	})
}
func validateEmail(raw string) bool {
	if raw = strings.TrimSpace(raw); len(raw) < 3 || len(raw) > 254 {
		return false
	}
	addr, err := netmail.ParseAddress(raw)
	local, domain, ok := strings.Cut(raw, "@")
	return err == nil && addr.Address == raw && ok && local != "" && domain != "" && !strings.Contains(domain, "@") && strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}
func checkEmailField(f api.FieldErrors, raw string) string {
	trimmed := strings.TrimSpace(raw)
	_ = f.AddIf(trimmed == "", "email", "请输入邮箱地址。") || f.AddIf(!validateEmail(trimmed), "email", "请输入有效的邮箱地址。")
	return trimmed
}
func generateEmailCode() (string, string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	return code, sha256Hex(code), nil
}
func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
func resetTokenHash(token string) string {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func issueEmailCodeTx(ctx context.Context, tx *db.Tx, purpose, emailNorm, codeHash string, now, expires time.Time) error {
	st := tx.Step(ctx)
	st.Exec(`DELETE FROM email_codes WHERE purpose=? AND email_norm=?`, purpose, emailNorm)
	st.Exec(`INSERT INTO email_codes (purpose,email_norm,code_hash,attempts,created_at,expires_at) VALUES (?,?,?,0,?,?)`, purpose, emailNorm, codeHash, db.FormatUTC(now), db.FormatUTC(expires))
	return st.Err
}
func clearResetCodesTx(ctx context.Context, tx *db.Tx, emailNorm string) error {
	return db.Exec(ctx, tx, `DELETE FROM email_codes WHERE email_norm=? AND purpose IN ('password_reset',?)`, emailNorm, resetGrantPurpose)
}
func getLatestEmailCode(ctx context.Context, q db.DBTX, purpose, emailNorm string) (*EmailCode, error) {
	return db.QueryOpt(ctx, q, func(r db.Scanner) (c EmailCode, err error) {
		var created, expires string
		err = r.Scan(&c.ID, &c.Purpose, &c.EmailNorm, &c.CodeHash, &c.Attempts, &created, &expires)
		c.CreatedAt, c.ExpiresAt = db.MustTime(created), db.MustTime(expires)
		return c, err
	}, `SELECT id,purpose,email_norm,code_hash,attempts,created_at,expires_at FROM email_codes WHERE purpose=? AND email_norm=? ORDER BY id DESC LIMIT 1`, purpose, emailNorm)
}
func scanEmailChange(row db.Scanner) (*EmailChange, error) {
	var ec EmailChange
	var created, expires string
	err := row.Scan(&ec.UserID, &ec.NewEmail, &ec.NewEmailNorm, &ec.CodeHash, &ec.Attempts, &created, &expires)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return nil, api.If(errors.Is(err, sql.ErrNoRows), nil, err)
	}
	ec.CreatedAt, ec.ExpiresAt = db.MustTime(created), db.MustTime(expires)
	return &ec, nil
}
func (s *Service) allowEmailLimit(ctx context.Context, emailNorm string, rule api.LimitDecl) error {
	if s.limiter == nil {
		return nil
	}
	retry, ok, err := s.limiter.Allow(ctx, "email:"+emailNorm, rule)
	return api.If[error](err == nil && !ok, api.TooManyRequests(retry), err)
}
func (s *Service) startCodeFlow(ctx *app.Ctx, purpose, email string) error {
	token, ttl, now := randToken32(), api.If(purpose == "password_reset", 3*time.Minute, 15*time.Minute), s.clock.Now().UTC()
	expires := now.Add(ttl)
	if err := s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		st := tx.Step(c)
		if oldHash := resetTokenHash(ctx.CodeFlowTokens[purpose]); oldHash != "" {
			st.Exec("DELETE FROM account_code_flows WHERE token_hash=? AND purpose=?", oldHash, purpose)
		}
		st.Exec(`INSERT INTO account_code_flows(token_hash,purpose,email_norm,created_at,expires_at) VALUES(?,?,?,?,?)`, resetTokenHash(token), purpose, NormalizeEmail(email), db.FormatUTC(now), db.FormatUTC(expires))
		return st.Err
	}); err != nil {
		return err
	}
	ctx.SetCodeFlowCookie(purpose, token, expires)
	return nil
}
func (s *Service) codeFlowState(ctx context.Context, purpose, token string) (CodeFlowState, error) {
	hash, email := resetTokenHash(token), ""
	if hash == "" {
		return CodeFlowState{}, nil
	}
	err := s.d.ReadPool().QueryRowContext(ctx, `SELECT email_norm FROM account_code_flows WHERE token_hash=? AND purpose=? AND closed=0 AND attempts<3 AND expires_at>?`, hash, purpose, db.FormatUTC(s.clock.Now())).Scan(&email)
	return CodeFlowState{Active: err == nil, Email: email}, api.If(errors.Is(err, sql.ErrNoRows), nil, err)
}
func reserveCodeFlow(ctx context.Context, tx *db.Tx, purpose, email, token string, now time.Time) (bool, error) {
	if token == "" {
		return true, nil
	}
	if hash := resetTokenHash(token); hash != "" {
		n, err := db.ExecRows(ctx, tx, `UPDATE account_code_flows SET attempts=attempts+1,closed=CASE WHEN attempts+1>=3 THEN 1 ELSE 0 END WHERE token_hash=? AND purpose=? AND email_norm=? AND closed=0 AND attempts<3 AND expires_at>?`, hash, purpose, email, db.FormatUTC(now))
		return n == 1, err
	}
	return false, nil
}
func closeCodeFlow(ctx context.Context, tx *db.Tx, purpose, token string) error {
	if token == "" {
		return nil
	}
	return db.Exec(ctx, tx, "UPDATE account_code_flows SET closed=1 WHERE token_hash=? AND purpose=?", resetTokenHash(token), purpose)
}
func (s *Service) CleanupCodeFlows(ctx context.Context, now time.Time) (count int64, err error) {
	return count, s.d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error {
		count, err = db.ExecRows(c, tx, "DELETE FROM account_code_flows WHERE expires_at<=?", db.FormatUTC(now))
		return err
	})
}
func matchEmailCodeTx(ctx context.Context, tx *db.Tx, purpose, emailNorm, code string, now time.Time) (*EmailCode, bool, error) {
	c, err := getLatestEmailCode(ctx, tx, purpose, emailNorm)
	if err != nil || c == nil || !now.Before(c.ExpiresAt) || c.Attempts >= 3 {
		return nil, false, err
	}
	if subtle.ConstantTimeCompare([]byte(sha256Hex(code)), []byte(c.CodeHash)) != 1 {
		return nil, false, db.Exec(ctx, tx, api.If(c.Attempts+1 >= 3, `DELETE FROM email_codes WHERE id=?`, `UPDATE email_codes SET attempts=attempts+1 WHERE id=?`), c.ID)
	}
	return c, true, nil
}
func (s *Service) sendCodeTx(ctx context.Context, purpose string, ttl time.Duration, emailNorm string, to mail.Person, letter mail.Letter, before func(context.Context, *db.Tx) error) error {
	code, codeHash, err := s.codeGen()
	if err != nil {
		return err
	}
	now, siteURL := s.clock.Now().UTC(), s.baseSiteURL()
	letter.Code = code
	return s.d.WriteTx(ctx, func(c context.Context, tx *db.Tx) error {
		st := tx.Step(c)
		if before != nil {
			st.Do(func() error { return before(c, tx) })
		}
		st.Do(func() error { return issueEmailCodeTx(c, tx, purpose, emailNorm, codeHash, now, now.Add(ttl)) })
		st.Do(func() error { _, err := mail.Send(c, tx, nil, siteURL, letter, []mail.Person{to}, now); return err })
		return st.Err
	})
}
func (s *Service) register(ctx *app.Ctx, in RegisterInput) (*EmailActionOut, error) {
	f := api.FieldErrors{}
	email, nick := checkEmailField(f, in.Email), strings.TrimSpace(in.Nickname)
	rl, pwdErrs := utf8.RuneCountInString(nick), auth.Validate(in.Password, email, nick)
	_ = f.AddIf(nick == "", "nickname", "请输入昵称。") || f.AddIf(rl < 2 || rl > 16, "nickname", "昵称长度需在 2 到 16 个字符之间。")
	_ = f.AddIf(in.Password == "", "password", "请输入密码。") || f.AddIf(len(pwdErrs) > 0, "password", pwdErrs...)
	_ = f.AddIf(in.ConfirmPassword == "", "confirm_password", "请再次输入密码。") || f.AddIf(in.ConfirmPassword != in.Password, "confirm_password", "每次输入的密码必须相同。")
	f.AddIf(in.IsSJTU == nil, "is_sjtu", "请选择是否来自上海交通大学。")
	f.AddIf(!in.AgreeTerms, "agree_terms", "请阅读并同意用户协议和隐私政策。")
	if err := f.Err(); err != nil {
		return nil, err
	}
	pwdHash, err := auth.Hash(ctx.Context, in.Password)
	code, codeHash := "", ""
	if err == nil {
		code, codeHash, err = s.codeGen()
	}
	emailNorm, now, siteURL := strings.ToLower(email), s.clock.Now().UTC(), s.baseSiteURL()
	db.Run(&err, func() error {
		return s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
			existing, err := queryUser(c, tx, "email_norm", emailNorm)
			if err != nil || existing != nil {
				if err == nil {
					_, err = mail.Send(c, tx, nil, siteURL, mail.Letter{Subject: "这个邮箱已经注册过", Lead: fmt.Sprintf("有人用这个邮箱（%s）在 SJTU-OW 注册，但它已经注册过了，所以没有新建账号。", email), Paragraphs: []string{"如果你是本人，只是忘了注册过，可以直接找回密码："}, Action: []string{"找回密码", siteURL + "/accounts/password/reset/"}, Note: "如果不是你本人的操作，请忽略这封邮件，你的账号不受影响。", Reason: "你收到这封邮件，是因为有人在本站填写了这个邮箱。"}, []mail.Person{{Address: email, Name: existing.Nickname}}, now)
				}
				return err
			}
			st := tx.Step(c)
			st.Do(func() error {
				_, err := insertUser(c, tx, &User{Email: email, EmailNorm: emailNorm, PasswordHash: pwdHash, Nickname: nick, IsSJTU: *in.IsSJTU, AgreedTermsAt: now, AgreedCrossBorderAt: now, PasswordChangedAt: &now, Version: 1, IsActive: true, ShowRank: true, CreatedAt: now, UpdatedAt: now})
				return err
			})
			st.Do(func() error {
				return issueEmailCodeTx(c, tx, "signup", emailNorm, codeHash, now, now.Add(15*time.Minute))
			})
			st.Do(func() error {
				_, err := mail.Send(c, tx, nil, siteURL, mail.Letter{Subject: "邮箱验证码", Lead: "你正在注册 SJTU-OW，或者给账号换一个邮箱。请在页面上输入下面的验证码：", Code: code, Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在本站填写了这个邮箱。"}, []mail.Person{{Address: email, Name: nick}}, now)
				return err
			})
			return st.Err
		})
	})
	if err != nil {
		return nil, err
	}
	return &EmailActionOut{Email: email, Message: "验证码已发送至你的邮箱，15 分钟内有效。"}, s.startCodeFlow(ctx, "signup", email)
}
func (s *Service) resendCode(ctx *app.Ctx, in ResendCodeInput) (*EmailActionOut, error) {
	f := api.FieldErrors{}
	email := checkEmailField(f, in.Email)
	err, emailNorm := f.Err(), strings.ToLower(email)
	db.Run(&err, func() error { return s.allowEmailLimit(ctx.Context, emailNorm, api.RLAuthResendEmailCodeKey) })
	var u *User
	db.Assign(&err, &u, func() (*User, error) { return queryUser(ctx.Context, s.d.ReadPool(), "email_norm", emailNorm) })
	if err == nil && u != nil && u.IsActive {
		if u.EmailVerifiedAt != nil {
			siteURL, now := s.baseSiteURL(), s.clock.Now().UTC()
			err = s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
				_, err := mail.Send(c, tx, nil, siteURL, mail.Letter{Subject: "你的邮箱已完成验证", Lead: "有人在 SJTU-OW 尝试为这个邮箱重新发送验证码，但该邮箱此前已经完成了验证，无需再次验证。", Action: []string{"登录账号", siteURL + "/accounts/login/"}, Note: "如果你忘记了密码，可以通过找回密码重新设置。如果这不是你本人的操作，请忽略这封邮件，你的账号很安全。", Reason: "你收到这封邮件，是因为有人在 SJTU-OW 尝试重新发送邮箱验证码。"}, []mail.Person{{Address: u.Email, Name: u.Nickname}}, now)
				return err
			})
		} else {
			err = s.sendCodeTx(ctx.Context, "signup", 15*time.Minute, emailNorm, mail.Person{Address: u.Email, Name: u.Nickname}, mail.Letter{Subject: "邮箱验证码", Lead: "你的 SJTU-OW 邮箱验证码如下：", Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在 SJTU-OW 申请重新发送邮箱验证码。"}, nil)
		}
	}
	if err != nil {
		return nil, err
	}
	return &EmailActionOut{Email: email, Message: "验证码已发送至你的邮箱，15 分钟内有效。"}, s.startCodeFlow(ctx, "signup", email)
}
func (s *Service) verifyEmail(ctx *app.Ctx, in VerifyEmailInput) (ActionOut, error) {
	f := api.FieldErrors{}
	email, code := checkEmailField(f, in.Email), strings.TrimSpace(in.Code)
	f.AddIf(code == "", "code", "请输入验证码。")
	if err := f.Err(); err != nil {
		return ActionOut{}, err
	}
	emailNorm, now, flow, codeOK := strings.ToLower(email), s.clock.Now().UTC(), ctx.CodeFlowTokens["signup"], false
	var userID int64
	if err := s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		if active, err := reserveCodeFlow(c, tx, "signup", emailNorm, flow, now); err != nil || !active {
			return err
		}
		u, err := queryUser(c, tx, "email_norm", emailNorm)
		if err != nil || u == nil {
			return err
		}
		if _, ok, err := matchEmailCodeTx(c, tx, "signup", emailNorm, code, now); err != nil || !ok {
			return err
		}
		ts := db.FormatUTC(now)
		st := tx.Step(c)
		st.Exec(`UPDATE users SET email_verified_at=?,updated_at=? WHERE id=?`, ts, ts, u.ID)
		st.Exec(`DELETE FROM email_codes WHERE purpose='signup' AND email_norm=?`, emailNorm)
		st.Do(func() error { return closeCodeFlow(c, tx, "signup", flow) })
		userID, codeOK = u.ID, st.Err == nil
		return st.Err
	}); err != nil || !codeOK {
		return ActionOut{}, api.ErrOr(err, errBadCode)
	}
	tok, err := s.sessions.CreateLoginWithNotice(ctx.Context, userID, "欢迎加入社区！先在这里补全游戏 ID 和联系方式，就能报名社区活动了。")
	if err == nil {
		ctx.SetSessionCookie(tok)
	}
	return ActionOut{Result: "ok", Message: "邮箱验证成功。接下来补全游戏 ID 和联系方式，就能报名活动了。"}, err
}
func (s *Service) login(ctx *app.Ctx, in LoginInput) (ActionOut, error) {
	f := api.FieldErrors{}
	email := checkEmailField(f, in.Email)
	f.AddIf(in.Password == "", "password", "请输入密码。")
	if err := f.Err(); err != nil {
		return ActionOut{}, err
	}
	emailNorm := strings.ToLower(email)
	if s.limiter != nil {
		if n, retry, err := s.limiter.Count(ctx.Context, "email:"+emailNorm, api.RLAuthLoginFailedKey); err == nil && n >= int64(api.RLAuthLoginFailedKey.N) {
			return ActionOut{}, api.TooManyRequests(retry)
		}
	}
	u, err := queryUser(ctx.Context, s.d.ReadPool(), "email_norm", emailNorm)
	if err != nil {
		return ActionOut{}, err
	}
	targetHash := ""
	if u != nil {
		targetHash = u.PasswordHash
	}
	ok, upgrade, err := auth.Verify(ctx.Context, targetHash, in.Password)
	if err != nil {
		return ActionOut{}, err
	}
	if u == nil || !ok {
		if s.limiter != nil {
			_, _, _ = s.limiter.Allow(ctx.Context, "email:"+emailNorm, api.RLAuthLoginFailedKey)
		}
		return ActionOut{}, api.Unauthorized("邮箱或密码不正确。")
	}
	if !u.IsActive {
		return ActionOut{}, api.NewErr(http.StatusForbidden, "account_disabled", "这个账号已被停用，有疑问请联系管理员。")
	}
	if u.EmailVerifiedAt == nil {
		if err := s.sendCodeTx(ctx.Context, "signup", 15*time.Minute, emailNorm, mail.Person{Address: u.Email, Name: u.Nickname}, mail.Letter{Subject: "邮箱验证码", Lead: "有人用这个邮箱登录 SJTU-OW，但它还没有验证过。请输入下面的验证码完成验证：", Note: "验证码 15 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，不会有任何变化。", Reason: "你收到这封邮件，是因为有人在本站用这个邮箱登录。"}, nil); err != nil {
			return ActionOut{}, err
		}
		return ActionOut{Result: "verify_required", Message: "这个邮箱还没验证过，新的验证码已发到邮箱。"}, s.startCodeFlow(ctx, "signup", in.Email)
	}
	if upgrade {
		newHash, err := auth.Hash(ctx.Context, in.Password)
		ts := db.FormatUTC(s.clock.Now().UTC())
		db.Run(&err, func() error {
			return s.d.ExecTx(ctx.Context, `UPDATE users SET password_hash=?,password_changed_at=?,updated_at=? WHERE id=?`, newHash, ts, ts, u.ID)
		})
		if err != nil {
			return ActionOut{}, err
		}
	}
	tok, err := s.sessions.CreateLoginWithNotice(ctx.Context, u.ID, "")
	if err == nil {
		ctx.SetSessionCookie(tok)
	}
	return ActionOut{Result: "ok"}, err
}
func (s *Service) resetPassword(ctx *app.Ctx, in ResetPasswordInput) (*EmailActionOut, error) {
	f := api.FieldErrors{}
	email := checkEmailField(f, in.Email)
	err, emailNorm := f.Err(), strings.ToLower(email)
	db.Run(&err, func() error { return s.allowEmailLimit(ctx.Context, emailNorm, api.RLAuthResetPasswordKey) })
	var u *User
	db.Assign(&err, &u, func() (*User, error) { return queryUser(ctx.Context, s.d.ReadPool(), "email_norm", emailNorm) })
	if err == nil {
		if u == nil {
			siteURL, now := s.baseSiteURL(), s.clock.Now().UTC()
			err = s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
				_, err := mail.Send(c, tx, nil, siteURL, mail.Letter{Subject: "这个邮箱还没有注册", Lead: "有人用这个邮箱在 SJTU-OW 申请了账号操作（比如找回密码），但这个邮箱还没有注册过。", Paragraphs: []string{"如果不是你本人的操作，请忽略这封邮件。想加入的话，可以用这个邮箱注册："}, Action: []string{"注册", siteURL + "/accounts/signup/"}, Note: "如果这不是你本人的操作，请忽略这封邮件。", Reason: "你收到这封邮件，是因为有人在本站填写了这个邮箱。"}, []mail.Person{{Address: email}}, now)
				return err
			})
		} else if u.IsActive {
			err = s.sendCodeTx(ctx.Context, "password_reset", 3*time.Minute, emailNorm, mail.Person{Address: u.Email, Name: u.Nickname}, mail.Letter{Subject: "找回密码验证码", Lead: "你正在重置 SJTU-OW 账号的密码。请在页面上输入下面的验证码：", Note: "验证码 3 分钟内有效。如果这不是你本人的操作，请忽略这封邮件，你的密码不会改变。", Reason: "你收到这封邮件，是因为有人用这个邮箱申请了找回密码。"}, func(c context.Context, tx *db.Tx) error { return clearResetCodesTx(c, tx, emailNorm) })
		}
	}
	if err != nil {
		return nil, err
	}
	return &EmailActionOut{Email: email, Message: "如果该邮箱已注册，我们已向其发送了找回密码验证码。"}, s.startCodeFlow(ctx, "password_reset", email)
}
func (s *Service) verifyResetCode(ctx *app.Ctx, in ResetCodeInput) (ActionOut, error) {
	email, code := NormalizeEmail(in.Email), strings.TrimSpace(in.Code)
	f := api.FieldErrors{}
	f.AddIf(!validateEmail(email), "email", "请输入有效的邮箱地址。")
	f.AddIf(code == "", "code", "请输入验证码。")
	if err := f.Err(); err != nil {
		return ActionOut{}, err
	}
	token, now, flow, passed := randToken32(), s.clock.Now().UTC(), ctx.CodeFlowTokens["password_reset"], false
	var expiry time.Time
	if err := s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		if active, err := reserveCodeFlow(c, tx, "password_reset", email, flow, now); err != nil || !active {
			return err
		}
		u, err := queryUser(c, tx, "email_norm", email)
		if err != nil || u == nil || !u.IsActive {
			return err
		}
		ec, ok, err := matchEmailCodeTx(c, tx, "password_reset", email, code, now)
		if err != nil || !ok {
			return err
		}
		st := tx.Step(c)
		st.Do(func() error { return clearResetCodesTx(c, tx, email) })
		st.Do(func() error {
			return issueEmailCodeTx(c, tx, resetGrantPurpose, email, resetTokenHash(token), now, ec.ExpiresAt)
		})
		st.Do(func() error { return closeCodeFlow(c, tx, "password_reset", flow) })
		passed, expiry = st.Err == nil, ec.ExpiresAt
		return st.Err
	}); err != nil || !passed {
		return ActionOut{}, api.ErrOr(err, errBadCode)
	}
	ctx.SetResetCookie(token, expiry)
	return ActionOut{Result: "ok", Message: "请设置新密码。"}, nil
}
func (s *Service) passwordResetState(ctx context.Context, token string) (*ResetState, error) {
	hash, email := resetTokenHash(token), ""
	if hash == "" {
		return &ResetState{}, nil
	}
	err := s.d.ReadPool().QueryRowContext(ctx, `SELECT u.email FROM email_codes c JOIN users u ON u.email_norm=c.email_norm WHERE c.purpose=? AND c.code_hash=? AND c.expires_at>? AND u.is_active=1`, resetGrantPurpose, hash, db.FormatUTC(s.clock.Now())).Scan(&email)
	return &ResetState{Verified: err == nil, Email: email}, api.If(errors.Is(err, sql.ErrNoRows), nil, err)
}
func (s *Service) completeReset(ctx *app.Ctx, in CompleteResetInput) (*ResetPasswordConfirmResult, error) {
	state, err := s.passwordResetState(ctx.Context, ctx.ResetToken)
	if err != nil || !state.Verified {
		return nil, api.ErrOr(err, errBadCode)
	}
	f, pwdErrs := api.FieldErrors{}, auth.Validate(in.Password, state.Email, "")
	_ = f.AddIf(in.Password == "", "password", "请输入新密码。") || f.AddIf(len(pwdErrs) > 0, "password", pwdErrs...)
	f.AddIf(in.Password != in.ConfirmPassword, "confirm_password", "每次输入的密码必须相同。")
	if err := f.Err(); err != nil {
		return nil, err
	}
	pwdHash, err := auth.Hash(ctx.Context, in.Password)
	now, passed := s.clock.Now().UTC(), false
	db.Run(&err, func() error {
		return s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
			u, err := queryUser(c, tx, "email_norm", NormalizeEmail(state.Email))
			if err != nil || u == nil || !u.IsActive {
				return err
			}
			grant, err := getLatestEmailCode(c, tx, resetGrantPurpose, u.EmailNorm)
			if err != nil || grant == nil || !now.Before(grant.ExpiresAt) || subtle.ConstantTimeCompare([]byte(grant.CodeHash), []byte(resetTokenHash(ctx.ResetToken))) != 1 {
				return err
			}
			ts := db.FormatUTC(now)
			st := tx.Step(c)
			st.Exec(`UPDATE users SET password_hash=?,password_changed_at=?,email_verified_at=COALESCE(email_verified_at,?),updated_at=? WHERE id=?`, pwdHash, ts, ts, ts, u.ID)
			st.Do(func() error { return clearResetCodesTx(c, tx, u.EmailNorm) })
			st.Do(func() error { return s.sessions.DeleteAllTx(c, tx, u.ID) })
			passed = st.Err == nil
			return st.Err
		})
	})
	if err != nil || !passed {
		return nil, api.ErrOr(err, errBadCode)
	}
	ctx.ClearResetCookie()
	ctx.ClearSessionCookie()
	return &ResetPasswordConfirmResult{Result: "ok", Message: "密码重置成功，请使用新密码登录。"}, nil
}
func (s *Service) ChangePassword(ctx *app.Ctx, in ChangePasswordInput) (*ActionOut, error) {
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	f := api.FieldErrors{}
	f.AddIf(in.OldPassword == "", "old_password", "请输入当前密码。")
	f.AddIf(in.Password == "", "password", "请输入新密码。")
	_ = f.AddIf(in.ConfirmPassword == "", "confirm_password", "请再次输入新密码。") || f.AddIf(in.Password != in.ConfirmPassword, "confirm_password", "每次输入的密码必须相同。")
	f.AddIf(in.OldPassword != "" && in.Password != "" && in.OldPassword == in.Password, "password", "新密码不能与当前密码相同。")
	if err := f.Err(); err != nil {
		return nil, err
	}
	if ok, _, err := auth.Verify(ctx.Context, u.PasswordHash, in.OldPassword); err != nil || !ok {
		return nil, api.ErrOr(err, api.FieldErr("old_password", "请输入当前密码。"))
	}
	if errs := auth.Validate(in.Password, u.Email, u.Nickname); len(errs) > 0 {
		return nil, api.InvalidFields(map[string][]string{"password": errs})
	}
	pwdHash, err := auth.Hash(ctx.Context, in.Password)
	ts := db.FormatUTC(s.clock.Now().UTC())
	db.Run(&err, func() error {
		return s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
			st := tx.Step(c)
			st.Exec(`UPDATE users SET password_hash=?,password_changed_at=?,updated_at=? WHERE id=?`, pwdHash, ts, ts, u.ID)
			st.Do(func() error { return clearResetCodesTx(c, tx, u.EmailNorm) })
			st.Do(func() error { return s.sessions.DeleteOthersTx(c, tx, u.ID, ctx.SessionToken) })
			st.Do(func() error {
				return s.sessions.SetNoticeTx(c, tx, u.ID, ctx.SessionToken, "密码已修改，其他设备上的登录已退出。")
			})
			return st.Err
		})
	})
	return api.Action("密码修改成功。", err)
}
func (s *Service) Logout(ctx *app.Ctx) (*ActionOut, error) {
	if _, err := api.RequireLogin(ctx); err != nil {
		return nil, err
	}
	if ctx.SessionToken != "" {
		if err := s.sessions.Delete(ctx.Context, ctx.SessionToken); err != nil {
			return nil, err
		}
	}
	ctx.ClearSessionCookie()
	return api.Action("已退出登录。", nil)
}
func (s *Service) BuildViewer(ctx context.Context, userID int64) (*app.Viewer, error) {
	if userID <= 0 {
		return nil, nil
	}
	rd := s.d.ReadPool()
	u, err := queryUser(ctx, rd, "id", userID)
	if err != nil || u == nil {
		return nil, err
	}
	if !u.IsActive {
		return &app.Viewer{ID: u.ID, Disabled: true}, nil
	}
	storedRoles, userRules, roleRestrs := []string(nil), map[app.Feature]bool(nil), map[string]map[app.Feature]bool(nil)
	db.Assign(&err, &storedRoles, func() ([]string, error) { return userRoles(ctx, rd, u.ID) })
	db.Assign(&err, &userRules, func() (map[app.Feature]bool, error) { return featureUserRules(ctx, rd, u.ID) })
	db.Assign(&err, &roleRestrs, func() (map[string]map[app.Feature]bool, error) { return featureRoleRestrictions(ctx, rd) })
	if err != nil {
		return nil, err
	}
	canSubmit, _ := CanUse(u, FeatureArticleSubmit, userRules, roleRestrs, storedRoles)
	caps, rolesMap, deniedMap := map[app.Cap]struct{}{}, map[string]struct{}{}, map[app.Feature]struct{}{}
	// 335: no administrators. A signed-in person only has the derived roles
	// (SJTU/external + contributor); stored roles and is_superuser stay in
	// the database but grant nothing. Management goes through the admin key.
	for _, r := range DerivedRoles(u.IsSJTU, u.IsActive, u.EmailVerified(), canSubmit) {
		rolesMap[r] = struct{}{}
		for _, c := range CapsForRole(r) {
			caps[c] = struct{}{}
		}
	}
	for feat := range allFeatures {
		if allowed, _ := CanUse(u, feat, userRules, roleRestrs, storedRoles); !allowed {
			deniedMap[feat] = struct{}{}
		}
	}
	return &app.Viewer{ID: u.ID, Nickname: u.Nickname, Email: visibleAccountEmail(u.Email), EmailVerified: u.EmailVerified(), Caps: caps, Roles: rolesMap, FeatureDenied: deniedMap}, nil
}
func (s *Service) Reauthenticate(ctx *app.Ctx, in ReauthInput) (*ActionOut, error) {
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	if match, _, err := auth.Verify(ctx.Context, u.PasswordHash, in.Password); err != nil || !match {
		return nil, api.FieldErr("password", "密码不正确。")
	}
	if ctx.SessionToken != "" {
		err = s.sessions.MarkReauth(ctx.Context, ctx.SessionToken)
	}
	return api.Action("重新认证成功。", err)
}
func (s *Service) EmailChangeState(ctx *app.Ctx) (*EmailState, error) {
	u, err := s.requireActiveViewer(ctx)
	sess, ec := (*auth.Session)(nil), (*EmailChange)(nil)
	db.Assign(&err, &sess, func() (*auth.Session, error) { return s.sessions.Lookup(ctx.Context, ctx.SessionToken) })
	db.Assign(&err, &ec, func() (*EmailChange, error) {
		return scanEmailChange(s.d.ReadPool().QueryRowContext(ctx.Context, `SELECT user_id,new_email,new_email_norm,code_hash,attempts,created_at,expires_at FROM email_changes WHERE user_id=?`, u.ID))
	})
	if err != nil {
		return nil, err
	}
	out := &EmailState{Email: visibleAccountEmail(u.Email), Reauthenticated: sess != nil && sess.UserID == u.ID && sess.RecentlyReauthed(s.clock.Now())}
	if ec != nil && s.clock.Now().Before(ec.ExpiresAt) && ec.Attempts < 3 {
		out.PendingEmail = ec.NewEmail
	}
	return out, nil
}
func (s *Service) RequestEmailChange(ctx *app.Ctx, in RequestEmailChangeInput) (*ActionOut, error) {
	u, err := s.requireActiveViewer(ctx)
	var sess *auth.Session
	db.Assign(&err, &sess, func() (*auth.Session, error) { return s.sessions.Lookup(ctx.Context, ctx.SessionToken) })
	if err != nil {
		return nil, err
	}
	if sess == nil || sess.UserID != u.ID || !sess.RecentlyReauthed(s.clock.Now()) {
		return nil, api.NewErr(400, "reauth_required", "请先重新认证当前密码（5 分钟内有效）。")
	}
	trimmed := strings.TrimSpace(in.NewEmail)
	norm, f := NormalizeEmail(trimmed), api.FieldErrors{}
	_ = f.AddIf(!validateEmail(trimmed), "new_email", "请输入有效的邮箱地址。") || f.AddIf(norm == u.EmailNorm, "new_email", "新邮箱不能与当前邮箱相同。")
	if err := f.Err(); err != nil {
		return nil, err
	}
	code, codeHash, err := s.codeGen()
	now := s.clock.Now().UTC()
	db.Run(&err, func() error {
		return s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
			existing, err := queryUser(c, tx, "email_norm", norm)
			if err != nil {
				return err
			}
			occupied := existing != nil && existing.ID != u.ID
			if _, err := tx.ExecContext(c, `INSERT INTO email_changes (user_id,new_email,new_email_norm,code_hash,attempts,created_at,expires_at) VALUES (?,?,?,?,0,?,?) ON CONFLICT (user_id) DO UPDATE SET new_email=excluded.new_email,new_email_norm=excluded.new_email_norm,code_hash=excluded.code_hash,attempts=0,created_at=excluded.created_at,expires_at=excluded.expires_at`,
				u.ID, trimmed, norm, api.If(occupied, "", codeHash), db.FormatUTC(now), db.FormatUTC(now.Add(15*time.Minute))); err != nil || occupied {
				return err
			}
			_, err = mail.Send(c, tx, nil, s.siteURL, mail.Letter{
				Subject: "验证你的新邮箱", Lead: "你正在更换 SJTU-OW 账号的登录邮箱。请在页面上输入下面的验证码：", Code: code,
				Note: "验证码 15 分钟内有效、最多尝试 3 次。如果这不是你本人的操作，请忽略这封邮件。", Reason: "你收到这封邮件，是因为有人申请将此邮箱绑定为 SJTU-OW 账号。",
			}, []mail.Person{{Address: trimmed, Name: u.Nickname}}, now)
			return err
		})
	})
	return api.Action("验证码已发送至新邮箱。", err)
}
func (s *Service) CancelEmailChange(ctx *app.Ctx) (*ActionOut, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	return api.Action("已取消修改邮箱。", s.d.ExecTx(ctx.Context, `DELETE FROM email_changes WHERE user_id=?`, v.ID))
}
func (s *Service) ConfirmEmailChange(ctx *app.Ctx, in ConfirmEmailChangeInput) (*ActionOut, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	code := strings.TrimSpace(in.Code)
	if len(code) != 6 {
		return nil, api.FieldErr("code", "请输入 6 位数字验证码。")
	}
	now := s.clock.Now().UTC()
	var validation error
	err = s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		ec, err := scanEmailChange(tx.QueryRowContext(c, `SELECT user_id,new_email,new_email_norm,code_hash,attempts,created_at,expires_at FROM email_changes WHERE user_id=?`, v.ID))
		if err != nil {
			return err
		}
		if ec == nil || !now.Before(ec.ExpiresAt) || ec.Attempts >= 3 {
			validation = api.FieldErr("code", "验证码已失效，请重新申请。")
			return db.Exec(c, tx, `DELETE FROM email_changes WHERE user_id=?`, v.ID)
		}
		if subtle.ConstantTimeCompare([]byte(sha256Hex(code)), []byte(ec.CodeHash)) != 1 {
			validation = errBadCode
			return db.Exec(c, tx, api.If(ec.Attempts+1 >= 3, `DELETE FROM email_changes WHERE user_id=?`, `UPDATE email_changes SET attempts=attempts+1 WHERE user_id=?`), v.ID)
		}
		u, err := s.requireViewer(&app.Ctx{Context: c, Viewer: v}, tx)
		if err != nil {
			return err
		}
		if existing, err := queryUser(c, tx, "email_norm", ec.NewEmailNorm); err != nil || (existing != nil && existing.ID != u.ID) {
			return api.ErrOr(err, api.FieldErr("code", "该邮箱已被占用。"))
		}
		ts := db.FormatUTC(now)
		st := tx.Step(c)
		st.Exec(`UPDATE users SET email=?,email_norm=?,email_verified_at=?,updated_at=? WHERE id=?`, ec.NewEmail, ec.NewEmailNorm, ts, ts, u.ID)
		st.Do(func() error { return clearResetCodesTx(c, tx, u.EmailNorm) })
		st.Do(func() error { return s.sessions.SetNoticeTx(c, tx, u.ID, ctx.SessionToken, "邮箱修改成功。") })
		st.Exec(`DELETE FROM email_changes WHERE user_id=?`, v.ID)
		return st.Err
	})
	if err != nil {
		return nil, err
	}
	return api.Action("邮箱修改成功。", validation)
}
func (s *Service) VerifyUserEmailDirectly(ctx context.Context, email string) error {
	u, err := queryUser(ctx, s.d.ReadPool(), "email_norm", NormalizeEmail(email))
	if err != nil || u == nil {
		return api.ErrOr(err, fmt.Errorf("用户 %s 不存在", email))
	}
	ts := db.FormatUTC(s.clock.Now().UTC())
	return s.d.ExecTx(ctx, `UPDATE users SET email_verified_at=?,updated_at=? WHERE id=?`, ts, ts, u.ID)
}
func (s *Service) requireViewer(ctx *app.Ctx, q db.DBTX) (*User, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	u, err := queryUser(ctx.Context, q, "id", v.ID)
	return u, api.If[error](err == nil && (u == nil || !u.IsActive), api.Unauthorized("账号不存在或已停用"), err)
}
func (s *Service) requireActiveViewer(ctx *app.Ctx) (*User, error) {
	return s.requireViewer(ctx, s.d.ReadPool())
}
func (s *Service) requireUserByID(ctx context.Context, id int64) (*User, error) {
	u, err := queryUser(ctx, s.d.ReadPool(), "id", id)
	return api.Require(u, err, "用户不存在")
}
func (s *Service) personalContext(ctx *app.Ctx, user *User) (PersonalContext, error) {
	out := PersonalContext{AvatarImageID: user.AvatarImageID, MaxGameAccounts: 5, ProfileGaps: []ProfileGap{}, DeletionBlockers: []string{}}
	rd := s.d.ReadPool()
	st := db.NewStep(ctx.Context, rd)
	st.Scan(`SELECT CASE WHEN max_game_accounts=0 THEN 5 ELSE max_game_accounts END FROM site_settings WHERE id=1`, nil, &out.MaxGameAccounts)
	pool, err := media.LoadPool(ctx.Context, rd, "default_avatar")
	if err != nil {
		return out, err
	}
	out.DefaultAvatarImageID = media.PickAvatar(pool, user.ID, AvatarRole(user.MainRole, user.FlexRoles))
	if out.AvatarCanUpload = ctx.Viewer != nil && ctx.Viewer.CanUse(FeatureAvatarUpload); !out.AvatarCanUpload {
		out.AvatarDenied = FeatureDeniedMessage
	}
	tags, err := db.QueryCol[string](ctx.Context, rd, `SELECT battletag FROM game_accounts WHERE user_id=?`, user.ID)
	if err != nil {
		return out, err
	}
	completeGames := 0
	for _, tag := range tags {
		if IsCompleteBattletag(tag) {
			completeGames++
		}
	}
	var contacts int
	st.Scan(`SELECT COUNT(*) FROM contacts WHERE user_id=?`, []any{user.ID}, &contacts)
	if !IsProfileComplete(completeGames, contacts) {
		out.ProfileGaps = append(out.ProfileGaps, ProfileGap{Label: "游戏 ID 或联系方式", Href: "/me/#game-accounts", Hint: "报名活动需至少绑定 1 个完整游戏 ID（含 #数字 后缀）或填写 1 种联系方式"})
	}
	var state, reason, note string
	if st.ScanOpt(`SELECT status,reason,note FROM avatar_submissions WHERE user_id=? AND status<>'withdrawn' ORDER BY created_at DESC,id DESC LIMIT 1`, []any{user.ID}, &state, &reason, &note) && (state == "rejected" || state == "taken_down") {
		out.AvatarTurnedDown = &AvatarTurnedDown{Status: state, ReasonDisplay: avatarReasons[reason], Note: note}
	}
	st.Scan(`SELECT COUNT(DISTINCT batch) FROM held_letters WHERE actor_id=? AND state='waiting' AND created_at>=?`, []any{user.ID, db.FormatUTC(s.clock.Now().UTC().Add(-7 * 24 * time.Hour))}, &out.WaitingLetters)
	return out, st.Err
}
func cleanFlexRoles(value, main string) (string, bool) {
	for _, part := range strings.Split(value, ",") {
		if role := strings.TrimSpace(part); role != "" && !validRole(role) {
			return "", false
		}
	}
	return strings.Join(slices.DeleteFunc(ParseRoles(value), func(r string) bool { return r == main }), ","), true
}
func (s *Service) submitProfileModeration(ctx context.Context, userID int64, oldNick, newNick, oldMotto, newMotto string) {
	if s.mod == nil {
		return
	}
	if newNick != oldNick {
		if err := s.mod.Submit(ctx, "nickname", userID, "nickname", newNick, "", userID); err != nil {
			slog.Warn("昵称送审失败", "user", userID, "err", err.Error())
		}
	}
	if newMotto != "" && newMotto != oldMotto {
		if err := s.mod.Submit(ctx, "motto", userID, "motto", newMotto, "/members/", userID); err != nil {
			slog.Warn("宣言送审失败", "user", userID, "err", err.Error())
		}
	}
}
func profileValsOf(u *User) ProfileValues {
	heroes := slices.Clone(u.Heroes)
	if heroes == nil {
		heroes = []string{}
	}
	return ProfileValues{Nickname: u.Nickname, IsSJTU: u.IsSJTU, Motto: u.Motto, MainRole: u.MainRole, FlexRoles: u.FlexRoles, ShowRank: u.ShowRank, ShowContacts: u.ShowContacts, Namecard: u.Namecard, Heroes: heroes}
}
func loadUserItems(ctx context.Context, rd db.DBTX, uid int64, withContacts bool) (gas []GameAccount, cs []ContactResult, err error) {
	var gmap map[int64][]GameAccount
	db.Assign(&err, &gmap, func() (map[int64][]GameAccount, error) { return LoadGameAccounts(ctx, rd, []int64{uid}) })
	if withContacts {
		var raw []Contact
		db.Assign(&err, &raw, func() ([]Contact, error) { return userContacts(ctx, rd, uid) })
		cs = mapContactResults(raw)
	}
	return gmap[uid], cs, err
}
func (s *Service) GetProfile(ctx *app.Ctx) (*ProfileResult, error) {
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	gas, contacts, err := loadUserItems(ctx.Context, s.d.ReadPool(), u.ID, true)
	completeGames := 0
	for _, ga := range gas {
		if IsCompleteBattletag(ga.Battletag) {
			completeGames++
		}
	}
	var personal PersonalContext
	db.Assign(&err, &personal, func() (PersonalContext, error) { return s.personalContext(ctx, u) })
	return &ProfileResult{
		PersonalContext: personal, ProfileValues: profileValsOf(u), ID: u.ID, Email: visibleAccountEmail(u.Email),
		Version: u.Version, IsComplete: IsProfileComplete(completeGames, len(contacts)),
		PublicRanks: CalculatePublicRanks(gas, u.ShowRank, s.clock.Now().UTC()), GameAccounts: mapGameResults(gas), Contacts: contacts,
	}, err
}
func (s *Service) UpdateProfile(ctx *app.Ctx, in api.BodyPatchFor[ProfileChanges]) (*UpdateProfileResult, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil || in.BaseVersion < 0 {
		return nil, api.ErrOr(err, api.Invalid("请提供资料版本。"))
	}
	now, f := s.clock.Now().UTC(), api.FieldErrors{}
	out := &UpdateProfileResult{Result: "ok", Message: "资料已保存。", OptPatchOut: api.OptPatchOut[ProfileValues]{Saved: []string{}, Fields: f, SavedAt: now}}
	var before, after ProfileValues
	if err := s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		u, err := s.requireViewer(&app.Ctx{Context: c, Viewer: v}, tx)
		if err != nil {
			return err
		}
		before = profileValsOf(u)
		if u.Version != in.BaseVersion {
			return api.Stale(api.Current[ProfileValues]{Version: u.Version, Values: before})
		}
		after = before
		ch := in.Changes
		if ch.Nickname != nil {
			if nv := strings.TrimSpace(*ch.Nickname); !f.CheckErr("nickname", ValidateNickname(nv)) {
				after.Nickname, out.Saved = nv, append(out.Saved, "nickname")
			}
		}
		if ch.Motto != nil {
			if mv := strings.TrimSpace(*ch.Motto); !f.CheckErr("motto", ValidateMotto(mv)) {
				after.Motto, out.Saved = mv, append(out.Saved, "motto")
			}
		}
		for _, bf := range []struct {
			name string
			src  *bool
			dst  *bool
		}{{"is_sjtu", ch.IsSJTU, &after.IsSJTU}, {"show_rank", ch.ShowRank, &after.ShowRank}, {"show_contacts", ch.ShowContacts, &after.ShowContacts}} {
			if bf.src != nil {
				*bf.dst, out.Saved = *bf.src, append(out.Saved, bf.name)
			}
		}
		if ch.Namecard != nil {
			if nc := strings.TrimSpace(*ch.Namecard); !f.AddIf(!ValidNamecard(nc), "namecard", "请选择列表中的名片背景。") {
				after.Namecard, out.Saved = nc, append(out.Saved, "namecard")
			}
		}
		if ch.Heroes != nil {
			if hs, err := ValidateUserHeroes(*ch.Heroes); !f.CheckErr("heroes", err) {
				after.Heroes, out.Saved = hs, append(out.Saved, "heroes")
			}
		}
		if ch.MainRole != nil || ch.FlexRoles != nil {
			main, flex := before.MainRole, before.FlexRoles
			if ch.MainRole != nil {
				main = strings.TrimSpace(*ch.MainRole)
			}
			if ch.FlexRoles != nil {
				flex = *ch.FlexRoles
			}
			cleaned, flexOK := cleanFlexRoles(flex, main)
			badMain, badFlex := f.AddIf(main != "" && !validRole(main), "main_role", "请选择有效的主位置。"), f.AddIf(!flexOK, "flex_roles", "请选择有效的位置。")
			if !badMain && !badFlex {
				after.MainRole, after.FlexRoles = main, cleaned
				for _, rf := range []struct {
					on bool
					k  string
				}{{ch.MainRole != nil, "main_role"}, {ch.FlexRoles != nil, "flex_roles"}} {
					if rf.on {
						out.Saved = append(out.Saved, rf.k)
					}
				}
			}
		}
		out.Version, out.Values = u.Version, &after
		if len(out.Saved) > 0 {
			out.Version++
			return db.Exec(c, tx, `UPDATE users SET nickname=?,motto=?,main_role=?,flex_roles=?,show_rank=?,show_contacts=?,is_sjtu=?,namecard=?,heroes_json=?,version=version+1,updated_at=? WHERE id=?`,
				after.Nickname, after.Motto, after.MainRole, after.FlexRoles, db.BoolInt(after.ShowRank), db.BoolInt(after.ShowContacts), db.BoolInt(after.IsSJTU), after.Namecard, encodeStringList(after.Heroes), db.FormatUTC(now), u.ID)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if len(out.Fields) > 0 {
		out.Message = "部分已保存，请检查标出的字段。"
	}
	s.submitProfileModeration(ctx.Context, v.ID, before.Nickname, after.Nickname, before.Motto, after.Motto)
	return out, nil
}
func (ch *GameChanges) UnmarshalJSON(raw []byte) error {
	type plain GameChanges
	var v plain
	var fields map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal(raw, &v), json.Unmarshal(raw, &fields)); err != nil {
		return err
	}
	v.present = map[string]bool{}
	for field := range fields {
		if field != "battletag" && field != "rank_tank" && field != "rank_damage" && field != "rank_support" {
			return fmt.Errorf("不支持修改字段 %s", field)
		}
		v.present[field] = true
	}
	*ch = GameChanges(v)
	return nil
}
func toGameAccountResult(ga GameAccount) GameAccountResult {
	return GameAccountResult{
		ID: ga.ID, OptPatchOut: api.OptPatchOut[GameValues]{Version: ga.Version, Saved: []string{}},
		GameValues: GameValues{Battletag: ga.Battletag, RankTank: ga.RankTank, RankDamage: ga.RankDamage, RankSupport: ga.RankSupport},
		TankLabel:  FormatRank(ga.RankTank), DamageLabel: FormatRank(ga.RankDamage), SupportLabel: FormatRank(ga.RankSupport), RanksUpdatedAt: ga.RanksUpdatedAt,
	}
}
func mapGameResults(gas []GameAccount) []GameAccountResult {
	out := make([]GameAccountResult, len(gas))
	for i, ga := range gas {
		out[i] = toGameAccountResult(ga)
	}
	return out
}
func sameRank(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
func (s *Service) AddGameAccount(ctx *app.Ctx, in AddGameAccountInput) (*GameAccountResult, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	tag := strings.TrimSpace(in.Battletag)
	if err := ValidateBattletag(tag); err != nil {
		return nil, api.FieldErr("battletag", err.Error())
	}
	norm := NormalizeBattletag(tag)
	if used, err := db.Count(ctx.Context, s.d.ReadPool(), `SELECT COUNT(*) FROM game_accounts WHERE battletag_norm=?`, norm); err != nil || used > 0 {
		return nil, api.ErrOr(err, api.FieldErr("battletag", "该游戏 ID 已被其他账号绑定，如有疑问请联系管理员"))
	}
	for field, sc := range map[string]*int{"rank_tank": in.RankTank, "rank_damage": in.RankDamage, "rank_support": in.RankSupport} {
		if sc != nil && !ValidRankScore(*sc) {
			return nil, api.FieldErr(field, "非法段位分数")
		}
	}
	now := s.clock.Now().UTC()
	ga := GameAccount{UserID: v.ID, Version: 1, Battletag: tag, BattletagNorm: norm, RankTank: in.RankTank, RankDamage: in.RankDamage, RankSupport: in.RankSupport, RanksUpdatedAt: now, CreatedAt: now, UpdatedAt: now}
	err = s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) (err error) {
		var count, limit int
		if err = tx.QueryRowContext(c, `SELECT (SELECT COUNT(*) FROM game_accounts WHERE user_id=?),CASE WHEN max_game_accounts=0 THEN 5 ELSE max_game_accounts END FROM site_settings WHERE id=1`, v.ID).Scan(&count, &limit); err != nil || count >= limit {
			return api.ErrOr(err, api.Invalid(fmt.Sprintf("每人最多绑定 %d 个游戏 ID。", limit)))
		}
		ts := db.FormatUTC(now)
		ga.ID, err = db.InsertID(c, tx, `INSERT INTO game_accounts (user_id,battletag,battletag_norm,rank_tank,rank_damage,rank_support,ranks_updated_at,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?)`,
			ga.UserID, ga.Battletag, ga.BattletagNorm, ga.RankTank, ga.RankDamage, ga.RankSupport, ts, ts, ts)
		return err
	})
	res := toGameAccountResult(ga)
	return &res, err
}
func (s *Service) UpdateGameAccount(ctx *app.Ctx, in api.PatchFor[GameChanges]) (*GameAccountResult, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil || in.BaseVersion < 0 {
		return nil, api.ErrOr(err, api.Invalid("请提供游戏 ID 版本。"))
	}
	var out *GameAccountResult
	now := s.clock.Now().UTC()
	return out, s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		if _, err := s.requireViewer(&app.Ctx{Context: c, Viewer: v}, tx); err != nil {
			return err
		}
		rawga, err := scanGameAccount(tx.QueryRowContext(c, `SELECT `+gameAccountCols+` FROM game_accounts WHERE id=? AND user_id=?`, int64(in.ID), v.ID))
		ga, err := api.Require(rawga, err, "游戏 ID 不存在")
		if err != nil {
			return err
		}
		gvals := func(g *GameAccount) GameValues {
			return GameValues{Battletag: g.Battletag, RankTank: g.RankTank, RankDamage: g.RankDamage, RankSupport: g.RankSupport}
		}
		if ga.Version != in.BaseVersion {
			return api.Stale(api.Current[GameValues]{Version: ga.Version, Values: gvals(ga)})
		}
		saved, fields, ch := []string{}, api.FieldErrors{}, in.Changes
		if ch.Battletag != nil {
			tag := strings.TrimSpace(*ch.Battletag)
			if !fields.CheckErr("battletag", ValidateBattletag(tag)) {
				if used, err := db.Count(c, tx, `SELECT COUNT(*) FROM game_accounts WHERE battletag_norm=? AND id<>?`, NormalizeBattletag(tag), ga.ID); err != nil {
					return err
				} else if !fields.AddIf(used > 0, "battletag", "该游戏 ID 已被其他账号绑定，如有疑问请联系管理员") {
					ga.Battletag, ga.BattletagNorm, saved = tag, NormalizeBattletag(tag), append(saved, "battletag")
				}
			}
		}
		changedRanks := false
		for _, r := range []struct {
			name string
			val  *int
			cur  **int
		}{{"rank_tank", ch.RankTank, &ga.RankTank}, {"rank_damage", ch.RankDamage, &ga.RankDamage}, {"rank_support", ch.RankSupport, &ga.RankSupport}} {
			if (ch.present[r.name] || r.val != nil) && !fields.AddIf(r.val != nil && !ValidRankScore(*r.val), r.name, "非法段位分数") {
				changedRanks = changedRanks || !sameRank(*r.cur, r.val)
				*r.cur, saved = r.val, append(saved, r.name)
			}
		}
		if changedRanks {
			ga.RanksUpdatedAt = now
		}
		if len(saved) > 0 {
			if _, err := tx.ExecContext(c, `UPDATE game_accounts SET battletag=?,battletag_norm=?,rank_tank=?,rank_damage=?,rank_support=?,ranks_updated_at=?,updated_at=?,version=version+1 WHERE id=? AND user_id=? AND version=?`,
				ga.Battletag, ga.BattletagNorm, ga.RankTank, ga.RankDamage, ga.RankSupport, db.FormatUTC(ga.RanksUpdatedAt), db.FormatUTC(now), ga.ID, ga.UserID, ga.Version); err != nil {
				return err
			}
			ga.Version++
		}
		updated, vals := toGameAccountResult(*ga), gvals(ga)
		updated.Saved, updated.Fields, updated.Values, updated.SavedAt = saved, fields, &vals, now
		out = &updated
		return nil
	})
}
func (s *Service) DeleteGameAccount(ctx *app.Ctx, id int64) (*ActionOut, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	return api.Action("游戏 ID 已删除。", s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		if _, err := s.requireViewer(&app.Ctx{Context: c, Viewer: v}, tx); err != nil {
			return err
		}
		var owner int64
		if err := tx.QueryRowContext(c, `SELECT user_id FROM game_accounts WHERE id=?`, id).Scan(&owner); errors.Is(err, sql.ErrNoRows) || (err == nil && owner != v.ID) {
			return api.NotFound("游戏 ID 不存在")
		} else if err != nil {
			return err
		}
		var title string
		if err := tx.QueryRowContext(c, `SELECT t.title FROM individual_signups x JOIN tournaments t ON t.id=x.tournament_id WHERE x.game_account_id=? AND t.status IN ('draft','published') LIMIT 1`, id).Scan(&title); err == nil {
			return api.Invalid(fmt.Sprintf("这个游戏 ID 正用于活动「%s」的报名，请先取消报名再删除。", title))
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return db.Exec(c, tx, `DELETE FROM game_accounts WHERE id=? AND user_id=?`, id, v.ID)
	}))
}
func toContactResult(c Contact) ContactResult {
	return ContactResult{
		ID: c.ID, OptPatchOut: api.OptPatchOut[ContactValues]{Version: c.Version, Saved: []string{}},
		ContactValues: ContactValues{Type: c.Type, Value: c.Value}, TypeLabel: api.If(AllContactTypes[c.Type] != "", AllContactTypes[c.Type], c.Type), CreatedAt: c.CreatedAt,
	}
}
func mapContactResults(cs []Contact) []ContactResult {
	out := make([]ContactResult, len(cs))
	for i, c := range cs {
		out[i] = toContactResult(c)
	}
	return out
}
func (s *Service) AddContact(ctx *app.Ctx, in AddContactInput) (*ContactResult, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	cType, val := strings.TrimSpace(in.Type), strings.TrimSpace(in.Value)
	if !IsValidContactType(cType) {
		return nil, api.FieldErr("type", "未知的联系方式类型。")
	}
	if err := ValidateContact(cType, val); err != nil {
		return nil, api.FieldErr("value", err.Error())
	}
	now := s.clock.Now().UTC()
	c := Contact{UserID: v.ID, Version: 1, Type: cType, Value: val, CreatedAt: now, UpdatedAt: now}
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) (err error) {
		if _, err = s.requireViewer(&app.Ctx{Context: txCtx, Viewer: v}, tx); err != nil {
			return err
		}
		if count, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM contacts WHERE user_id=? AND type=?`, v.ID, cType); err != nil || count > 0 {
			return api.ErrOr(err, api.FieldErr("type", "每种联系方式只能填写一次。"))
		}
		ts := db.FormatUTC(now)
		c.ID, err = db.InsertID(txCtx, tx, `INSERT INTO contacts (user_id,type,value,created_at,updated_at) VALUES (?,?,?,?,?)`, c.UserID, c.Type, c.Value, ts, ts)
		return err
	})
	res := toContactResult(c)
	return &res, err
}
func (s *Service) UpdateContact(ctx *app.Ctx, in api.PatchFor[ContactChanges]) (*ContactResult, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil || in.BaseVersion < 0 {
		return nil, api.ErrOr(err, api.Invalid("请提供联系方式版本。"))
	}
	now := s.clock.Now().UTC()
	var out *ContactResult
	return out, s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		if _, err := s.requireViewer(&app.Ctx{Context: c, Viewer: v}, tx); err != nil {
			return err
		}
		rawc, err := scanContact(tx.QueryRowContext(c, `SELECT `+contactCols+` FROM contacts WHERE id=? AND user_id=?`, int64(in.ID), v.ID))
		contact, err := api.Require(rawc, err, "联系方式不存在")
		if err != nil {
			return err
		}
		old := ContactValues{Type: contact.Type, Value: contact.Value}
		if contact.Version != in.BaseVersion {
			return api.Stale(api.Current[ContactValues]{Version: contact.Version, Values: old})
		}
		fields, saved, vals := api.FieldErrors{}, []string{}, old
		if in.Changes.Type != nil {
			vals.Type = strings.TrimSpace(*in.Changes.Type)
		}
		if in.Changes.Value != nil {
			vals.Value = strings.TrimSpace(*in.Changes.Value)
		}
		if !fields.CheckErr("value", ValidateContact(vals.Type, vals.Value)) {
			if dups, err := db.Count(c, tx, `SELECT COUNT(*) FROM contacts WHERE user_id=? AND type=? AND id<>?`, contact.UserID, vals.Type, contact.ID); err != nil {
				return err
			} else {
				fields.AddIf(dups > 0, "type", "每种联系方式只能填写一次。")
			}
		}
		if len(fields) == 0 && (in.Changes.Type != nil || in.Changes.Value != nil) {
			if _, err := tx.ExecContext(c, `UPDATE contacts SET type=?,value=?,updated_at=?,version=version+1 WHERE id=? AND user_id=? AND version=?`,
				vals.Type, vals.Value, db.FormatUTC(now), contact.ID, contact.UserID, contact.Version); err != nil {
				return err
			}
			contact.Type, contact.Value, contact.Version = vals.Type, vals.Value, contact.Version+1
			if in.Changes.Type != nil {
				saved = append(saved, "type")
			}
			if in.Changes.Value != nil {
				saved = append(saved, "value")
			}
		} else {
			vals = old
		}
		res := toContactResult(*contact)
		res.Saved, res.Fields, res.Values, res.SavedAt = saved, fields, &vals, now
		out = &res
		return nil
	})
}
func (s *Service) DeleteContact(ctx *app.Ctx, id int64) (*ActionOut, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return nil, err
	}
	return api.Action("联系方式已删除。", s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		return api.ExecOne(c, tx, "联系方式不存在", `DELETE FROM contacts WHERE id=? AND user_id=?`, id, v.ID)
	}))
}
func (s *Service) DeleteAccount(ctx *app.Ctx, in DeleteAccountInput) (*ActionOut, error) {
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	if !auth.IsUsable(u.PasswordHash) && s.oidcLogin != nil {
		if sess, err := s.sessions.Lookup(ctx.Context, ctx.SessionToken); err != nil || sess == nil || sess.UserID != u.ID || !sess.RecentlyReauthed(s.clock.Now()) {
			return nil, api.NewErr(400, "reauth_required", "请先重新确认身份。")
		}
	} else if match, _, err := auth.Verify(ctx.Context, u.PasswordHash, in.Password); err != nil || !match {
		return nil, api.FieldErr("password", "当前密码不正确。")
	}
	now, keepBatch := s.clock.Now().UTC(), ""
	if ctx.Letters != nil {
		keepBatch = ctx.Letters.Key
	}
	var retiredImages []int64
	if err := s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) (err error) {
		if _, err = s.requireViewer(&app.Ctx{Context: c, Viewer: ctx.Viewer}, tx); err != nil {
			return err
		}
		if retiredImages, err = db.QueryCol[int64](c, tx, `SELECT DISTINCT image_id FROM avatar_submissions WHERE user_id=? AND image_id IS NOT NULL`, u.ID); err != nil {
			return err
		}
		if len(retiredImages) > 0 && s.media == nil {
			return api.NewErr(503, "unavailable", "头像处理暂时不可用。")
		}
		del := fmt.Sprintf("deleted-%d@deleted.invalid", u.ID)
		st := tx.Step(c)
		st.Exec("DELETE FROM oidc_identities WHERE user_id=?", u.ID)
		st.Exec(`DELETE FROM email_codes WHERE email_norm=?`, u.EmailNorm)
		st.Exec(`DELETE FROM account_code_flows WHERE email_norm=?`, NormalizeEmail(u.EmailNorm))
		st.Exec(`UPDATE users SET email=?,email_norm=?,password_hash='!',nickname='已注销用户',is_sjtu=0,is_active=0,is_superuser=0,deactivation_note='用户自行注销',last_login_at=NULL,motto='',main_role='',flex_roles='',show_rank=0,show_contacts=0,avatar_image_id=NULL,namecard='',heroes_json='[]',version=version+1,updated_at=? WHERE id=?`, del, del, db.FormatUTC(now), u.ID)
		st.Exec(`UPDATE api_keys SET revoked_at=? WHERE user_id=? AND revoked_at IS NULL`, db.FormatUTC(now), u.ID)
		st.Exec(`DELETE FROM held_letters WHERE actor_id=? AND batch<>?`, u.ID, keepBatch)
		st.Exec(`DELETE FROM moderation_items WHERE target_type IN('nickname','motto') AND target_id=?`, u.ID)
		st.Exec(`DELETE FROM images WHERE id IN(SELECT image_id FROM avatar_submissions WHERE user_id=? AND image_id IS NOT NULL)`, u.ID)
		for _, tbl := range []string{"avatar_submissions", "game_accounts", "contacts", "user_roles", "feature_user_rules", "email_changes", "member_group_memberships", "individual_signups"} {
			st.Exec(`DELETE FROM `+tbl+` WHERE user_id=?`, u.ID)
		}
		if s.sessions != nil {
			st.Do(func() error { return s.sessions.DeleteAllTx(c, tx, u.ID) })
		}
		return st.Err
	}); err != nil {
		return nil, err
	}
	for _, id := range retiredImages {
		s.media.DeleteImageFiles(id)
	}
	ctx.ClearSessionCookie()
	return &ActionOut{Result: "ok", Message: "账号已注销。"}, nil
}
func (s *Service) ExportAccount(ctx *app.Ctx) (*AccountExportData, error) {
	u, err := s.requireActiveViewer(ctx)
	if err != nil {
		return nil, err
	}
	rd := s.d.ReadPool()
	gas, contacts, err := loadUserItems(ctx.Context, rd, u.ID, true)
	roles, groups := []string(nil), []ExportGroup(nil)
	db.Assign(&err, &roles, func() ([]string, error) { return userRoles(ctx.Context, rd, u.ID) })
	db.Assign(&err, &groups, func() ([]ExportGroup, error) {
		return db.QueryAll(ctx.Context, rd, func(r db.Scanner) (g ExportGroup, err error) {
			return g, r.Scan(&g.GroupID, &g.Name, &g.Title)
		}, `SELECT g.id,g.name,m.title FROM member_group_memberships m JOIN member_groups g ON g.id=m.group_id WHERE m.user_id=? ORDER BY g.sort_order,g.id`, u.ID)
	})
	return &AccountExportData{User: u, GameAccounts: mapGameResults(gas), Contacts: contacts, Roles: roles, MemberGroups: groups, ExportedAt: s.clock.Now().UTC()}, err
}
func setUserAvatarTx(ctx context.Context, tx *db.Tx, uid int64, imgID *int64, now time.Time) error {
	return db.Exec(ctx, tx, `UPDATE users SET avatar_image_id=?,version=version+1,updated_at=? WHERE id=?`, db.IDArg(imgID), db.FormatUTC(now), uid)
}
func (s *Service) retireOldAvatar(ctx *app.Ctx, uid int64, oldID *int64) {
	if oldID != nil && *oldID > 0 && s.media != nil {
		if n, err := db.Count(ctx.Context, s.d.ReadPool(), `SELECT COUNT(*) FROM avatar_submissions WHERE user_id=? AND image_id=?`, uid, *oldID); err == nil && n > 0 {
			_ = s.media.RetireUnusedUserAvatar(ctx, *oldID)
		}
	}
}
func (s *Service) uploadAvatar(ctx *app.Ctx, in UploadAvatarIn) (UploadAvatarOut, error) {
	v, err := api.RequireLogin(ctx)
	if err != nil {
		return UploadAvatarOut{}, err
	}
	if !v.CanUse(FeatureAvatarUpload) {
		return UploadAvatarOut{}, api.NewErr(http.StatusForbidden, "feature_denied", FeatureDeniedMessage)
	}
	if s.media == nil {
		return UploadAvatarOut{}, fmt.Errorf("图片服务尚未连接")
	}
	raw, err := api.DecodeDataURL(in.DataURL, "头像图片数据解析失败")
	if err != nil {
		return UploadAvatarOut{}, err
	}
	if s.limiter != nil {
		if retry, ok, err := s.limiter.Allow(ctx.Context, fmt.Sprintf("avatar:%d", v.ID), api.RLAvatarUpload); err != nil || !ok {
			return UploadAvatarOut{}, api.ErrOr(err, api.TooManyRequests(retry))
		}
	}
	img, err := s.media.Upload(ctx, media.UploadInput{Title: "用户头像", FileName: in.FileName, CollectionKey: "user_avatar", Reader: bytes.NewReader(raw), FileSize: int64(len(raw))})
	var u *User
	db.Assign(&err, &u, func() (*User, error) { return queryUser(ctx.Context, s.d.ReadPool(), "id", v.ID) })
	if err != nil {
		return UploadAvatarOut{}, err
	}
	oldID, now := u.AvatarImageID, ctx.Now().UTC()
	if err := s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		st := tx.Step(c)
		st.Exec(`INSERT INTO avatar_submissions (user_id,image_id,status,handling_note,reviewed_at,created_at) VALUES (?,?,'approved','',NULL,?)`, v.ID, img.ID, db.FormatUTC(now))
		st.Do(func() error { return setUserAvatarTx(c, tx, v.ID, &img.ID, now) })
		return st.Err
	}); err != nil {
		return UploadAvatarOut{}, err
	}
	s.retireOldAvatar(ctx, v.ID, oldID)
	if warmer, ok := s.media.(interface {
		RenderThumbnail(context.Context, int64, string) (string, error)
	}); ok && img != nil {
		for _, spec := range []string{"fill-88x88", "fill-176x176", "fill-288x288"} {
			_, _ = warmer.RenderThumbnail(ctx.Context, img.ID, spec)
		}
	}
	return UploadAvatarOut{Image: img}, nil
}
func (s *Service) RemoveAvatar(ctx *app.Ctx) error {
	u, err := s.requireActiveViewer(ctx)
	if err != nil || u.AvatarImageID == nil {
		return err
	}
	if err := s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		return setUserAvatarTx(c, tx, ctx.Viewer.ID, nil, ctx.Now().UTC())
	}); err != nil {
		return err
	}
	s.retireOldAvatar(ctx, ctx.Viewer.ID, u.AvatarImageID)
	return nil
}
func (s *Service) ReviewAvatar(ctx *app.Ctx, submissionID int64, reason, note string) error {
	if _, err := api.RequireCap(ctx, CapModerationReview); err != nil {
		return err
	}
	f := api.FieldErrors{}
	f.AddIf(avatarReasons[reason] == "", "reason", "请选一个原因。")
	f.AddIf(utf8.RuneCountInString(note) > 200, "note", "说明最多200字。")
	if err := f.Err(); err != nil || s.media == nil {
		return api.ErrOr(err, api.NewErr(503, "unavailable", "头像处理暂时不可用。"))
	}
	now := ctx.Now().UTC()
	var imageID int64
	if err := s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		userID, status, email, nick, image, current := int64(0), "", "", "", sql.NullInt64{}, sql.NullInt64{}
		if err := api.Found(tx.QueryRowContext(c, `SELECT a.user_id,a.image_id,a.status,u.avatar_image_id,u.email,u.nickname FROM avatar_submissions a JOIN users u ON u.id=a.user_id WHERE a.id=?`, submissionID).Scan(&userID, &image, &status, &current, &email, &nick), "头像记录不存在"); err != nil {
			return err
		}
		if status != "approved" || !image.Valid || !current.Valid || image.Int64 != current.Int64 {
			return api.NewErr(409, "state_changed", api.If(status != "approved", "这张头像已经被处理过了，刷新看看。", "这张头像现在没在用，不用撤下。"))
		}
		imageID, st, facts := image.Int64, tx.Step(c), [][2]string{{"原因", avatarReasons[reason]}}
		st.Exec(`UPDATE avatar_submissions SET status='taken_down',reason=?,note=?,handling_note=?,reviewed_by=?,reviewed_at=? WHERE id=?`, reason, note, note, ctx.Viewer.ID, db.FormatUTC(now), submissionID)
		st.Do(func() error { return setUserAvatarTx(c, tx, userID, nil, now) })
		st.Exec(`DELETE FROM images WHERE id=?`, imageID)
		if note != "" {
			facts = append(facts, [2]string{"说明", note})
		}
		st.Do(func() error {
			_, err := mail.Send(c, tx, ctx.Letters, s.siteURL, mail.Letter{Subject: "你的头像已被撤下", Lead: "你正在用的头像被管理员撤下了，现在显示的是默认头像。", Facts: facts, Paragraphs: []string{"那张图已经删除。你可以换一张重新上传。"}, Action: []string{"重新上传", strings.TrimRight(s.siteURL, "/") + "/me/"}, Reason: "你收到这封邮件，是因为你在社区上传过头像。"}, []mail.Person{{Address: email, Name: nick}}, now)
			return err
		})
		st.Do(func() error {
			return api.Audit(c, tx, ctx.Viewer.ID, "avatar.take_down", "avatar_submission", submissionID, map[string]any{"reason": reason, "note": note}, now)
		})
		return st.Err
	}); err != nil {
		return err
	}
	s.media.DeleteImageFiles(imageID)
	return nil
}
func (s *Service) DeactivateUser(ctx *app.Ctx, in DeactivateUserInput) (*ActionOut, error) {
	reason, f := strings.TrimSpace(in.Reason), api.FieldErrors{}
	_ = f.AddIf(reason == "", "reason", "停用原因必填。") || f.AddIf(len(reason) > 200, "reason", "停用原因最多 200 字。")
	if err := f.Err(); err != nil {
		return nil, err
	}
	if _, err := s.requireUserByID(ctx.Context, int64(in.ID)); err != nil {
		return nil, err
	}
	return api.Action("账号已停用。", s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		st := tx.Step(c)
		st.Exec(`UPDATE users SET is_active=0,deactivation_note=?,updated_at=? WHERE id=?`, reason, db.FormatUTC(s.clock.Now().UTC()), int64(in.ID))
		st.Exec(`UPDATE api_keys SET revoked_at=? WHERE user_id=? AND revoked_at IS NULL`, db.FormatUTC(s.clock.Now().UTC()), int64(in.ID))
		if s.sessions != nil {
			st.Do(func() error { return s.sessions.DeleteAllTx(c, tx, int64(in.ID)) })
		}
		return st.Err
	}))
}
func (s *Service) ReactivateUser(ctx *app.Ctx, in api.IDIn) (*ActionOut, error) {
	u, err := s.requireUserByID(ctx.Context, int64(in.ID))
	if err != nil || strings.HasSuffix(u.Email, "@deleted.invalid") {
		return nil, api.ErrOr(err, api.Invalid("注销账号不能重新启用。"))
	}
	return api.Action("账号已重新启用。", s.d.ExecTx(ctx.Context, `UPDATE users SET is_active=1,deactivation_note='',updated_at=? WHERE id=?`, db.FormatUTC(s.clock.Now().UTC()), int64(in.ID)))
}
func (s *Service) GetUserDetail(ctx *app.Ctx, in api.IDIn) (*UserDetailResult, error) {
	uid, rd := int64(in.ID), s.d.ReadPool()
	u, err := s.requireUserByID(ctx.Context, uid)
	if err != nil {
		return nil, err
	}
	gas, contactResults, err := loadUserItems(ctx.Context, rd, uid, ctx.Viewer != nil && (ctx.Viewer.Superuser || ctx.Viewer.HasCap(CapContactsView)))
	roles, rulesMap, loginRaw := []string(nil), map[app.Feature]bool(nil), sql.NullString{}
	db.Assign(&err, &roles, func() ([]string, error) { return userRoles(ctx.Context, rd, uid) })
	db.Assign(&err, &rulesMap, func() (map[app.Feature]bool, error) { return featureUserRules(ctx.Context, rd, uid) })
	db.Run(&err, func() error {
		return rd.QueryRowContext(ctx.Context, `SELECT last_login_at FROM users WHERE id=?`, u.ID).Scan(&loginRaw)
	})
	rulesStr := map[string]bool{}
	for f, allowed := range rulesMap {
		rulesStr[string(f)] = allowed
	}
	isDeleted := strings.HasSuffix(u.Email, "@deleted.invalid")
	if ctx.Viewer != nil && !ctx.Viewer.Superuser {
		u.Email, u.EmailNorm = "", ""
	}
	return &UserDetailResult{LastLoginAt: db.NullTime(loginRaw), IsDeleted: isDeleted, OwnAccount: ctx.Viewer != nil && ctx.Viewer.ID == u.ID, User: u, Roles: roles, Rules: rulesStr, GameAccounts: mapGameResults(gas), Contacts: contactResults}, err
}
func (s *Service) UpdateUserRoles(ctx *app.Ctx, in UpdateUserRolesInput) (*UpdateUserRolesResult, error) {
	if _, err := api.RequireSuper(ctx); err != nil {
		return nil, err
	}
	validRoles := map[string]bool{RoleContentEditor: true, RoleCertifiedAuthor: true, RoleTournamentAdmin: true}
	dbRoles, err := db.QueryCol[string](ctx.Context, s.d.ReadPool(), `SELECT role FROM user_roles UNION SELECT role FROM feature_role_restrictions`)
	if err != nil {
		return nil, err
	}
	for _, r := range dbRoles {
		if r != RoleSJTU && r != RoleExternal && r != RoleContributor {
			validRoles[r] = true
		}
	}
	unique, seen := []string{}, map[string]bool{}
	for _, r := range in.Roles {
		if !validRoles[r] {
			return nil, api.Invalid("未知或非存库角色: " + r)
		}
		if !seen[r] {
			unique, seen[r] = append(unique, r), true
		}
	}
	if _, err := s.requireUserByID(ctx.Context, int64(in.ID)); err != nil {
		return nil, err
	}
	ts := db.FormatUTC(s.clock.Now().UTC())
	return &UpdateUserRolesResult{Result: "ok", Roles: unique, Message: "角色已更新。"}, s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		st := tx.Step(c)
		st.Exec(`DELETE FROM user_roles WHERE user_id=?`, int64(in.ID))
		for _, r := range unique {
			st.Exec(`INSERT INTO user_roles (user_id,role,created_at) VALUES (?,?,?)`, int64(in.ID), r, ts)
		}
		return st.Err
	})
}

const (
	GroupNameMax, GroupDescMax, TitleTotalMax, TitleEachMax = 20, 200, 20, 10
	MemberSearchLimit, MemberArticlesOnPage                 = 10, 10
	memberJoinedWhere                                       = `u.is_active = 1 AND u.email_verified_at IS NOT NULL`
	memberGroupCols                                         = `id, name, description, is_visible, sort_order, version, created_at, updated_at`
)

var titleSeparators = regexp.MustCompile(`[、/／,，;；]+`)

type (
	MemberCard struct {
		AvatarImageID        *int64            `json:"avatar_image_id"`
		DefaultAvatarImageID *int64            `json:"default_avatar_image_id"`
		UserID               int64             `json:"user_id"`
		Number               int               `json:"number"`
		Nickname             string            `json:"nickname"`
		Motto                string            `json:"motto"`
		MainRole             string            `json:"main_role"`
		Roles                []string          `json:"roles"`
		Ranks                PublicRanksResult `json:"ranks"`
		Groups               []string          `json:"groups"`
		Titles               []string          `json:"titles"`
		Namecard             string            `json:"namecard"`
		Heroes               []string          `json:"heroes"`
	}
	MemberSectionEntry struct {
		Titles []string   `json:"titles"`
		Member MemberCard `json:"member"`
	}
	MemberSection struct {
		ID          int64                `json:"id"`
		Name        string               `json:"name"`
		Description string               `json:"description"`
		Entries     []MemberSectionEntry `json:"entries"`
	}
	ShowcaseInput struct {
		Role string `query:"role"`
	}
	ShowcaseResult struct {
		BannerImageID *int64          `json:"banner_image_id"`
		Sections      []MemberSection `json:"sections"`
		Members       []MemberCard    `json:"members"`
		Total         int             `json:"total"`
		Role          string          `json:"role"`
		Filtering     bool            `json:"filtering"`
	}
	MemberGroupRef struct {
		ID     int64    `json:"id"`
		Name   string   `json:"name"`
		Titles []string `json:"titles"`
	}
	MemberArticleRef struct {
		ID               int64      `json:"id"`
		Slug             string     `json:"slug"`
		Title            string     `json:"title"`
		FirstPublishedAt *time.Time `json:"first_published_at,omitempty"`
	}
	PublicGameAccount struct {
		Battletag   string `json:"battletag"`
		RankTank    string `json:"rank_tank,omitempty"`
		RankDamage  string `json:"rank_damage,omitempty"`
		RankSupport string `json:"rank_support,omitempty"`
	}
	PublicContact struct {
		Type      string `json:"type"`
		TypeLabel string `json:"type_label"`
		Value     string `json:"value"`
	}
	MemberPage struct {
		Card         MemberCard          `json:"card"`
		Groups       []MemberGroupRef    `json:"groups"`
		Articles     []MemberArticleRef  `json:"articles"`
		GameAccounts []PublicGameAccount `json:"game_accounts"`
		Contacts     []PublicContact     `json:"contacts"`
		ArticleCount int                 `json:"article_count"`
		IsOwner      bool                `json:"is_owner"`
	}
	MemberGroup struct {
		ID          int64     `json:"id"`
		Name        string    `json:"name"`
		Description string    `json:"description"`
		IsVisible   bool      `json:"is_visible"`
		SortOrder   int       `json:"sort_order"`
		Version     int64     `json:"version"`
		CreatedAt   time.Time `json:"created_at"`
		UpdatedAt   time.Time `json:"updated_at"`
	}
	GroupMember struct {
		ID                   int64  `json:"id"`
		UserID               int64  `json:"user_id"`
		Nickname             string `json:"nickname"`
		Email                string `json:"email,omitempty"`
		Title                string `json:"title"`
		SortOrder            int    `json:"sort_order"`
		Joined               bool   `json:"joined"`
		AvatarImageID        *int64 `json:"avatar_image_id"`
		DefaultAvatarImageID *int64 `json:"default_avatar_image_id"`
		IsActive             bool   `json:"is_active"`
	}
	GroupDetail struct {
		Group   MemberGroup   `json:"group"`
		Members []GroupMember `json:"members"`
	}
	GroupSummary struct {
		MemberGroup
		MemberCount int `json:"member_count"`
	}
	GroupChanges struct {
		Name        *string `json:"name,omitempty"`
		Description *string `json:"description,omitempty"`
		IsVisible   *bool   `json:"is_visible,omitempty"`
		SortOrder   *int    `json:"sort_order,omitempty"`
	}
	GroupSaveResult struct {
		Version int64               `json:"version"`
		Saved   []string            `json:"saved"`
		Fields  map[string][]string `json:"fields,omitempty"`
		SavedAt time.Time           `json:"saved_at"`
	}
	MemberPerson struct {
		UserID   int64  `json:"user_id"`
		Nickname string `json:"nickname"`
		Email    string `json:"email,omitempty"`
	}
)

func SplitTitles(value string) []string {
	out := []string{}
	for _, p := range titleSeparators.Split(value, -1) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
func ValidateTitle(title string) (string, string) {
	const msg = "每个职务最多 10 字，多个职务用顿号分开，合起来最多 20 字。"
	if title = strings.TrimSpace(title); utf8.RuneCountInString(title) > TitleTotalMax || slices.ContainsFunc(SplitTitles(title), func(p string) bool { return utf8.RuneCountInString(p) > TitleEachMax }) {
		return title, msg
	}
	return title, ""
}
func AvatarRole(main, flex string) string {
	if validRole(main) {
		return main
	}
	if roles := ParseRoles(flex); len(roles) > 0 {
		return roles[0]
	}
	return ""
}
func hydrateMemberCard(c *MemberCard, flex string, showRank bool, gas []GameAccount, pool []media.PoolImage, now time.Time) {
	c.MainRole, c.Groups, c.Titles = api.If(validRole(c.MainRole), c.MainRole, ""), []string{}, []string{}
	if c.Heroes == nil {
		c.Heroes = []string{}
	}
	c.Roles, c.Ranks = PublicPositions(c.MainRole, flex), CalculatePublicRanks(gas, showRank, now)
	c.DefaultAvatarImageID = media.PickAvatar(pool, c.UserID, AvatarRole(c.MainRole, flex))
}
func (s *Service) ShowcaseMembers(ctx context.Context, in ShowcaseInput, now time.Time) (*ShowcaseResult, error) {
	role := api.If(validRole(in.Role) || in.Role == "flex", in.Role, "")
	val, err := db.Cached(s.d, fmt.Sprintf("members:%s:%d", role, now.Unix()/2), func() (ShowcaseResult, error) {
		rd, order, cards, flexes, shows := s.d.ReadPool(), []int64(nil), map[int64]*MemberCard{}, map[int64]string{}, map[int64]bool{}
		pool, sections, secIdx, banner := []media.PoolImage(nil), []MemberSection(nil), map[int64]int{}, (*int64)(nil)
		if err := db.Parallel(
			func() error {
				_, e := db.QueryAll(ctx, rd, func(r db.Scanner) (int64, error) {
					c, flex, show, heroesRaw := MemberCard{}, "", 0, ""
					if e := r.Scan(&c.UserID, &c.Nickname, &c.Motto, &c.MainRole, &flex, &show, &c.AvatarImageID, &c.Namecard, &heroesRaw); e != nil {
						return 0, e
					}
					c.Heroes = decodeStringList(heroesRaw)
					c.Number, order, cards[c.UserID], flexes[c.UserID], shows[c.UserID] = len(order)+1, append(order, c.UserID), &c, flex, show == 1
					return c.UserID, nil
				}, `SELECT u.id, u.nickname, u.motto, u.main_role, u.flex_roles, u.show_rank, u.avatar_image_id, u.namecard, u.heroes_json FROM users u WHERE `+memberJoinedWhere+` ORDER BY u.created_at, u.id`)
				return e
			},
			func() (e error) { pool, e = media.LoadPool(ctx, rd, "default_avatar"); return },
			func() (e error) { banner, e = media.Banner(ctx, rd, "members"); return },
			func() (e error) {
				sections, e = db.QueryAll(ctx, rd, func(r db.Scanner) (sec MemberSection, e error) {
					e = r.Scan(&sec.ID, &sec.Name, &sec.Description)
					sec.Entries, secIdx[sec.ID] = []MemberSectionEntry{}, len(secIdx)
					return sec, e
				}, `SELECT id, name, description FROM member_groups WHERE is_visible = 1 AND name <> '' ORDER BY sort_order, name, id`)
				return
			},
		); err != nil {
			return ShowcaseResult{}, err
		}
		gas, err := LoadGameAccounts(ctx, rd, order)
		if err != nil {
			return ShowcaseResult{}, err
		}
		for id, c := range cards {
			hydrateMemberCard(c, flexes[id], shows[id], gas[id], pool, now)
		}
		if len(sections) > 0 {
			if _, err := db.QueryAll(ctx, rd, func(r db.Scanner) (int64, error) {
				var gid, uid int64
				var title string
				if err := r.Scan(&gid, &uid, &title); err != nil {
					return 0, err
				}
				if i, ok := secIdx[gid]; ok && cards[uid] != nil {
					c, titles := cards[uid], SplitTitles(title)
					c.Groups = append(c.Groups, sections[i].Name)
					for _, t := range titles {
						if !slices.Contains(c.Titles, t) {
							c.Titles = append(c.Titles, t)
						}
					}
					sections[i].Entries = append(sections[i].Entries, MemberSectionEntry{Titles: titles, Member: MemberCard{UserID: uid}})
				}
				return uid, nil
			}, `SELECT g.group_id, g.user_id, g.title FROM member_group_memberships g JOIN member_groups mg ON mg.id=g.group_id JOIN users u ON u.id=g.user_id WHERE mg.is_visible=1 AND mg.name<>'' ORDER BY mg.sort_order, mg.name, mg.id, g.sort_order, u.nickname, g.id`); err != nil {
				return ShowcaseResult{}, err
			}
			for i := range sections {
				for j := range sections[i].Entries {
					sections[i].Entries[j].Member = *cards[sections[i].Entries[j].Member.UserID]
				}
			}
		}
		res := ShowcaseResult{Sections: sections, Members: []MemberCard{}, Total: len(order), Role: role, Filtering: role != "", BannerImageID: banner}
		for _, id := range order {
			if c := cards[id]; (role != "flex" || len(c.Roles) == 3) && (role == "" || role == "flex" || slices.Contains(c.Roles, role)) {
				res.Members = append(res.Members, *c)
			}
		}
		return res, nil
	})
	// 334: the whole list in a fresh random order on every request (the
	// user); a copy, so the cached result keeps its order. Groups keep the
	// order set in the back office.
	val.Members = slices.Clone(val.Members)
	mrand.Shuffle(len(val.Members), func(i, j int) { val.Members[i], val.Members[j] = val.Members[j], val.Members[i] })
	return &val, err
}
func (s *Service) MemberDetail(ctx *app.Ctx, userID int64) (*MemberPage, error) {
	rd, c, flex, show, showContacts, heroesRaw := s.d.ReadPool(), MemberCard{}, "", 0, 0, ""
	if err := api.Found(rd.QueryRowContext(ctx.Context, `SELECT u.id, u.nickname, u.motto, u.main_role, u.flex_roles, u.show_rank, u.show_contacts, u.avatar_image_id, u.namecard, u.heroes_json FROM users u WHERE u.id=? AND `+memberJoinedWhere, userID).Scan(&c.UserID, &c.Nickname, &c.Motto, &c.MainRole, &flex, &show, &showContacts, &c.AvatarImageID, &c.Namecard, &heroesRaw), "没有这位成员。"); err != nil {
		return nil, err
	}
	c.Heroes = decodeStringList(heroesRaw)
	gas, pool, pubContacts, groups, count, articles := map[int64][]GameAccount(nil), []media.PoolImage(nil), []PublicContact{}, []MemberGroupRef(nil), 0, []MemberArticleRef(nil)
	err := db.Parallel(
		func() (e error) { gas, e = LoadGameAccounts(ctx.Context, rd, []int64{userID}); return },
		func() (e error) { pool, e = media.LoadPool(ctx.Context, rd, "default_avatar"); return },
		func() (e error) {
			if showContacts == 1 {
				pubContacts, e = db.QueryAll(ctx.Context, rd, func(r db.Scanner) (PublicContact, error) {
					var ct, val string
					err := r.Scan(&ct, &val)
					return PublicContact{Type: ct, TypeLabel: api.If(AllContactTypes[ct] != "", AllContactTypes[ct], ct), Value: val}, err
				}, `SELECT type, value FROM contacts WHERE user_id=? ORDER BY id`, userID)
			}
			return
		},
		func() (e error) {
			groups, e = db.QueryAll(ctx.Context, rd, func(r db.Scanner) (ref MemberGroupRef, err error) {
				var title string
				err = r.Scan(&ref.ID, &ref.Name, &title)
				ref.Titles = SplitTitles(title)
				return
			}, `SELECT g.id, g.name, m.title FROM member_group_memberships m JOIN member_groups g ON g.id=m.group_id WHERE m.user_id=? AND g.is_visible=1 AND g.name<>'' ORDER BY g.sort_order, g.name, g.id`, userID)
			return
		},
		func() (e error) {
			count, e = db.Count(ctx.Context, rd, `SELECT COUNT(*) FROM pages p JOIN articles a ON a.page_id=p.id WHERE p.kind='article' AND p.live=1 AND a.author_id=?`, userID)
			return
		},
		func() (e error) {
			articles, e = db.QueryAll(ctx.Context, rd, func(r db.Scanner) (a MemberArticleRef, err error) {
				var first sql.NullString
				err = r.Scan(&a.ID, &a.Slug, &a.Title, &first)
				a.FirstPublishedAt = db.NullTime(first)
				return
			}, `SELECT p.id, p.slug, p.title, p.first_published_at FROM pages p JOIN articles a ON a.page_id=p.id WHERE p.kind='article' AND p.live=1 AND a.author_id=? ORDER BY p.first_published_at DESC, p.id DESC LIMIT ?`, userID, MemberArticlesOnPage)
			return
		},
	)
	if err != nil {
		return nil, err
	}
	hydrateMemberCard(&c, flex, show == 1, gas[userID], pool, ctx.Now().UTC())
	pubGames := make([]PublicGameAccount, 0, len(gas[userID]))
	for _, ga := range gas[userID] {
		item := PublicGameAccount{Battletag: ga.Battletag}
		if show == 1 {
			item.RankTank, item.RankDamage, item.RankSupport = FormatRank(ga.RankTank), FormatRank(ga.RankDamage), FormatRank(ga.RankSupport)
		}
		pubGames = append(pubGames, item)
	}
	return &MemberPage{Card: c, Groups: groups, Articles: articles, GameAccounts: pubGames, Contacts: pubContacts, ArticleCount: count, IsOwner: ctx.Viewer != nil && ctx.Viewer.ID == userID}, nil
}
func scanMemberGroup(row db.Scanner, extra ...any) (g MemberGroup, err error) {
	var vis int
	var created, updated string
	err = row.Scan(append([]any{&g.ID, &g.Name, &g.Description, &vis, &g.SortOrder, &g.Version, &created, &updated}, extra...)...)
	g.IsVisible, g.CreatedAt, g.UpdatedAt = vis == 1, db.MustTime(created), db.MustTime(updated)
	return
}
func getMemberGroup(ctx context.Context, q db.DBTX, id int64) (*MemberGroup, error) {
	g, err := scanMemberGroup(q.QueryRowContext(ctx, `SELECT `+memberGroupCols+` FROM member_groups WHERE id=?`, id))
	return &g, api.Found(err, "分组不存在")
}
func groupDetail(ctx context.Context, q db.DBTX, id int64, withEmail bool) (*GroupDetail, error) {
	g, pool, err := (*MemberGroup)(nil), []media.PoolImage(nil), error(nil)
	db.Assign(&err, &g, func() (*MemberGroup, error) { return getMemberGroup(ctx, q, id) })
	db.Assign(&err, &pool, func() ([]media.PoolImage, error) { return media.LoadPool(ctx, q, "default_avatar") })
	if err != nil {
		return nil, err
	}
	members, err := db.QueryAll(ctx, q, func(r db.Scanner) (m GroupMember, err error) {
		joined, active, main, flex := 0, 0, "", ""
		err = r.Scan(&m.ID, &m.UserID, &m.Nickname, &m.Email, &m.Title, &m.SortOrder, &joined, &m.AvatarImageID, &main, &flex, &active)
		m.Joined, m.IsActive, m.Email = joined == 1, active == 1, api.If(withEmail, m.Email, "")
		m.DefaultAvatarImageID = media.PickAvatar(pool, m.UserID, AvatarRole(main, flex))
		return
	}, `SELECT m.id, m.user_id, u.nickname, u.email, m.title, m.sort_order, CASE WHEN `+memberJoinedWhere+` THEN 1 ELSE 0 END, u.avatar_image_id, u.main_role, u.flex_roles, u.is_active FROM member_group_memberships m JOIN users u ON u.id=m.user_id WHERE m.group_id=? ORDER BY m.sort_order, m.id`, id)
	return &GroupDetail{Group: *g, Members: members}, err
}
func (s *Service) ListMemberGroups(ctx *app.Ctx) ([]GroupSummary, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return nil, err
	}
	return db.QueryAll(ctx.Context, s.d.ReadPool(), func(r db.Scanner) (GroupSummary, error) {
		var n int
		g, err := scanMemberGroup(r, &n)
		return GroupSummary{MemberGroup: g, MemberCount: n}, err
	}, `SELECT `+memberGroupCols+`, (SELECT COUNT(*) FROM member_group_memberships m WHERE m.group_id=member_groups.id) FROM member_groups ORDER BY sort_order, name, id`)
}
func (s *Service) GetMemberGroup(ctx *app.Ctx, id int64) (*GroupDetail, error) {
	v, err := api.RequireCap(ctx, CapMemberGroups)
	if err != nil {
		return nil, err
	}
	return groupDetail(ctx.Context, s.d.ReadPool(), id, v.Superuser)
}
func (s *Service) CreateMemberGroup(ctx *app.Ctx) (*MemberGroup, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return nil, err
	}
	now := db.FormatUTC(ctx.Now().UTC())
	var g *MemberGroup
	return g, s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		id, err := db.InsertID(txCtx, tx, `INSERT INTO member_groups (name, description, is_visible, sort_order, version, created_at, updated_at) VALUES ('', '', 1, COALESCE((SELECT MAX(sort_order)+1 FROM member_groups), 0), 1, ?, ?)`, now, now)
		if err == nil {
			g, err = getMemberGroup(txCtx, tx, id)
		}
		return err
	})
}
func (s *Service) UpdateMemberGroup(ctx *app.Ctx, id, baseVersion int64, ch GroupChanges) (*GroupSaveResult, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return nil, err
	}
	now := ctx.Now().UTC()
	res := &GroupSaveResult{Fields: map[string][]string{}, SavedAt: now}
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		g, err := getMemberGroup(txCtx, tx, id)
		if err != nil || baseVersion != g.Version {
			return api.ErrOr(err, api.NewErr(409, "stale", "另一个人刚改过，已换成最新内容"))
		}
		var sets []string
		var args []any
		set := func(f string, val any) {
			sets, args, res.Saved = append(sets, f+"=?"), append(args, val), append(res.Saved, f)
		}
		if ch.Name != nil {
			name := strings.TrimSpace(*ch.Name)
			if utf8.RuneCountInString(name) > GroupNameMax {
				res.Fields["name"] = []string{fmt.Sprintf("名称最多 %d 字。", GroupNameMax)}
			} else if name != g.Name {
				var n int
				if name != "" {
					if n, err = db.Count(txCtx, tx, `SELECT COUNT(*) FROM member_groups WHERE lower(name)=lower(?) AND id<>?`, name, id); err != nil {
						return err
					}
				}
				if n > 0 {
					res.Fields["name"] = []string{"已经有同名的分组了。"}
				} else {
					set("name", name)
				}
			}
		}
		if ch.Description != nil {
			if d := strings.TrimSpace(*ch.Description); utf8.RuneCountInString(d) > GroupDescMax {
				res.Fields["description"] = []string{fmt.Sprintf("简介最多 %d 字。", GroupDescMax)}
			} else if d != g.Description {
				set("description", d)
			}
		}
		if ch.IsVisible != nil && *ch.IsVisible != g.IsVisible {
			set("is_visible", db.BoolInt(*ch.IsVisible))
		}
		if ch.SortOrder != nil {
			if *ch.SortOrder < 0 || *ch.SortOrder > 32767 {
				res.Fields["sort_order"] = []string{"排序要在 0 到 32767 之间。"}
			} else if *ch.SortOrder != g.SortOrder {
				set("sort_order", *ch.SortOrder)
			}
		}
		res.Version = g.Version
		if len(sets) > 0 {
			sets, args = append(sets, "version=version+1", "updated_at=?"), append(args, db.FormatUTC(now), id)
			if err := db.Exec(txCtx, tx, `UPDATE member_groups SET `+strings.Join(sets, ", ")+` WHERE id=?`, args...); err != nil {
				return err
			}
			res.Version++
		}
		return nil
	})
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return nil, api.FieldErr("name", "已经有同名的分组了。")
	}
	if len(res.Fields) == 0 {
		res.Fields = nil
	}
	return res, err
}
func (s *Service) DeleteMemberGroup(ctx *app.Ctx, id int64) error {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return err
	}
	return s.d.WriteTx(ctx.Context, func(c context.Context, tx *db.Tx) error {
		return api.ExecOne(c, tx, "分组不存在", `DELETE FROM member_groups WHERE id=?`, id)
	})
}
func (s *Service) SearchGroupPeople(ctx *app.Ctx, groupID int64, query string) ([]MemberPerson, error) {
	v, err := api.RequireCap(ctx, CapMemberGroups)
	if err != nil || strings.TrimSpace(query) == "" {
		return []MemberPerson{}, err
	}
	like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(query)) + "%"
	cond, args := `u.nickname LIKE ? ESCAPE '\'`, []any{like}
	if v.Superuser {
		cond, args = `(u.nickname LIKE ? ESCAPE '\' OR u.email LIKE ? ESCAPE '\')`, append(args, like)
	}
	return db.QueryAll(ctx.Context, s.d.ReadPool(), func(r db.Scanner) (p MemberPerson, err error) {
		err = r.Scan(&p.UserID, &p.Nickname, &p.Email)
		p.Email = api.If(v.Superuser, p.Email, "")
		return
	}, `SELECT u.id, u.nickname, u.email FROM users u WHERE `+memberJoinedWhere+` AND `+cond+` AND u.id NOT IN (SELECT user_id FROM member_group_memberships WHERE group_id=?) ORDER BY u.nickname, u.id LIMIT ?`, append(args, groupID, MemberSearchLimit)...)
}
func (s *Service) AddGroupMember(ctx *app.Ctx, groupID, userID int64) (*GroupDetail, error) {
	v, err := api.RequireCap(ctx, CapMemberGroups)
	if err != nil {
		return nil, err
	}
	var d *GroupDetail
	return d, s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if _, err := getMemberGroup(txCtx, tx, groupID); err != nil {
			return err
		}
		var nick string
		if err := tx.QueryRowContext(txCtx, `SELECT nickname FROM users u WHERE u.id=? AND `+memberJoinedWhere, userID).Scan(&nick); err != nil {
			return api.If[error](errors.Is(err, sql.ErrNoRows), api.FieldErr("user_id", "只能加已加入的用户：账号没有停用，并且验证过邮箱。"), err)
		}
		if n, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM member_group_memberships WHERE group_id=? AND user_id=?`, groupID, userID); err != nil || n > 0 {
			return api.ErrOr(err, api.FieldErr("user_id", fmt.Sprintf("「%s」已经在这个分组里了。", nick)))
		}
		if err := db.Exec(txCtx, tx, `INSERT INTO member_group_memberships (group_id, user_id, title, sort_order) VALUES (?, ?, '', COALESCE((SELECT MAX(sort_order)+1 FROM member_group_memberships WHERE group_id=?), 0))`, groupID, userID, groupID); err != nil {
			return err
		}
		d, err = groupDetail(txCtx, tx, groupID, v.Superuser)
		return err
	})
}
func (s *Service) withMembership(ctx *app.Ctx, membershipID int64, fn func(context.Context, *db.Tx, int64) error) (*GroupDetail, error) {
	v, err := api.RequireCap(ctx, CapMemberGroups)
	if err != nil {
		return nil, err
	}
	var d *GroupDetail
	return d, s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		var gid int64
		if err := api.Found(tx.QueryRowContext(txCtx, `SELECT group_id FROM member_group_memberships WHERE id=?`, membershipID).Scan(&gid), "分组成员不存在"); err != nil {
			return err
		}
		if err := fn(txCtx, tx, gid); err != nil {
			return err
		}
		d, err = groupDetail(txCtx, tx, gid, v.Superuser)
		return err
	})
}
func (s *Service) RemoveGroupMember(ctx *app.Ctx, membershipID int64) (*GroupDetail, error) {
	return s.withMembership(ctx, membershipID, func(txCtx context.Context, tx *db.Tx, _ int64) error {
		return db.Exec(txCtx, tx, `DELETE FROM member_group_memberships WHERE id=?`, membershipID)
	})
}
func (s *Service) MoveGroupMember(ctx *app.Ctx, membershipID int64, step int) (*GroupDetail, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil || (step != -1 && step != 1) {
		return nil, api.ErrOr(err, api.FieldErr("step", "只能上移或下移一位。"))
	}
	return s.withMembership(ctx, membershipID, func(txCtx context.Context, tx *db.Tx, gid int64) error {
		ids, err := db.QueryCol[int64](txCtx, tx, `SELECT id FROM member_group_memberships WHERE group_id=? ORDER BY sort_order, id`, gid)
		if err != nil {
			return err
		}
		if idx, other := slices.Index(ids, membershipID), slices.Index(ids, membershipID)+step; idx >= 0 && other >= 0 && other < len(ids) {
			ids[idx], ids[other] = ids[other], ids[idx]
		}
		st := tx.Step(txCtx)
		for n, id := range ids {
			st.Exec(`UPDATE member_group_memberships SET sort_order=? WHERE id=?`, n, id)
		}
		return st.Err
	})
}
func (s *Service) SetGroupMemberTitle(ctx *app.Ctx, membershipID int64, title string) (*GroupDetail, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return nil, err
	}
	title, msg := ValidateTitle(title)
	if msg != "" {
		return nil, api.FieldErr("title", msg)
	}
	return s.withMembership(ctx, membershipID, func(txCtx context.Context, tx *db.Tx, _ int64) error {
		return db.Exec(txCtx, tx, `UPDATE member_group_memberships SET title=? WHERE id=?`, title, membershipID)
	})
}

type (
	groupsOut struct {
		Groups []GroupSummary `json:"groups"`
	}
	groupOut struct {
		Group *MemberGroup `json:"group"`
	}
	peopleResults struct {
		Results []MemberPerson `json:"results"`
	}
	groupPeopleQIn struct {
		ID api.ID `path:"id"`
		Q  string `query:"q"`
	}
	addGroupMemberIn struct {
		ID     api.ID `path:"id"`
		UserID int64  `json:"user_id"`
	}
	moveMemberIn struct {
		ID   api.ID `path:"id"`
		Step int    `json:"step"`
	}
	titleMemberIn struct {
		ID    api.ID `path:"id"`
		Title string `json:"title"`
	}
)

func (s *Service) registerMemberRoutes(r *api.Registry) {
	api.Get(r, "/api/members", api.Public, func(ctx *app.Ctx, in ShowcaseInput) (*ShowcaseResult, error) {
		return s.ShowcaseMembers(ctx.Context, in, ctx.Now().UTC())
	})
	api.Get(r, "/api/members/{id}", api.Public, func(ctx *app.Ctx, in api.IDIn) (*MemberPage, error) { return s.MemberDetail(ctx, int64(in.ID)) })
	cap, nav, nl := api.Cap(CapMemberGroups), api.Nav("members", "groups"), api.NoLimit("后台，有能力的门")
	api.Get(r, "/api/admin/member-groups", cap, func(ctx *app.Ctx, _ struct{}) (groupsOut, error) {
		g, err := s.ListMemberGroups(ctx)
		return groupsOut{Groups: g}, err
	}, nav)
	api.Post(r, "/api/admin/member-groups", cap, func(ctx *app.Ctx, _ struct{}) (groupOut, error) {
		g, err := s.CreateMemberGroup(ctx)
		return groupOut{Group: g}, err
	}, nav, nl)
	api.Get(r, "/api/admin/member-groups/{id}", cap, func(ctx *app.Ctx, in api.IDIn) (*GroupDetail, error) { return s.GetMemberGroup(ctx, int64(in.ID)) }, nav)
	api.Patch(r, "/api/admin/member-groups/{id}", cap, func(ctx *app.Ctx, in api.PatchFor[GroupChanges]) (*GroupSaveResult, error) {
		return s.UpdateMemberGroup(ctx, int64(in.ID), in.BaseVersion, in.Changes)
	}, nav, api.NoLimit("后台自动保存"))
	api.Delete(r, "/api/admin/member-groups/{id}", cap, func(ctx *app.Ctx, in api.IDIn) (api.ResultOut, error) {
		return api.OK(s.DeleteMemberGroup(ctx, int64(in.ID)))
	}, nav, nl)
	api.Get(r, "/api/admin/member-groups/{id}/people", cap, func(ctx *app.Ctx, in groupPeopleQIn) (peopleResults, error) {
		res, err := s.SearchGroupPeople(ctx, int64(in.ID), in.Q)
		return peopleResults{Results: res}, err
	}, nav)
	api.Post(r, "/api/admin/member-groups/{id}/people", cap, func(ctx *app.Ctx, in addGroupMemberIn) (*GroupDetail, error) {
		return s.AddGroupMember(ctx, int64(in.ID), in.UserID)
	}, nav, nl)
	api.Delete(r, "/api/admin/member-group-people/{id}", cap, func(ctx *app.Ctx, in api.IDIn) (*GroupDetail, error) { return s.RemoveGroupMember(ctx, int64(in.ID)) }, nav, nl)
	api.Post(r, "/api/admin/member-group-people/{id}/move", cap, func(ctx *app.Ctx, in moveMemberIn) (*GroupDetail, error) {
		return s.MoveGroupMember(ctx, int64(in.ID), in.Step)
	}, nav, nl)
	api.Post(r, "/api/admin/member-group-people/{id}/title", cap, func(ctx *app.Ctx, in titleMemberIn) (*GroupDetail, error) {
		return s.SetGroupMemberTitle(ctx, int64(in.ID), in.Title)
	}, nav, nl)
	s.registerTeamRoutes(r)
}
