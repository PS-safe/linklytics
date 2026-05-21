// Package api wires the Linklytics HTTP endpoints: email/password auth, owner-
// scoped link management, and the public redirect path that records each click
// off the hot path.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/PS-safe/auth"
	"github.com/PS-safe/auth/middleware"
	"github.com/PS-safe/auth/password"
	"github.com/PS-safe/auth/rbac"
	"github.com/PS-safe/auth/session"
	"github.com/PS-safe/linklytics/internal/id"
	"github.com/PS-safe/linklytics/internal/link"
	"github.com/PS-safe/shortlink/slug"
)

const (
	maxBodyBytes = 1 << 20 // 1 MiB cap on request bodies
	sessionTTL   = 7 * 24 * time.Hour
	minPassword  = 8
)

// Config holds the API's dependencies and settings.
type Config struct {
	Links        link.Store
	Auth         auth.Store
	Logger       *slog.Logger
	SlugLen      int
	CookieSecure bool // set true behind HTTPS (prod)
}

// API serves the HTTP endpoints and owns the lifecycle of the background click
// writers so they can be drained on shutdown rather than dropped.
type API struct {
	cfg Config
	wg  sync.WaitGroup // tracks in-flight click writes
}

// New returns an API configured with cfg.
func New(cfg Config) *API { return &API{cfg: cfg} }

// Handler returns the routed http.Handler.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)

	mux.HandleFunc("POST /auth/signup", a.signup)
	mux.HandleFunc("POST /auth/login", a.login)
	mux.HandleFunc("POST /auth/logout", a.logout)

	requireSession := middleware.RequireSession(a.cfg.Auth)
	mux.Handle("GET /auth/me", requireSession(http.HandlerFunc(a.me)))
	mux.Handle("POST /links", requireSession(http.HandlerFunc(a.createLink)))
	mux.Handle("GET /links", requireSession(http.HandlerFunc(a.listLinks)))

	mux.HandleFunc("GET /r/{slug}", a.redirect)
	return mux
}

// Wait blocks until all in-flight click writes finish. Call it after the HTTP
// server has shut down so background writes are drained, not dropped.
func (a *API) Wait() { a.wg.Wait() }

