package accounts

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
)

type User struct {
	ID                  int64
	Email, EmailNorm    string
	PasswordHash        string `json:"-"`
	Nickname            string
	IsSJTU              bool
	AgreedTermsAt       time.Time
	AgreedCrossBorderAt time.Time
	EmailVerifiedAt     *time.Time
	PasswordChangedAt   *time.Time
	Version             int64
	IsActive            bool
	IsSuperuser         bool
	DeactivationNote    string
	Motto, MainRole     string
	FlexRoles           string
	ShowRank            bool
	ShowContacts        bool
	AvatarImageID       *int64
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

func (u *User) EmailVerified() bool {
	return u != nil && u.EmailVerifiedAt != nil && !u.EmailVerifiedAt.IsZero()
}

type AvatarSubmission struct {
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

type GameAccount struct {
	ID, Version, UserID                  int64
	Battletag, BattletagNorm             string
	RankTank, RankDamage, RankSupport    *int
	RanksUpdatedAt, CreatedAt, UpdatedAt time.Time
}

type Contact struct {
	ID, Version, UserID  int64
	Type, Value          string
	CreatedAt, UpdatedAt time.Time
}

type EmailCode struct {
	ID                   int64
	Purpose, EmailNorm   string
	CodeHash             string
	Attempts             int
	CreatedAt, ExpiresAt time.Time
}

type EmailChange struct {
	UserID                 int64
	NewEmail, NewEmailNorm string
	CodeHash               string
	Attempts               int
	CreatedAt, ExpiresAt   time.Time
}

const (
	ContactQQ, ContactWeChat, ContactPhone, ContactOther = "qq", "wechat", "phone", "other"

	RoleContentEditor   = "content_editor"
	RoleCertifiedAuthor = "certified_author"
	RoleTournamentAdmin = "tournament_admin"
	RoleSJTU            = "sjtu_user"
	RoleExternal        = "external_user"
	RoleContributor     = "contributor"

	FeatureTournamentRegister app.Feature = "tournament_register"
	FeatureArticleSubmit      app.Feature = "article_submit"
	FeatureArticleComment     app.Feature = "article_comment"
	FeatureAvatarUpload       app.Feature = "avatar_upload"

	CapAdminEnter         app.Cap = "admin.enter"
	CapArticlesPublishOwn app.Cap = "articles.publish_own"
	CapArticlesEditAny    app.Cap = "articles.edit_any"
	CapArticlesEditAuthor app.Cap = "articles.edit_author"
	CapArticleCategories  app.Cap = "article_categories.manage"
	CapSitePages          app.Cap = "site_pages.manage"
	CapImagesContribute   app.Cap = "images.contribute"
	CapImagesManage       app.Cap = "images.manage"
	CapTournamentsManage  app.Cap = "tournaments.manage"
	CapContactsView       app.Cap = "contacts.view"
	CapCommentsModerate   app.Cap = "comments.moderate"
	CapModerationReview   app.Cap = "moderation.review"
	CapMemberGroups       app.Cap = "member_groups.manage"
	CapActivityView       app.Cap = "activity.view"

	FeatureDeniedMessage   = "你暂时无法使用此功能，如有疑问请联系管理员"
	Top500Score            = 40
	emeraldStart           = 41
	emeraldEnd             = 45
	Top500Tier             = "top500"
	UnrankedLabel          = "未定级"
	Top500Label            = "前 500"
	rankExpirationDuration = 180 * 24 * time.Hour
)

var (
	AllContactTypes = map[string]string{ContactQQ: "QQ", ContactWeChat: "微信", ContactPhone: "手机号", ContactOther: "其他"}
	AllStoredRoles  = []string{RoleContentEditor, RoleCertifiedAuthor, RoleTournamentAdmin}
	RoleOrder       = []string{"tank", "damage", "support"}
	RoleLabels      = map[string]string{"tank": "坦克", "damage": "输出", "support": "支援"}
	allFeatures     = map[app.Feature]struct{}{
		FeatureTournamentRegister: {}, FeatureArticleSubmit: {}, FeatureArticleComment: {}, FeatureAvatarUpload: {},
	}
	roleCaps = map[string][]app.Cap{
		RoleContentEditor: {
			CapAdminEnter, CapArticlesPublishOwn, CapArticlesEditAny, CapArticlesEditAuthor,
			CapArticleCategories, CapSitePages, CapImagesContribute, CapImagesManage,
			CapCommentsModerate, CapModerationReview, CapMemberGroups, CapActivityView,
		},
		RoleCertifiedAuthor: {CapAdminEnter, CapArticlesPublishOwn, CapImagesContribute, CapActivityView},
		RoleTournamentAdmin: {CapAdminEnter, CapTournamentsManage, CapImagesContribute, CapContactsView, CapActivityView},
		RoleContributor:     {CapAdminEnter, CapArticlesPublishOwn, CapImagesContribute},
	}
	linkInText = regexp.MustCompile(`(?i)https?:|www\.|\.(?:com|cn|net|org|top|xyz)\b`)
)

func NormalizeEmail(email string) string         { return strings.ToLower(strings.TrimSpace(email)) }
func NormalizeBattletag(tag string) string       { return strings.ToLower(strings.TrimSpace(tag)) }
func IsValidContactType(t string) bool           { _, ok := AllContactTypes[t]; return ok }
func IsValidFeature(f app.Feature) bool          { _, ok := allFeatures[f]; return ok }
func IsProfileComplete(games, contacts int) bool { return games >= 1 && contacts >= 1 }

func CapsForRole(role string) []app.Cap {
	if caps, ok := roleCaps[role]; ok {
		return append([]app.Cap(nil), caps...)
	}
	return nil
}

func DerivedRoles(isSJTU, isActive, emailVerified, canSubmitArticle bool) []string {
	role := RoleExternal
	if isSJTU {
		role = RoleSJTU
	}
	if isActive && emailVerified && canSubmitArticle {
		return []string{role, RoleContributor}
	}
	return []string{role}
}

func CanUse(user *User, feature app.Feature, userRules map[app.Feature]bool, roleRestrictions map[string]map[app.Feature]bool, storedRoles []string) (bool, error) {
	if user == nil || !user.IsActive {
		return false, nil
	}
	if !IsValidFeature(feature) {
		return false, fmt.Errorf("unknown feature: %s", feature)
	}
	if user.IsSuperuser {
		return true, nil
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
	return user != nil && user.IsActive && viewer != nil && !viewer.Disabled && (user.IsSuperuser || viewer.Superuser || viewer.HasCap(CapAdminEnter))
}

func ParseRoles(value string) []string {
	wanted := map[string]bool{}
	for _, code := range strings.Split(value, ",") {
		wanted[strings.TrimSpace(code)] = true
	}
	out := make([]string, 0, len(RoleOrder))
	for _, role := range RoleOrder {
		if wanted[role] {
			out = append(out, role)
		}
	}
	return out
}

func JoinRoles(codes []string) string { return strings.Join(ParseRoles(strings.Join(codes, ",")), ",") }

func PublicPositions(main, flex string) []string {
	out := []string{}
	if _, ok := RoleLabels[main]; ok {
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

type TierDef struct {
	Key, Label string
	Start      int
}

var TierDefs = []TierDef{
	{"bronze", "青铜", 0}, {"silver", "白银", 5}, {"gold", "黄金", 10},
	{"platinum", "白金", 15}, {"emerald", "翡翠", emeraldStart}, {"diamond", "钻石", 20},
	{"master", "大师", 25}, {"grandmaster", "宗师", 30}, {"champion", "英杰", 35},
}

func ValidRankScore(score int) bool { return score >= 0 && score <= emeraldEnd }

func RankStrength(score int) int {
	if score >= emeraldStart && score <= emeraldEnd {
		return score - emeraldStart + 20
	}
	if score >= 20 && score <= Top500Score {
		return score + 5
	}
	return score
}

func EncodeRank(tier string, division int) (*int, error) {
	if tier == "" || tier == "unranked" {
		return nil, nil
	}
	if tier == Top500Tier {
		s := Top500Score
		return &s, nil
	}
	for _, td := range TierDefs {
		if td.Key == tier {
			if division < 1 || division > 5 {
				return nil, errors.New("段位小阶必须是 1 到 5")
			}
			s := td.Start + (5 - division)
			return &s, nil
		}
	}
	return nil, fmt.Errorf("未知段位梯级: %s", tier)
}

func DecodeRank(score *int) (string, int, error) {
	if score == nil {
		return "", 0, nil
	}
	s := *score
	if s == Top500Score {
		return Top500Tier, 0, nil
	}
	for _, t := range TierDefs {
		if s >= t.Start && s < t.Start+5 {
			return t.Key, 5 - (s - t.Start), nil
		}
	}
	return "", 0, fmt.Errorf("未知段位分数: %d", s)
}

func FormatRank(score *int) string {
	tier, div, err := DecodeRank(score)
	if err != nil || tier == "" {
		return UnrankedLabel
	}
	if tier == Top500Tier {
		return Top500Label
	}
	for _, td := range TierDefs {
		if td.Key == tier {
			return fmt.Sprintf("%s %d", td.Label, div)
		}
	}
	return UnrankedLabel
}

func ParseRankScore(val any) (*int, error) {
	if val == nil {
		return nil, nil
	}
	chk := func(i int, raw any) (*int, error) {
		if !ValidRankScore(i) {
			return nil, fmt.Errorf("非法段位分数: %v", raw)
		}
		return &i, nil
	}
	switch v := val.(type) {
	case int:
		return chk(v, v)
	case int64:
		return chk(int(v), v)
	case float64:
		if float64(int(v)) != v {
			return nil, fmt.Errorf("非法段位分数: %g", v)
		}
		return chk(int(v), v)
	case string:
		if v = strings.TrimSpace(v); v == "" {
			return nil, nil
		}
		i, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("非法段位分数: %s", v)
		}
		return chk(i, v)
	default:
		return nil, errors.New("无法解析段位分数")
	}
}

type PublicRankInfo struct {
	Score     *int   `json:"score"`
	Label     string `json:"label"`
	IsExpired bool   `json:"is_expired"`
}

type PublicRanksResult struct {
	Tank    PublicRankInfo `json:"tank"`
	Damage  PublicRankInfo `json:"damage"`
	Support PublicRankInfo `json:"support"`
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
	return PublicRanksResult{
		Tank:    pick(func(g GameAccount) *int { return g.RankTank }),
		Damage:  pick(func(g GameAccount) *int { return g.RankDamage }),
		Support: pick(func(g GameAccount) *int { return g.RankSupport }),
	}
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
	if tag == "" {
		return errors.New("请填写游戏 ID。")
	}
	if strings.Count(tag, "#") > 1 {
		return errors.New("游戏 ID 最多只能包含一个 #。")
	}
	name, digits, hasHash := strings.Cut(tag, "#")
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("请填写游戏 ID 名称。")
	}
	if strings.ContainsAny(name, "\r\n\t") {
		return errors.New("游戏 ID 不能包含换行符。")
	}
	if l := utf8.RuneCountInString(name); l < 1 || l > 24 {
		return errors.New("游戏 ID 名称长度必须是 1 到 24 个字符。")
	}
	if hasHash {
		digits = strings.TrimSpace(digits)
		if len(digits) < 1 || len(digits) > 8 {
			return errors.New("# 后面的数字后缀长度应为 1 到 8 位，不填后缀请不要输入 #。")
		}
		if !allDigits(digits) {
			return errors.New("# 后面的后缀只能包含数字。")
		}
	}
	return nil
}

func ValidateContact(cType, value string) error {
	t := strings.TrimSpace(value)
	switch cType {
	case ContactQQ:
		if len(t) < 5 || len(t) > 11 || !allDigits(t) {
			return errors.New("QQ 号必须是 5 到 11 位数字。")
		}
	case ContactWeChat:
		if l := utf8.RuneCountInString(t); l < 6 || l > 20 {
			return errors.New("微信号必须是 6 到 20 个字符。")
		}
	case ContactPhone:
		if len(t) != 11 || !strings.HasPrefix(t, "1") || !allDigits(t) {
			return errors.New("手机号必须是 11 位中国大陆手机号。")
		}
	case ContactOther:
		if l := utf8.RuneCountInString(t); l < 1 || l > 64 {
			return errors.New("其他联系方式最多 64 个字符。")
		}
	default:
		return errors.New("未知的联系方式类型。")
	}
	return nil
}

func ValidateMotto(motto string) error {
	if motto = strings.TrimSpace(motto); motto == "" {
		return nil
	}
	if strings.ContainsAny(motto, "\r\n") {
		return errors.New("个人宣言必须为单行。")
	}
	if utf8.RuneCountInString(motto) > 30 {
		return errors.New("个人宣言最多 30 字。")
	}
	if linkInText.MatchString(motto) {
		return errors.New("个人宣言里不能放链接。")
	}
	return nil
}

func ValidateNickname(nick string) error {
	if l := utf8.RuneCountInString(strings.TrimSpace(nick)); l < 2 || l > 16 {
		return errors.New("昵称必须是 2 到 16 个字符。")
	}
	return nil
}
