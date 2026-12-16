package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/app"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/media"
)

const (
	squadNameMax    = 60
	squadSlugMax    = 64
	squadBadgeMax   = 30
	squadTaglineMax = 200
	squadHonorMax   = 60
	squadMaxHonors  = 20
	memberNameMax   = 60
	memberGameMax   = 60
	memberHeroMax   = 30
	memberMaxHero   = 12
	memberNoteMax   = 160
)

var (
	squadSlugRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)
	squadRoles  = []string{"tank", "damage", "support", "flex", "coach"}
	squadKinds  = []string{"team", "coach"}
)

type (
	PublicSquadMember struct {
		ID                   int64             `json:"id"`
		UserID               *int64            `json:"user_id"`
		Name                 string            `json:"name"`
		GameID               string            `json:"game_id"`
		Role                 string            `json:"role"`
		Captain              bool              `json:"captain"`
		Heroes               []string          `json:"heroes"`
		AvatarImageID        *int64            `json:"avatar_image_id"`
		DefaultAvatarImageID *int64            `json:"default_avatar_image_id"`
		Note                 string            `json:"note"`
		Motto                string            `json:"motto"`
		Quote                string            `json:"quote"`
		Ranks                PublicRanksResult `json:"ranks"`
	}
	PublicSquad struct {
		ID      int64               `json:"id"`
		Slug    string              `json:"slug"`
		Name    string              `json:"name"`
		Kind    string              `json:"kind"`
		Badge   string              `json:"badge"`
		Tagline string              `json:"tagline"`
		Honors  []string            `json:"honors"`
		Roster  []PublicSquadMember `json:"roster"`
	}
	PublicTeamsOut struct {
		Teams []PublicSquad `json:"teams"`
	}
	AdminSquadMember struct {
		ID                   int64             `json:"id"`
		SquadID              int64             `json:"squad_id"`
		UserID               *int64            `json:"user_id"`
		UserNickname         string            `json:"user_nickname"`
		UserActive           bool              `json:"user_active"`
		Name                 string            `json:"name"`
		DisplayName          string            `json:"display_name"`
		GameID               string            `json:"game_id"`
		DisplayGameID        string            `json:"display_game_id"`
		Role                 string            `json:"role"`
		Captain              bool              `json:"captain"`
		Heroes               []string          `json:"heroes"`
		AvatarImageID        *int64            `json:"avatar_image_id"`
		DisplayAvatarImageID *int64            `json:"display_avatar_image_id"`
		Note                 string            `json:"note"`
		RankTank             *int              `json:"rank_tank"`
		RankDamage           *int              `json:"rank_damage"`
		RankSupport          *int              `json:"rank_support"`
		DisplayRanks         PublicRanksResult `json:"display_ranks"`
		SortOrder            int               `json:"sort_order"`
		CreatedAt            time.Time         `json:"created_at"`
		UpdatedAt            time.Time         `json:"updated_at"`
		userMotto            string
		userShowRank         bool
		userHeroes           []string
	}
	AdminSquad struct {
		ID        int64              `json:"id"`
		Slug      string             `json:"slug"`
		Name      string             `json:"name"`
		Kind      string             `json:"kind"`
		Badge     string             `json:"badge"`
		Tagline   string             `json:"tagline"`
		Honors    []string           `json:"honors"`
		IsVisible bool               `json:"is_visible"`
		SortOrder int                `json:"sort_order"`
		Version   int64              `json:"version"`
		CreatedAt time.Time          `json:"created_at"`
		UpdatedAt time.Time          `json:"updated_at"`
		Roster    []AdminSquadMember `json:"roster"`
	}
	AdminTeamsOut struct {
		Teams []AdminSquad `json:"teams"`
	}
	CreateSquadIn struct {
		Name      string   `json:"name"`
		Slug      string   `json:"slug,omitempty"`
		Kind      string   `json:"kind,omitempty"`
		Badge     string   `json:"badge,omitempty"`
		Tagline   string   `json:"tagline,omitempty"`
		Honors    []string `json:"honors,omitempty"`
		IsVisible *bool    `json:"is_visible,omitempty"`
		SortOrder *int     `json:"sort_order,omitempty"`
	}
	SquadChanges struct {
		Name      *string   `json:"name,omitempty"`
		Slug      *string   `json:"slug,omitempty"`
		Kind      *string   `json:"kind,omitempty"`
		Badge     *string   `json:"badge,omitempty"`
		Tagline   *string   `json:"tagline,omitempty"`
		Honors    *[]string `json:"honors,omitempty"`
		IsVisible *bool     `json:"is_visible,omitempty"`
		SortOrder *int      `json:"sort_order,omitempty"`
	}
	AddSquadMemberIn struct {
		ID            api.ID   `path:"id"`
		UserID        *int64   `json:"user_id,omitempty"`
		Name          string   `json:"name,omitempty"`
		GameID        string   `json:"game_id,omitempty"`
		Role          string   `json:"role,omitempty"`
		Captain       bool     `json:"captain,omitempty"`
		Heroes        []string `json:"heroes,omitempty"`
		AvatarImageID *int64   `json:"avatar_image_id,omitempty"`
		Note          string   `json:"note,omitempty"`
		RankTank      *int     `json:"rank_tank,omitempty"`
		RankDamage    *int     `json:"rank_damage,omitempty"`
		RankSupport   *int     `json:"rank_support,omitempty"`
		SortOrder     *int     `json:"sort_order,omitempty"`
	}
	UpdateSquadMemberIn struct {
		ID               api.ID    `path:"id"`
		UserID           *int64    `json:"user_id,omitempty"`
		ClearUser        bool      `json:"clear_user,omitempty"`
		Name             *string   `json:"name,omitempty"`
		GameID           *string   `json:"game_id,omitempty"`
		Role             *string   `json:"role,omitempty"`
		Captain          *bool     `json:"captain,omitempty"`
		Heroes           *[]string `json:"heroes,omitempty"`
		AvatarImageID    *int64    `json:"avatar_image_id,omitempty"`
		ClearAvatar      bool      `json:"clear_avatar,omitempty"`
		Note             *string   `json:"note,omitempty"`
		RankTank         *int      `json:"rank_tank,omitempty"`
		ClearRankTank    bool      `json:"clear_rank_tank,omitempty"`
		RankDamage       *int      `json:"rank_damage,omitempty"`
		ClearRankDamage  bool      `json:"clear_rank_damage,omitempty"`
		RankSupport      *int      `json:"rank_support,omitempty"`
		ClearRankSupport bool      `json:"clear_rank_support,omitempty"`
		SortOrder        *int      `json:"sort_order,omitempty"`
	}
)

