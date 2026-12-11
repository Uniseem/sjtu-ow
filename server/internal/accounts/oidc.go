package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Uniseem/sjtu-ow/server/internal/platform/api"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/auth"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/db"
	"github.com/Uniseem/sjtu-ow/server/internal/platform/ratelimit"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	oidcCallback = "/api/auth/oidc/callback"
	oidcStart    = "/api/auth/oidc/start"
	oidcFlowTTL  = 10 * time.Minute
	oidcError    = "/accounts/login/?error=provider"
)

type oidcLogin struct {
	config oauth2.Config
	verify *oidc.IDTokenVerifier
	http   *http.Client
	issuer string
}

type oidcClaims struct {
	Name          string `json:"name"`
	DisplayName   string `json:"displayName"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	AuthTime      int64  `json:"auth_time"`
}

func (s *Service) ConfigureOIDC(ctx context.Context, issuer, clientID, secret string) error {
	if issuer == "" && clientID == "" && secret == "" {
		return nil
	}
	origin, err := url.Parse(issuer)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil ||
		origin.RawQuery != "" || origin.Fragment != "" || clientID == "" || secret == "" {
		return errors.New("OIDC 配置不完整或发行地址无效")
	}
	hc := &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, hc), issuer)
	if err != nil {
		return errors.New("无法获取登录提供方配置")
	}
	ep := provider.Endpoint()
	for _, raw := range []string{ep.AuthURL, ep.TokenURL} {
		v, err := url.Parse(raw)
		if err != nil || v.Scheme != "https" || v.Host != origin.Host || v.User != nil {
			return errors.New("登录提供方地址不匹配")
		}
	}
	s.oidcLogin = &oidcLogin{
		http: hc, issuer: issuer,
		config: oauth2.Config{
			ClientID: clientID, ClientSecret: secret, Endpoint: ep,
			RedirectURL: strings.TrimRight(s.siteURL, "/") + oidcCallback,
			Scopes:      []string{oidc.ScopeOpenID, "profile", "email"},
		},
		verify: provider.Verifier(&oidc.Config{ClientID: clientID, SupportedSigningAlgs: []string{oidc.RS256}}),
	}
	return nil
}

func (s *Service) OIDCRoutes(r *api.Registry) {
	if s.oidcLogin == nil {
		return
	}
	limits := []ratelimit.Decl{ratelimit.AuthLogin}
	api.Raw(r, http.MethodPost, oidcStart, limits, s.startOIDC)
	api.Raw(r, http.MethodGet, oidcCallback, limits, s.finishOIDC)
}

func oidcDigest(value string) string {
	d := sha256.Sum256([]byte(value))
	return hex.EncodeToString(d[:])
}

func oidcNext(raw string) string {
	v, err := url.Parse(raw)
	if err != nil || v.IsAbs() || v.Host != "" || !strings.HasPrefix(raw, "/") ||
		strings.HasPrefix(v.Path, "//") || strings.ContainsAny(v.Path, "\\ \t\r\n") ||
		strings.IndexFunc(v.Path, unicode.IsControl) >= 0 ||
		strings.HasPrefix(v.Path, "/api/auth/") || strings.HasPrefix(v.Path, "/accounts/login") {
		return "/"
	}
	return raw
}

func oidcStateCookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{
		Name: "__Host-ow_oidc", Value: value, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func randToken32() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func visibleAccountEmail(email string) string {
	if strings.HasSuffix(email, "@accounts.ow.invalid") {
		return ""
	}
	return email
}

func (s *Service) startOIDC(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, oidcError, http.StatusSeeOther)
		return
	}
	provider := r.PostForm.Get("provider")
	sessionHash := ""
	var opts []oauth2.AuthCodeOption
	if r.PostForm.Get("mode") == "reauth" {
		tok := auth.TokenFromRequest(r)
		sess, err := s.sessions.Lookup(ctx, tok)
		if err != nil || sess == nil {
			http.Redirect(w, r, oidcError, http.StatusSeeOther)
			return
		}
		sessionHash = oidcDigest(tok)
		opts = append(opts, oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("max_age", "0"))
	} else if r.PostForm.Get("agree") != "yes" || (provider != "wechat" && provider != "google" && provider != "github") {
		http.Redirect(w, r, oidcError, http.StatusSeeOther)
		return
	} else {
		opts = append(opts, oauth2.SetAuthURLParam("provider_hint", provider))
	}
	state, nonce, verifier := randToken32(), randToken32(), oauth2.GenerateVerifier()
	expiry := s.clock.Now().Add(oidcFlowTTL).Unix()
	err := s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM oidc_flows WHERE expires_at <= ?", s.clock.Now().Unix()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO oidc_flows(state_hash,nonce,verifier,next_path,session_hash,expires_at) VALUES (?,?,?,?,?,?)`,
			oidcDigest(state), nonce, verifier, oidcNext(r.PostForm.Get("next")), sessionHash, expiry)
		return err
	})
	if err != nil {
		http.Redirect(w, r, oidcError, http.StatusSeeOther)
		return
	}
	oidcStateCookie(w, state, int(oidcFlowTTL.Seconds()))
	target := s.oidcLogin.config.AuthCodeURL(state, append(opts, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))...)
	if r.Header.Get("Accept") == "application/json" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			URL string `json:"url"`
		}{target})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html><html lang="zh-Hans"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>继续登录 · SJTU-OW</title><p><a href="` +
		template.HTMLEscapeString(target) + `">继续登录</a></p></html>`))
}