func healthz(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

// ---- auth ----

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResp struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

func (a *API) signup(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var c credentials
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	c.Email = strings.TrimSpace(c.Email)
	if !validEmail(c.Email) || len(c.Password) < minPassword {
		http.Error(w, "email must be valid and password at least 8 chars", http.StatusBadRequest)
		return
	}
	hash, err := password.Hash(c.Password)
	if err != nil {
		a.cfg.Logger.Error("hash password", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	u, err := a.cfg.Auth.CreateUser(r.Context(), auth.User{
		ID:           id.New("usr"),
		Email:        c.Email,
		PasswordHash: hash,
		Role:         string(rbac.RoleUser),
	})
	if err != nil {
		if errors.Is(err, auth.ErrEmailTaken) {
			http.Error(w, "email already registered", http.StatusConflict)
			return
		}
		a.cfg.Logger.Error("create user", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if err := a.issueSession(r.Context(), w, u.ID); err != nil {
		a.cfg.Logger.Error("issue session", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, userResp{ID: u.ID, Email: u.Email, Role: u.Role})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var c credentials
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	u, err := a.cfg.Auth.UserByEmail(r.Context(), strings.TrimSpace(c.Email))
	// Generic 401 whether the email is unknown or the password is wrong, so the
	// endpoint can't be used to enumerate which emails are registered.
	if err != nil || !password.Verify(c.Password, u.PasswordHash) {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}
	if err := a.issueSession(r.Context(), w, u.ID); err != nil {
		a.cfg.Logger.Error("issue session", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, userResp{ID: u.ID, Email: u.Email, Role: u.Role})
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(middleware.CookieName); err == nil && c.Value != "" {
		if err := a.cfg.Auth.DeleteSession(r.Context(), session.Hash(c.Value)); err != nil &&
			!errors.Is(err, auth.ErrNotFound) {
			a.cfg.Logger.Error("delete session", "err", err)
		}
	}
	a.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	u, ok := middleware.UserFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, userResp{ID: u.ID, Email: u.Email, Role: u.Role})
}

func (a *API) issueSession(ctx context.Context, w http.ResponseWriter, userID string) error {
	tok, err := session.Generate()
	if err != nil {
		return err
	}
	if err := a.cfg.Auth.CreateSession(ctx, auth.Session{
		TokenHash: session.Hash(tok),
		UserID:    userID,
		ExpiresAt: time.Now().Add(sessionTTL),
	}); err != nil {
		return err
	}
	// Opaque token in an HttpOnly cookie; only sha256(token) is stored server-side.
	// SameSite=Lax works for the dev proxy (same-origin) and a same-site prod setup.
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.CookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(sessionTTL),
		MaxAge:   int(sessionTTL.Seconds()),
	})
	return nil
}

func (a *API) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   a.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// ---- links (owner-scoped) ----

type createReq struct {
	Target string `json:"target"`
	Slug   string `json:"slug,omitempty"` // optional; random if empty
}

type linkResp struct {
	Slug      string    `json:"slug"`
	Target    string    `json:"target"`
	CreatedAt time.Time `json:"created_at"`
}

func (a *API) createLink(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req createReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if !validTarget(req.Target) {
		http.Error(w, "target must be a valid http(s) URL", http.StatusBadRequest)
		return
	}
	l, err := a.create(r.Context(), user.ID, req)
	if err != nil {
		switch {
		case errors.Is(err, link.ErrSlugTaken):
			http.Error(w, "slug already taken", http.StatusConflict)
		default:
			a.cfg.Logger.Error("create link", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
		return
	}
	writeJSON(w, http.StatusCreated, linkResp{Slug: l.Slug, Target: l.Target, CreatedAt: l.CreatedAt})
}

func (a *API) listLinks(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	links, err := a.cfg.Links.ListByOwner(r.Context(), user.ID)
	if err != nil {
		a.cfg.Logger.Error("list links", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	out := make([]linkResp, 0, len(links))
	for _, l := range links {
		out = append(out, linkResp{Slug: l.Slug, Target: l.Target, CreatedAt: l.CreatedAt})
	}
	writeJSON(w, http.StatusOK, out)
}

// create persists the link for ownerID, generating a random slug and retrying on
// collision when the caller didn't supply one.
func (a *API) create(ctx context.Context, ownerID string, req createReq) (*link.Link, error) {
	if req.Slug != "" {
		return a.cfg.Links.CreateLink(ctx, ownerID, req.Slug, req.Target)
	}
	var err error
	for range 5 {
		s, gerr := slug.New(a.cfg.SlugLen)
		if gerr != nil {
			return nil, gerr
		}
		var l *link.Link
		if l, err = a.cfg.Links.CreateLink(ctx, ownerID, s, req.Target); err == nil {
			return l, nil
		}
		if !errors.Is(err, link.ErrSlugTaken) {
			return nil, err
		}
		a.cfg.Logger.Warn("slug collision; retrying")
	}
	return nil, err
}

// ---- redirect (public) ----

func (a *API) redirect(w http.ResponseWriter, r *http.Request) {
	s := r.PathValue("slug")
	l, err := a.cfg.Links.LinkBySlug(r.Context(), s)
	if err != nil {
		if errors.Is(err, link.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		a.cfg.Logger.Error("resolve failed", "slug", s, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	// 302, not 301: a slug's target is mutable and a slug can be retired, so the
	// redirect must never be cached hard by browsers/proxies (301 is forever).
	http.Redirect(w, r, l.Target, http.StatusFound)
	a.recordClick(link.Click{LinkID: l.ID, TS: time.Now().UTC(), Referrer: r.Referer()})
}

// recordClick persists a click off the hot path. It's tracked by a.wg so shutdown
// can drain it. Milestone 3 replaces this goroutine-per-click with a bounded
// worker and enriches the event (device/browser/country).
func (a *API) recordClick(c link.Click) {
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := a.cfg.Links.RecordClick(ctx, c); err != nil {
			a.cfg.Logger.Error("record click", "link_id", c.LinkID, "err", err)
		}
	}()
}

// ---- helpers ----

func validTarget(s string) bool {
	if s == "" {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func validEmail(s string) bool {
	at := strings.IndexByte(s, '@')
	return at > 0 && at < len(s)-1 && !strings.ContainsAny(s, " \t")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