func cleanStringList(raw []string, maxCount, maxRune int, field, label string) ([]string, error) {
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		v := strings.TrimSpace(s)
		if v == "" {
			continue
		}
		if utf8.RuneCountInString(v) > maxRune {
			return nil, api.FieldErr(field, fmt.Sprintf("每项%s最多 %d 字。", label, maxRune))
		}
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	if len(out) > maxCount {
		return nil, api.FieldErr(field, fmt.Sprintf("%s最多 %d 项。", label, maxCount))
	}
	return out, nil
}

func decodeStringList(raw string) []string {
	var out []string
	if strings.TrimSpace(raw) == "" || json.Unmarshal([]byte(raw), &out) != nil || out == nil {
		return []string{}
	}
	return out
}

func encodeStringList(items []string) string {
	if items == nil {
		items = []string{}
	}
	b, _ := json.Marshal(items)
	return string(b)
}

func validateSquadRole(role string) (string, error) {
	r := strings.ToLower(strings.TrimSpace(role))
	if r == "" {
		return "flex", nil
	}
	if !slices.Contains(squadRoles, r) {
		return "", api.FieldErr("role", "位置只能是 tank、damage、support、flex 或 coach。")
	}
	return r, nil
}

func validateSquadKind(kind string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == "" {
		return "team", nil
	}
	if !slices.Contains(squadKinds, k) {
		return "", api.FieldErr("kind", "组别只能是 team（代表战队）或 coach（教练组）。")
	}
	return k, nil
}

func validateSquadRankScore(score *int, field string) error {
	if score == nil {
		return nil
	}
	if _, _, err := DecodeRank(score); err != nil {
		return api.FieldErr(field, "无效的段位数值（支持 0–45，其中 40 为前 500）。")
	}
	return nil
}

func nullIntPtr(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func ensureImageExists(ctx context.Context, q db.DBTX, id *int64) error {
	if id == nil {
		return nil
	}
	n, err := db.Count(ctx, q, `SELECT COUNT(*) FROM images WHERE id=?`, *id)
	if err != nil {
		return err
	}
	if n == 0 {
		return api.FieldErr("avatar_image_id", "指定的头像图片不存在。")
	}
	return nil
}

func ensureJoinedUser(ctx context.Context, q db.DBTX, userID int64) (nickname, mainRole string, err error) {
	err = q.QueryRowContext(ctx, `SELECT nickname, main_role FROM users u WHERE u.id=? AND `+memberJoinedWhere, userID).Scan(&nickname, &mainRole)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", api.FieldErr("user_id", "只能关联已加入的真实用户：账号未停用且已验证邮箱。")
	}
	return nickname, mainRole, err
}

