package app

import (
	"context"
	"time"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/clock"
)

type (
	Cap     string
	Feature string
	Viewer  struct {
		ID                      int64
		Nickname, Email         string
		Disabled, EmailVerified bool
		Superuser               bool
		// Via is how the request proved who it is (335): "" for a browser
		// session, ViaKey for a personal API key, ViaAdminKey for the
		// deployment's admin key file.
		Via           string
		Caps          map[Cap]struct{}
		Roles         map[string]struct{}
		FeatureDenied map[Feature]struct{}
	}
	LetterBatch struct {
		Key     string
		ActorID int64
		Held    int
	}
	CodeFlowCookie struct {
		Purpose, Token string
		ExpiresAt      time.Time
	}
	ResetCookie struct {
		Token     string
		ExpiresAt time.Time
	}
	ModerationSink interface {
		Submit(ctx context.Context, targetType string, targetID int64, field, text, url string, authorID int64) error
	}
	Ctx struct {
		Context            context.Context
		Viewer             *Viewer
		Clock              clock.Clock
		RequestID          string
		Letters            *LetterBatch
		SessionToken       string
		CodeFlowTokens     map[string]string
		codeFlowCookies    []CodeFlowCookie
		ResetToken         string
		resetCookie        *ResetCookie
		sessionCookies     []string
		clearSessionCookie bool
	}
)

const (
	ViaKey      = "api_key"
	ViaAdminKey = "admin_key"
)

// ByKey reports a request made with an API key (personal or admin) rather
// than a signed-in browser.
func (v *Viewer) ByKey() bool { return v != nil && v.Via != "" }

func (v *Viewer) HasRole(r string) bool {
	if v == nil || v.Disabled {
		return false
	}
	_, ok := v.Roles[r]
	return v.Superuser || ok
}
func (v *Viewer) HasCap(c Cap) bool {
	if v == nil || v.Disabled {
		return false
	}
	_, ok := v.Caps[c]
	return v.Superuser || ok
}
func (v *Viewer) CanUse(f Feature) bool {
	if v == nil || v.Disabled {
		return false
	}
	_, denied := v.FeatureDenied[f]
	return v.Superuser || !denied
}
func (c *Ctx) SetSessionCookie(token string)  { c.sessionCookies = append(c.sessionCookies, token) }
func (c *Ctx) ClearSessionCookie()            { c.clearSessionCookie = true }
func (c *Ctx) ShouldClearSessionCookie() bool { return c.clearSessionCookie }
func (c *Ctx) DrainSessionCookies() []string {
	out := c.sessionCookies
	c.sessionCookies = nil
	return out
}
func (c *Ctx) ClearResetCookie()              { c.resetCookie = &ResetCookie{} }
func (c *Ctx) DrainResetCookie() *ResetCookie { out := c.resetCookie; c.resetCookie = nil; return out }
func (c *Ctx) SetResetCookie(t string, e time.Time) {
	c.resetCookie = &ResetCookie{Token: t, ExpiresAt: e}
}
func (c *Ctx) SetCodeFlowCookie(p, t string, e time.Time) {
	c.codeFlowCookies = append(c.codeFlowCookies, CodeFlowCookie{Purpose: p, Token: t, ExpiresAt: e})
}
func (c *Ctx) DrainCodeFlowCookies() []CodeFlowCookie {
	out := c.codeFlowCookies
	c.codeFlowCookies = nil
	return out
}
func (c *Ctx) Now() time.Time {
	if c.Clock == nil {
		return time.Now()
	}
	return c.Clock.Now()
}