func (s *Service) finishOIDC(w http.ResponseWriter, r *http.Request) {
	ctx := oidc.ClientContext(r.Context(), s.oidcLogin.http)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	fail := func() { http.Redirect(w, r, oidcError, http.StatusSeeOther) }
	cookie, err := r.Cookie("__Host-ow_oidc")
	state, code := r.URL.Query().Get("state"), r.URL.Query().Get("code")
	if err != nil || len(state) != 43 || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) != 1 {
		fail()
		return
	}
	oidcStateCookie(w, "", -1)
	var nonce, verifier, next, sessionHash string
	var expires int64
	err = s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		return tx.QueryRowContext(ctx, `DELETE FROM oidc_flows WHERE state_hash=? AND expires_at>? RETURNING nonce,verifier,next_path,session_hash,expires_at`,
			oidcDigest(state), s.clock.Now().Unix()).Scan(&nonce, &verifier, &next, &sessionHash, &expires)
	})
	if err != nil || code == "" || len(code) > 2048 {
		fail()
		return
	}
	token, err := s.oidcLogin.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		fail()
		return
	}
	raw, _ := token.Extra("id_token").(string)
	idToken, err := s.oidcLogin.verify.Verify(ctx, raw)
	if err != nil || idToken.Nonce != nonce || idToken.Subject == "" || len(idToken.Subject) > 256 {
		fail()
		return
	}
	var claims oidcClaims
	if err := idToken.Claims(&claims); err != nil {
		fail()
		return
	}
	if sessionHash != "" {
		rawTok := auth.TokenFromRequest(r)
		if subtle.ConstantTimeCompare([]byte(sessionHash), []byte(oidcDigest(rawTok))) != 1 ||
			claims.AuthTime < expires-int64(oidcFlowTTL.Seconds()) || claims.AuthTime > s.clock.Now().Add(time.Minute).Unix() {
			fail()
			return
		}
		sess, err := s.sessions.Lookup(ctx, rawTok)
		var userID int64
		lookup := s.d.ReadPool().QueryRowContext(ctx, "SELECT user_id FROM oidc_identities WHERE issuer=? AND subject=?", idToken.Issuer, idToken.Subject).Scan(&userID)
		if err != nil || sess == nil || lookup != nil || sess.UserID != userID || s.sessions.MarkReauth(ctx, rawTok) != nil {
			fail()
			return
		}
		http.Redirect(w, r, oidcNext(next), http.StatusSeeOther)
		return
	}
	userID, err := s.oidcAccount(ctx, idToken.Issuer, idToken.Subject, claims)
	if err != nil {
		fail()
		return
	}
	sessTok, err := s.sessions.CreateLoginWithNotice(ctx, userID, "")
	if err != nil {
		fail()
		return
	}
	auth.SetCookie(w, sessTok, true)
	http.Redirect(w, r, oidcNext(next), http.StatusSeeOther)
}

func (s *Service) oidcAccount(ctx context.Context, issuer, subject string, claims oidcClaims) (int64, error) {
	var id int64
	err := s.d.WriteTx(ctx, func(ctx context.Context, tx *db.Tx) error {
		err := tx.QueryRowContext(ctx, "SELECT user_id FROM oidc_identities WHERE issuer=? AND subject=?", issuer, subject).Scan(&id)
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		email := ""
		if claims.EmailVerified && len(claims.Email) <= 320 {
			if addr, err := mail.ParseAddress(claims.Email); err == nil && addr.Address == claims.Email && !strings.HasSuffix(NormalizeEmail(claims.Email), ".invalid") {
				existing, err := s.store.GetByEmailNormTx(ctx, tx, NormalizeEmail(claims.Email))
				if err != nil {
					return err
				}
				if existing == nil {
					email = claims.Email
				}
			}
		}
		suffix := oidcDigest(issuer + "\x00" + subject)
		if email == "" {
			email = suffix + "@accounts.ow.invalid"
		}
		nick := strings.TrimSpace(claims.Name)
		if nick == "" {
			nick = strings.TrimSpace(claims.DisplayName)
		}
		runes := []rune(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, nick))
		if len(runes) > 16 {
			runes = runes[:16]
		}
		nick = strings.TrimSpace(string(runes))
		if utf8.RuneCountInString(nick) < 2 {
			nick = "选手" + suffix[:6]
		}
		now := s.clock.Now().UTC()
		id, err = s.store.InsertUser(ctx, tx, &User{
			Email: email, EmailNorm: NormalizeEmail(email), PasswordHash: "!",
			Nickname: nick, IsActive: true, EmailVerifiedAt: &now,
			AgreedTermsAt: now, AgreedCrossBorderAt: now, CreatedAt: now, UpdatedAt: now,
		})
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO oidc_identities(issuer,subject,user_id) VALUES(?,?,?)", issuer, subject, id)
		return err
	})
	return id, err
}