func squadMemberRows(ctx context.Context, q db.DBTX, where string, args ...any) ([]AdminSquadMember, map[int64]*int64, error) {
	userAvatars := map[int64]*int64{}
	var userIDs []int64
	rows, err := db.QueryAll(ctx, q, func(r db.Scanner) (m AdminSquadMember, err error) {
		var uid, av, uav, rTank, rDmg, rSup sql.NullInt64
		var uNick, uMotto, uHeroesRaw, heroesRaw, cAt, uAt string
		var capInt, uShowRank, uJoined int
		if err = r.Scan(&m.ID, &m.SquadID, &uid, &m.Name, &m.GameID, &m.Role, &capInt, &heroesRaw, &av, &m.Note, &rTank, &rDmg, &rSup, &m.SortOrder, &cAt, &uAt, &uNick, &uMotto, &uShowRank, &uHeroesRaw, &uav, &uJoined); err != nil {
			return m, err
		}
		m.UserID = db.NullInt64(uid)
		m.AvatarImageID = db.NullInt64(av)
		m.RankTank = nullIntPtr(rTank)
		m.RankDamage = nullIntPtr(rDmg)
		m.RankSupport = nullIntPtr(rSup)
		m.Captain = capInt != 0
		m.Heroes = decodeStringList(heroesRaw)
		m.UserNickname = uNick
		m.userMotto = strings.TrimSpace(uMotto)
		m.userShowRank = uShowRank != 0
		m.userHeroes = decodeStringList(uHeroesRaw)
		m.UserActive = m.UserID != nil && uJoined != 0
		if m.UserActive && m.UserID != nil {
			userIDs = append(userIDs, *m.UserID)
			userAvatars[*m.UserID] = db.NullInt64(uav)
		}
		if m.CreatedAt, err = db.ParseUTC(cAt); err != nil {
			return m, err
		}
		m.UpdatedAt, err = db.ParseUTC(uAt)
		return m, err
	}, `SELECT sm.id, sm.squad_id, sm.user_id, sm.name, sm.game_id, sm.role, sm.captain, sm.heroes_json, sm.avatar_image_id, sm.note, sm.rank_tank, sm.rank_damage, sm.rank_support, sm.sort_order, sm.created_at, sm.updated_at, COALESCE(u.nickname, ''), COALESCE(u.motto, ''), COALESCE(u.show_rank, 0), COALESCE(u.heroes_json, '[]'), u.avatar_image_id, CASE WHEN u.id IS NOT NULL AND u.is_active=1 AND u.email_verified_at IS NOT NULL THEN 1 ELSE 0 END FROM squad_members sm LEFT JOIN users u ON u.id=sm.user_id `+where+` ORDER BY sm.sort_order, sm.id`, args...)
	if err != nil {
		return nil, nil, err
	}
	gas, err := LoadGameAccounts(ctx, q, userIDs)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now().UTC()
	unranked := PublicRankInfo{Label: UnrankedLabel}
	for i := range rows {
		m := &rows[i]
		m.DisplayName = m.Name
		if m.DisplayName == "" && m.UserActive {
			m.DisplayName = m.UserNickname
		}
		m.DisplayGameID = m.GameID
		if m.DisplayGameID == "" && m.UserActive && m.UserID != nil {
			if list := gas[*m.UserID]; len(list) > 0 {
				m.DisplayGameID = list[0].Battletag
			}
		}
		m.DisplayAvatarImageID = m.AvatarImageID
		if m.DisplayAvatarImageID == nil && m.UserActive && m.UserID != nil {
			m.DisplayAvatarImageID = userAvatars[*m.UserID]
		}
		ranks := PublicRanksResult{Tank: unranked, Damage: unranked, Support: unranked}
		if m.UserActive && m.UserID != nil {
			ranks = CalculatePublicRanks(gas[*m.UserID], m.userShowRank, now)
		}
		if m.RankTank != nil {
			ranks.Tank = PublicRankInfo{Score: m.RankTank, Label: FormatRank(m.RankTank)}
		}
		if m.RankDamage != nil {
			ranks.Damage = PublicRankInfo{Score: m.RankDamage, Label: FormatRank(m.RankDamage)}
		}
		if m.RankSupport != nil {
			ranks.Support = PublicRankInfo{Score: m.RankSupport, Label: FormatRank(m.RankSupport)}
		}
		m.DisplayRanks = ranks
	}
	return rows, userAvatars, nil
}

func scanAdminSquad(r db.Scanner) (AdminSquad, error) {
	var s AdminSquad
	var honorsRaw, cAt, uAt string
	var vis int
	if err := r.Scan(&s.ID, &s.Slug, &s.Name, &s.Kind, &s.Badge, &s.Tagline, &honorsRaw, &vis, &s.SortOrder, &s.Version, &cAt, &uAt); err != nil {
		return s, err
	}
	if s.Kind == "" {
		s.Kind = "team"
	}
	s.Honors = decodeStringList(honorsRaw)
	s.IsVisible = vis != 0
	s.Roster = []AdminSquadMember{}
	var err error
	if s.CreatedAt, err = db.ParseUTC(cAt); err != nil {
		return s, err
	}
	s.UpdatedAt, err = db.ParseUTC(uAt)
	return s, err
}

const squadSelectCols = `id, slug, name, kind, badge, tagline, honors_json, is_visible, sort_order, version, created_at, updated_at`

func loadAdminSquad(ctx context.Context, q db.DBTX, id int64) (*AdminSquad, error) {
	s, err := scanAdminSquad(q.QueryRowContext(ctx, `SELECT `+squadSelectCols+` FROM squads WHERE id=?`, id))
	if err != nil {
		return nil, api.Found(err, "战队不存在。")
	}
	members, _, err := squadMemberRows(ctx, q, `WHERE sm.squad_id=?`, id)
	if err != nil {
		return nil, err
	}
	s.Roster = members
	return &s, nil
}

// PublicTeams returns all visible squads and their hydrated rosters for the
// public /teams/ page and home page.
func PublicTeams(ctx context.Context, q db.DBTX) ([]PublicSquad, error) {
	squads, err := db.QueryAll(ctx, q, scanAdminSquad, `SELECT `+squadSelectCols+` FROM squads WHERE is_visible=1 ORDER BY CASE WHEN kind='coach' THEN 1 ELSE 0 END, sort_order, id`)
	if err != nil {
		return nil, err
	}
	if len(squads) == 0 {
		return []PublicSquad{}, nil
	}
	var pool []media.PoolImage
	var allMembers []AdminSquadMember
	ids := make([]int64, len(squads))
	for i, s := range squads {
		ids[i] = s.ID
	}
	ph, args := db.InClause(ids)
	if err := db.Parallel(
		func() (e error) { pool, e = media.LoadPool(ctx, q, "default_avatar"); return },
		func() (e error) {
			allMembers, _, e = squadMemberRows(ctx, q, `WHERE sm.squad_id IN (`+ph+`)`, args...)
			return
		},
	); err != nil {
		return nil, err
	}
	bySquad := make(map[int64][]PublicSquadMember, len(squads))
	for _, m := range allMembers {
		if m.DisplayName == "" {
			continue
		}
		var pubUID *int64
		var defAv *int64
		if m.UserActive && m.UserID != nil {
			uid := *m.UserID
			pubUID = &uid
			if m.DisplayAvatarImageID == nil {
				defAv = media.PickAvatar(pool, uid, m.Role)
			}
		}
		motto := strings.TrimSpace(m.Note)
		if m.UserActive && m.userMotto != "" {
			motto = m.userMotto
		}
		heroes := m.Heroes
		if len(heroes) == 0 && m.UserActive && len(m.userHeroes) > 0 {
			heroes = slices.Clone(m.userHeroes)
		}
		bySquad[m.SquadID] = append(bySquad[m.SquadID], PublicSquadMember{
			ID:                   m.ID,
			UserID:               pubUID,
			Name:                 m.DisplayName,
			GameID:               m.DisplayGameID,
			Role:                 m.Role,
			Captain:              m.Captain,
			Heroes:               heroes,
			AvatarImageID:        m.DisplayAvatarImageID,
			DefaultAvatarImageID: defAv,
			Note:                 m.Note,
			Motto:                motto,
			Ranks:                m.DisplayRanks,
		})
	}
	out := make([]PublicSquad, len(squads))
	for i, s := range squads {
		roster := bySquad[s.ID]
		if roster == nil {
			roster = []PublicSquadMember{}
		}
		out[i] = PublicSquad{
			ID:      s.ID,
			Slug:    s.Slug,
			Name:    s.Name,
			Kind:    s.Kind,
			Badge:   s.Badge,
			Tagline: s.Tagline,
			Honors:  s.Honors,
			Roster:  roster,
		}
	}
	return FillEmptySquadQuotes(out), nil
}

const (
	// Restrict Hitokoto public welfare categories to Literature (d), Classical Poetry (i),
	// and Philosophy (k) so campus varsity roster cards always receive dignified quotes.
	defaultHitokotoURL = "https://v1.hitokoto.cn/?c=d&c=i&c=k&min_length=6&max_length=26"
	maxQuotePoolSize   = 64
)

var defaultFallbackQuotes = []string{
	"功崇惟志，业广惟勤。",
	"山高路远，止不住行者征途。",
	"世界总需要英雄。",
	"心有猛虎，细嗅蔷薇。",
	"行百里者半九十。",
	"纵有疾风起，人生不言弃。",
	"凡是过往，皆为序章。",
	"长风破浪会有时，直挂云帆济沧海。",
	"不驰于空想，不骛于虚声。",
	"星光不问赶路人，时光不负有心人。",
	"知不足而奋进，望远山而前行。",
	"流水不争先，争的是滔滔不绝。",
	"追风赶月莫停留，平芜尽处是春山。",
	"千磨万击还坚劲，任尔东西南北风。",
	"日拱一卒无有尽，功不唐捐终入海。",
	"既然选择了远方，便只顾风雨兼程。",
	"博观而约取，厚积而薄发。",
	"少年应有鸿鹄志，当骑骏马踏平川。",
}

type squadQuotePool struct {
	mu        sync.Mutex
	quotes    []string
	live      bool
	inFlight  bool
	lastFetch time.Time
	endpoint  string
	client    *http.Client
}

func newSquadQuotePool(seed []string, endpoint string) *squadQuotePool {
	cp := make([]string, len(seed))
	copy(cp, seed)
	return &squadQuotePool{
		quotes:   cp,
		endpoint: endpoint,
		client:   &http.Client{Timeout: 2500 * time.Millisecond},
	}
}

var globalSquadQuotes = newSquadQuotePool(defaultFallbackQuotes, defaultHitokotoURL)

// EnableLiveQuoteRefresh enables non-blocking background quote warming from
// the public welfare Hitokoto API (https://v1.hitokoto.cn/) in live server runs.
func EnableLiveQuoteRefresh(enabled bool) {
	globalSquadQuotes.mu.Lock()
	globalSquadQuotes.live = enabled
	shouldWarm := enabled && !globalSquadQuotes.inFlight
	if shouldWarm {
		globalSquadQuotes.inFlight = true
		globalSquadQuotes.lastFetch = time.Now()
	}
	globalSquadQuotes.mu.Unlock()
	if shouldWarm {
		go globalSquadQuotes.refreshBatch(3)
	}
}

func fetchHitokotoQuote(ctx context.Context, client *http.Client, endpoint string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "SJTU-OW/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("hitokoto status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if err != nil {
		return "", err
	}
	var payload struct {
		Hitokoto string `json:"hitokoto"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", err
	}
	q := strings.Join(strings.Fields(strings.TrimSpace(payload.Hitokoto)), " ")
	if n := utf8.RuneCountInString(q); n < 4 || n > 48 {
		return "", fmt.Errorf("quote rune length %d out of range", n)
	}
	return q, nil
}

func (p *squadQuotePool) addQuote(q string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if slices.Contains(p.quotes, q) {
		return
	}
	if len(p.quotes) >= maxQuotePoolSize {
		copy(p.quotes, p.quotes[1:])
		p.quotes[len(p.quotes)-1] = q
		return
	}
	p.quotes = append(p.quotes, q)
}

func (p *squadQuotePool) refreshBatch(count int) {
	defer func() {
		p.mu.Lock()
		p.inFlight = false
		p.mu.Unlock()
	}()
	p.mu.Lock()
	client, endpoint := p.client, p.endpoint
	p.mu.Unlock()
	for i := 0; i < count; i++ {
		if i > 0 {
			time.Sleep(900 * time.Millisecond)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
		q, err := fetchHitokotoQuote(ctx, client, endpoint)
		cancel()
		if err == nil && q != "" {
			p.addQuote(q)
		}
	}
}

func (p *squadQuotePool) pick(count int) []string {
	if count <= 0 {
		return nil
	}
	p.mu.Lock()
	pool := make([]string, len(p.quotes))
	copy(pool, p.quotes)
	shouldRefresh := p.live && !p.inFlight && time.Since(p.lastFetch) >= 6*time.Second
	if shouldRefresh {
		p.inFlight = true
		p.lastFetch = time.Now()
	}
	p.mu.Unlock()
	if shouldRefresh {
		go p.refreshBatch(2)
	}
	if len(pool) == 0 {
		return make([]string, count)
	}
	mrand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	out := make([]string, count)
	for i := range count {
		out[i] = pool[i%len(pool)]
	}
	return out
}

func fillEmptySquadQuotesFrom(teams []PublicSquad, pool *squadQuotePool) []PublicSquad {
	if len(teams) == 0 {
		return teams
	}
	need := 0
	for _, s := range teams {
		for _, m := range s.Roster {
			if strings.TrimSpace(m.Motto) == "" {
				need++
			}
		}
	}
	if need == 0 {
		return teams
	}
	picked := pool.pick(need)
	idx := 0
	out := make([]PublicSquad, len(teams))
	for i, s := range teams {
		cp := s
		if len(s.Roster) > 0 {
			roster := make([]PublicSquadMember, len(s.Roster))
			copy(roster, s.Roster)
			for j := range roster {
				if strings.TrimSpace(roster[j].Motto) == "" {
					roster[j].Quote = picked[idx]
					idx++
				} else {
					roster[j].Quote = ""
				}
			}
			cp.Roster = roster
		}
		out[i] = cp
	}
	return out
}

// FillEmptySquadQuotes clones roster slices and assigns distinct random quotes
// from the Hitokoto-backed quote pool to members without a filled motto.
func FillEmptySquadQuotes(teams []PublicSquad) []PublicSquad {
	return fillEmptySquadQuotesFrom(teams, globalSquadQuotes)
}

func (s *Service) PublicTeams(ctx context.Context) (*PublicTeamsOut, error) {
	teams, err := PublicTeams(ctx, s.d.ReadPool())
	if err != nil {
		return nil, err
	}
	return &PublicTeamsOut{Teams: teams}, nil
}

func (s *Service) ListAdminTeams(ctx *app.Ctx) (*AdminTeamsOut, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return nil, err
	}
	rd := s.d.ReadPool()
	squads, err := db.QueryAll(ctx.Context, rd, scanAdminSquad, `SELECT `+squadSelectCols+` FROM squads ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	if len(squads) == 0 {
		return &AdminTeamsOut{Teams: []AdminSquad{}}, nil
	}
	members, _, err := squadMemberRows(ctx.Context, rd, ``)
	if err != nil {
		return nil, err
	}
	bySquad := make(map[int64][]AdminSquadMember, len(squads))
	for _, m := range members {
		bySquad[m.SquadID] = append(bySquad[m.SquadID], m)
	}
	for i := range squads {
		if list := bySquad[squads[i].ID]; list != nil {
			squads[i].Roster = list
		}
	}
	return &AdminTeamsOut{Teams: squads}, nil
}

func (s *Service) GetAdminTeam(ctx *app.Ctx, id int64) (*AdminSquad, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return nil, err
	}
	return loadAdminSquad(ctx.Context, s.d.ReadPool(), id)
}

func (s *Service) CreateAdminTeam(ctx *app.Ctx, in CreateSquadIn) (*AdminSquad, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > squadNameMax {
		return nil, api.FieldErr("name", fmt.Sprintf("战队名称必填，最多 %d 字。", squadNameMax))
	}
	slug := strings.TrimSpace(in.Slug)
	if slug != "" && (!squadSlugRe.MatchString(slug) || utf8.RuneCountInString(slug) > squadSlugMax) {
		return nil, api.FieldErr("slug", "标识只能用字母、数字、连字符和下划线，最多 64 字符。")
	}
	kind, err := validateSquadKind(in.Kind)
	if err != nil {
		return nil, err
	}
	badge := strings.TrimSpace(in.Badge)
	if utf8.RuneCountInString(badge) > squadBadgeMax {
		return nil, api.FieldErr("badge", fmt.Sprintf("标签最多 %d 字。", squadBadgeMax))
	}
	tagline := strings.TrimSpace(in.Tagline)
	if utf8.RuneCountInString(tagline) > squadTaglineMax {
		return nil, api.FieldErr("tagline", fmt.Sprintf("简介最多 %d 字。", squadTaglineMax))
	}
	honors, err := cleanStringList(in.Honors, squadMaxHonors, squadHonorMax, "honors", "荣誉")
	if err != nil {
		return nil, err
	}
	isVisible := true
	if in.IsVisible != nil {
		isVisible = *in.IsVisible
	}
	if in.SortOrder != nil && (*in.SortOrder < 0 || *in.SortOrder > 32767) {
		return nil, api.FieldErr("sort_order", "排序要在 0 到 32767 之间。")
	}
	now := db.FormatUTC(ctx.Now().UTC())
	var out *AdminSquad
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		if n, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM squads WHERE lower(name)=lower(?)`, name); err != nil || n > 0 {
			return api.ErrOr(err, api.FieldErr("name", "已经有同名的战队了。"))
		}
		if slug != "" {
			if n, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM squads WHERE lower(slug)=lower(?)`, slug); err != nil || n > 0 {
				return api.ErrOr(err, api.FieldErr("slug", "这个标识已经被用了。"))
			}
		}
		sortOrder := 0
		if in.SortOrder != nil {
			sortOrder = *in.SortOrder
		} else if err := tx.QueryRowContext(txCtx, `SELECT COALESCE(MAX(sort_order)+1, 0) FROM squads`).Scan(&sortOrder); err != nil {
			return err
		}
		tmpSlug := slug
		if tmpSlug == "" {
			tmpSlug = fmt.Sprintf("squad-tmp-%d", time.Now().UnixNano())
		}
		id, err := db.InsertID(txCtx, tx, `INSERT INTO squads (slug, name, kind, badge, tagline, honors_json, is_visible, sort_order, version, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`, tmpSlug, name, kind, badge, tagline, encodeStringList(honors), db.BoolInt(isVisible), sortOrder, now, now)
		if err != nil {
			return err
		}
		if slug == "" {
			finalSlug := fmt.Sprintf("squad-%d", id)
			if err := db.Exec(txCtx, tx, `UPDATE squads SET slug=? WHERE id=?`, finalSlug, id); err != nil {
				return err
			}
		}
		out, err = loadAdminSquad(txCtx, tx, id)
		return err
	})
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return nil, api.FieldErr("name", "战队名称或标识重复。")
	}
	return out, err
}

func (s *Service) UpdateAdminTeam(ctx *app.Ctx, id, baseVersion int64, ch SquadChanges) (*AdminSquad, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return nil, err
	}
	now := db.FormatUTC(ctx.Now().UTC())
	var out *AdminSquad
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		cur, err := loadAdminSquad(txCtx, tx, id)
		if err != nil {
			return err
		}
		if baseVersion != cur.Version {
			return api.NewErr(409, "stale", "另一个人刚改过，已换成最新内容")
		}
		var sets []string
		var args []any
		set := func(col string, val any) {
			sets, args = append(sets, col+"=?"), append(args, val)
		}
		if ch.Name != nil {
			name := strings.TrimSpace(*ch.Name)
			if name == "" || utf8.RuneCountInString(name) > squadNameMax {
				return api.FieldErr("name", fmt.Sprintf("战队名称必填，最多 %d 字。", squadNameMax))
			}
			if name != cur.Name {
				if n, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM squads WHERE lower(name)=lower(?) AND id<>?`, name, id); err != nil || n > 0 {
					return api.ErrOr(err, api.FieldErr("name", "已经有同名的战队了。"))
				}
				set("name", name)
			}
		}
		if ch.Slug != nil {
			slug := strings.TrimSpace(*ch.Slug)
			if slug == "" || !squadSlugRe.MatchString(slug) || utf8.RuneCountInString(slug) > squadSlugMax {
				return api.FieldErr("slug", "标识只能用字母、数字、连字符和下划线，最多 64 字符。")
			}
			if slug != cur.Slug {
				if n, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM squads WHERE lower(slug)=lower(?) AND id<>?`, slug, id); err != nil || n > 0 {
					return api.ErrOr(err, api.FieldErr("slug", "这个标识已经被用了。"))
				}
				set("slug", slug)
			}
		}
		if ch.Kind != nil {
			kind, err := validateSquadKind(*ch.Kind)
			if err != nil {
				return err
			}
			set("kind", kind)
		}
		if ch.Badge != nil {
			badge := strings.TrimSpace(*ch.Badge)
			if utf8.RuneCountInString(badge) > squadBadgeMax {
				return api.FieldErr("badge", fmt.Sprintf("标签最多 %d 字。", squadBadgeMax))
			}
			set("badge", badge)
		}
		if ch.Tagline != nil {
			tagline := strings.TrimSpace(*ch.Tagline)
			if utf8.RuneCountInString(tagline) > squadTaglineMax {
				return api.FieldErr("tagline", fmt.Sprintf("简介最多 %d 字。", squadTaglineMax))
			}
			set("tagline", tagline)
		}
		if ch.Honors != nil {
			honors, err := cleanStringList(*ch.Honors, squadMaxHonors, squadHonorMax, "honors", "荣誉")
			if err != nil {
				return err
			}
			set("honors_json", encodeStringList(honors))
		}
		if ch.IsVisible != nil {
			set("is_visible", db.BoolInt(*ch.IsVisible))
		}
		if ch.SortOrder != nil {
			if *ch.SortOrder < 0 || *ch.SortOrder > 32767 {
				return api.FieldErr("sort_order", "排序要在 0 到 32767 之间。")
			}
			set("sort_order", *ch.SortOrder)
		}
		if len(sets) > 0 {
			sets = append(sets, "version=version+1", "updated_at=?")
			args = append(args, now, id)
			if err := db.Exec(txCtx, tx, `UPDATE squads SET `+strings.Join(sets, ", ")+` WHERE id=?`, args...); err != nil {
				return err
			}
		}
		out, err = loadAdminSquad(txCtx, tx, id)
		return err
	})
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return nil, api.FieldErr("name", "战队名称或标识重复。")
	}
	return out, err
}

func (s *Service) DeleteAdminTeam(ctx *app.Ctx, id int64) error {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return err
	}
	return s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		return api.ExecOne(txCtx, tx, "战队不存在。", `DELETE FROM squads WHERE id=?`, id)
	})
}

func (s *Service) AddSquadMember(ctx *app.Ctx, in AddSquadMemberIn) (*AdminSquad, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return nil, err
	}
	squadID := int64(in.ID)
	name := strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(name) > memberNameMax {
		return nil, api.FieldErr("name", fmt.Sprintf("队员名称最多 %d 字。", memberNameMax))
	}
	if in.UserID == nil && name == "" {
		return nil, api.FieldErr("name", "未关联真实用户时，必须填写队员名称。")
	}
	gameID := strings.TrimSpace(in.GameID)
	if utf8.RuneCountInString(gameID) > memberGameMax {
		return nil, api.FieldErr("game_id", fmt.Sprintf("游戏 ID 最多 %d 字。", memberGameMax))
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > memberNoteMax {
		return nil, api.FieldErr("note", fmt.Sprintf("备注最多 %d 字。", memberNoteMax))
	}
	heroes, err := cleanStringList(in.Heroes, memberMaxHero, memberHeroMax, "heroes", "常用英雄")
	if err != nil {
		return nil, err
	}
	role := ""
	if strings.TrimSpace(in.Role) != "" {
		if role, err = validateSquadRole(in.Role); err != nil {
			return nil, err
		}
	}
	if in.SortOrder != nil && (*in.SortOrder < 0 || *in.SortOrder > 32767) {
		return nil, api.FieldErr("sort_order", "排序要在 0 到 32767 之间。")
	}
	if err := validateSquadRankScore(in.RankTank, "rank_tank"); err != nil {
		return nil, err
	}
	if err := validateSquadRankScore(in.RankDamage, "rank_damage"); err != nil {
		return nil, err
	}
	if err := validateSquadRankScore(in.RankSupport, "rank_support"); err != nil {
		return nil, err
	}
	now := db.FormatUTC(ctx.Now().UTC())
	var out *AdminSquad
	err = s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		curSquad, err := loadAdminSquad(txCtx, tx, squadID)
		if err != nil {
			return err
		}
		if err := ensureImageExists(txCtx, tx, in.AvatarImageID); err != nil {
			return err
		}
		if in.UserID != nil {
			nick, userMainRole, err := ensureJoinedUser(txCtx, tx, *in.UserID)
			if err != nil {
				return err
			}
			if n, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM squad_members WHERE squad_id=? AND user_id=?`, squadID, *in.UserID); err != nil || n > 0 {
				return api.ErrOr(err, api.FieldErr("user_id", fmt.Sprintf("「%s」已经在这支战队里了。", nick)))
			}
			if role == "" {
				if curSquad.Kind == "coach" {
					role = "coach"
				} else if slices.Contains(squadRoles, userMainRole) {
					role = userMainRole
				} else {
					role = "flex"
				}
			}
		} else if role == "" {
			if curSquad.Kind == "coach" {
				role = "coach"
			} else {
				role = "flex"
			}
		}
		sortOrder := 0
		if in.SortOrder != nil {
			sortOrder = *in.SortOrder
		} else if err := tx.QueryRowContext(txCtx, `SELECT COALESCE(MAX(sort_order)+1, 0) FROM squad_members WHERE squad_id=?`, squadID).Scan(&sortOrder); err != nil {
			return err
		}
		if err := db.Exec(txCtx, tx, `INSERT INTO squad_members (squad_id, user_id, name, game_id, role, captain, heroes_json, avatar_image_id, note, rank_tank, rank_damage, rank_support, sort_order, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, squadID, in.UserID, name, gameID, role, db.BoolInt(in.Captain), encodeStringList(heroes), in.AvatarImageID, note, in.RankTank, in.RankDamage, in.RankSupport, sortOrder, now, now); err != nil {
			return err
		}
		out, err = loadAdminSquad(txCtx, tx, squadID)
		return err
	})
	return out, err
}

func (s *Service) UpdateSquadMember(ctx *app.Ctx, in UpdateSquadMemberIn) (*AdminSquad, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return nil, err
	}
	memberID := int64(in.ID)
	now := db.FormatUTC(ctx.Now().UTC())
	var out *AdminSquad
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		var squadID int64
		var curUID sql.NullInt64
		var curName string
		if err := api.Found(tx.QueryRowContext(txCtx, `SELECT squad_id, user_id, name FROM squad_members WHERE id=?`, memberID).Scan(&squadID, &curUID, &curName), "战队队员不存在。"); err != nil {
			return err
		}
		nextUID := db.NullInt64(curUID)
		nextName := curName
		var sets []string
		var args []any
		set := func(col string, val any) {
			sets, args = append(sets, col+"=?"), append(args, val)
		}
		if in.ClearUser {
			nextUID = nil
			set("user_id", nil)
		} else if in.UserID != nil {
			nick, _, err := ensureJoinedUser(txCtx, tx, *in.UserID)
			if err != nil {
				return err
			}
			if n, err := db.Count(txCtx, tx, `SELECT COUNT(*) FROM squad_members WHERE squad_id=? AND user_id=? AND id<>?`, squadID, *in.UserID, memberID); err != nil || n > 0 {
				return api.ErrOr(err, api.FieldErr("user_id", fmt.Sprintf("「%s」已经在这支战队里了。", nick)))
			}
			uid := *in.UserID
			nextUID = &uid
			set("user_id", uid)
		}
		if in.Name != nil {
			name := strings.TrimSpace(*in.Name)
			if utf8.RuneCountInString(name) > memberNameMax {
				return api.FieldErr("name", fmt.Sprintf("队员名称最多 %d 字。", memberNameMax))
			}
			nextName = name
			set("name", name)
		}
		if nextUID == nil && nextName == "" {
			return api.FieldErr("name", "未关联真实用户时，必须填写队员名称。")
		}
		if in.GameID != nil {
			gid := strings.TrimSpace(*in.GameID)
			if utf8.RuneCountInString(gid) > memberGameMax {
				return api.FieldErr("game_id", fmt.Sprintf("游戏 ID 最多 %d 字。", memberGameMax))
			}
			set("game_id", gid)
		}
		if in.Role != nil {
			role, err := validateSquadRole(*in.Role)
			if err != nil {
				return err
			}
			set("role", role)
		}
		if in.Captain != nil {
			set("captain", db.BoolInt(*in.Captain))
		}
		if in.Heroes != nil {
			heroes, err := cleanStringList(*in.Heroes, memberMaxHero, memberHeroMax, "heroes", "常用英雄")
			if err != nil {
				return err
			}
			set("heroes_json", encodeStringList(heroes))
		}
		if in.ClearAvatar {
			set("avatar_image_id", nil)
		} else if in.AvatarImageID != nil {
			if err := ensureImageExists(txCtx, tx, in.AvatarImageID); err != nil {
				return err
			}
			set("avatar_image_id", *in.AvatarImageID)
		}
		if in.Note != nil {
			note := strings.TrimSpace(*in.Note)
			if utf8.RuneCountInString(note) > memberNoteMax {
				return api.FieldErr("note", fmt.Sprintf("备注最多 %d 字。", memberNoteMax))
			}
			set("note", note)
		}
		if in.ClearRankTank {
			set("rank_tank", nil)
		} else if in.RankTank != nil {
			if err := validateSquadRankScore(in.RankTank, "rank_tank"); err != nil {
				return err
			}
			set("rank_tank", *in.RankTank)
		}
		if in.ClearRankDamage {
			set("rank_damage", nil)
		} else if in.RankDamage != nil {
			if err := validateSquadRankScore(in.RankDamage, "rank_damage"); err != nil {
				return err
			}
			set("rank_damage", *in.RankDamage)
		}
		if in.ClearRankSupport {
			set("rank_support", nil)
		} else if in.RankSupport != nil {
			if err := validateSquadRankScore(in.RankSupport, "rank_support"); err != nil {
				return err
			}
			set("rank_support", *in.RankSupport)
		}
		if in.SortOrder != nil {
			if *in.SortOrder < 0 || *in.SortOrder > 32767 {
				return api.FieldErr("sort_order", "排序要在 0 到 32767 之间。")
			}
			set("sort_order", *in.SortOrder)
		}
		if len(sets) > 0 {
			sets = append(sets, "updated_at=?")
			args = append(args, now, memberID)
			if err := db.Exec(txCtx, tx, `UPDATE squad_members SET `+strings.Join(sets, ", ")+` WHERE id=?`, args...); err != nil {
				return err
			}
		}
		var loadErr error
		out, loadErr = loadAdminSquad(txCtx, tx, squadID)
		return loadErr
	})
	return out, err
}

func (s *Service) DeleteSquadMember(ctx *app.Ctx, memberID int64) (*AdminSquad, error) {
	if _, err := api.RequireCap(ctx, CapMemberGroups); err != nil {
		return nil, err
	}
	var out *AdminSquad
	err := s.d.WriteTx(ctx.Context, func(txCtx context.Context, tx *db.Tx) error {
		var squadID int64
		if err := api.Found(tx.QueryRowContext(txCtx, `SELECT squad_id FROM squad_members WHERE id=?`, memberID).Scan(&squadID), "战队队员不存在。"); err != nil {
			return err
		}
		if err := db.Exec(txCtx, tx, `DELETE FROM squad_members WHERE id=?`, memberID); err != nil {
			return err
		}
		var loadErr error
		out, loadErr = loadAdminSquad(txCtx, tx, squadID)
		return loadErr
	})
	return out, err
}

func (s *Service) registerTeamRoutes(r *api.Registry) {
	api.Get(r, "/api/teams", api.Public, func(ctx *app.Ctx, _ struct{}) (*PublicTeamsOut, error) {
		return s.PublicTeams(ctx.Context)
	})
	cap, nl := api.Cap(CapMemberGroups), api.NoLimit("后台管理密钥操作")
	api.Get(r, "/api/admin/teams", cap, func(ctx *app.Ctx, _ struct{}) (*AdminTeamsOut, error) {
		return s.ListAdminTeams(ctx)
	})
	api.Post(r, "/api/admin/teams", cap, func(ctx *app.Ctx, in CreateSquadIn) (*AdminSquad, error) {
		return s.CreateAdminTeam(ctx, in)
	}, nl)
	api.Get(r, "/api/admin/teams/{id}", cap, func(ctx *app.Ctx, in api.IDIn) (*AdminSquad, error) {
		return s.GetAdminTeam(ctx, int64(in.ID))
	})
	api.Patch(r, "/api/admin/teams/{id}", cap, func(ctx *app.Ctx, in api.PatchFor[SquadChanges]) (*AdminSquad, error) {
		return s.UpdateAdminTeam(ctx, int64(in.ID), in.BaseVersion, in.Changes)
	}, nl)
	api.Delete(r, "/api/admin/teams/{id}", cap, func(ctx *app.Ctx, in api.IDIn) (api.ResultOut, error) {
		return api.OK(s.DeleteAdminTeam(ctx, int64(in.ID)))
	}, nl)
	api.Post(r, "/api/admin/teams/{id}/members", cap, func(ctx *app.Ctx, in AddSquadMemberIn) (*AdminSquad, error) {
		return s.AddSquadMember(ctx, in)
	}, nl)
	api.Patch(r, "/api/admin/team-members/{id}", cap, func(ctx *app.Ctx, in UpdateSquadMemberIn) (*AdminSquad, error) {
		return s.UpdateSquadMember(ctx, in)
	}, nl)
	api.Delete(r, "/api/admin/team-members/{id}", cap, func(ctx *app.Ctx, in api.IDIn) (*AdminSquad, error) {
		return s.DeleteSquadMember(ctx, int64(in.ID))
	}, nl)
}
