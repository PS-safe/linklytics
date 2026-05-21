package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authmem "github.com/PS-safe/auth/memory"
	"github.com/PS-safe/linklytics/internal/link"
)

func testAPI() (*API, *link.Memory) {
	links := link.NewMemory()
	a := New(Config{
		Links:   links,
		Auth:    authmem.New(),
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		SlugLen: 7,
	})
	return a, links
}

func do(h http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// signup registers a user and returns the session cookie it set.
func signup(t *testing.T, h http.Handler, email, pw string) *http.Cookie {
	t.Helper()
	rec := do(h, http.MethodPost, "/auth/signup", `{"email":"`+email+`","password":"`+pw+`"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup = %d, want 201 (body: %s)", rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "auth_session" && c.Value != "" {
			return c
		}
	}
	t.Fatal("signup set no session cookie")
	return nil
}

func TestHealthz(t *testing.T) {
	a, _ := testAPI()
	rec := do(a.Handler(), http.MethodGet, "/healthz", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz = %d, want 200", rec.Code)
	}
}

func TestSignupThenMe(t *testing.T) {
	a, _ := testAPI()
	h := a.Handler()
	cookie := signup(t, h, "alice@example.com", "password123")

	rec := do(h, http.MethodGet, "/auth/me", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("me = %d, want 200", rec.Code)
	}
	var u userResp
	if err := json.NewDecoder(rec.Body).Decode(&u); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if u.Email != "alice@example.com" || u.Role != "user" {
		t.Fatalf("me = %+v", u)
	}
}

func TestMeRequiresAuth(t *testing.T) {
	a, _ := testAPI()
	rec := do(a.Handler(), http.MethodGet, "/auth/me", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("me no-auth = %d, want 401", rec.Code)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	a, _ := testAPI()
	h := a.Handler()
	signup(t, h, "bob@example.com", "password123")

	rec := do(h, http.MethodPost, "/auth/login", `{"email":"bob@example.com","password":"wrong"}`, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad login = %d, want 401", rec.Code)
	}
}

func TestSignupDuplicateEmail(t *testing.T) {
	a, _ := testAPI()
	h := a.Handler()
	signup(t, h, "dup@example.com", "password123")

	rec := do(h, http.MethodPost, "/auth/signup", `{"email":"dup@example.com","password":"password123"}`, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("dup signup = %d, want 409", rec.Code)
	}
}

func TestCreateRequiresAuth(t *testing.T) {
	a, _ := testAPI()
	rec := do(a.Handler(), http.MethodPost, "/links", `{"target":"https://example.com"}`, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("create no-auth = %d, want 401", rec.Code)
	}
}

func TestLinksScopedToOwnerAndRedirect(t *testing.T) {
	a, links := testAPI()
	h := a.Handler()
	alice := signup(t, h, "alice@example.com", "password123")
	bob := signup(t, h, "bob@example.com", "password123")

	rec := do(h, http.MethodPost, "/links", `{"target":"https://example.com/x"}`, alice)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d, want 201 (%s)", rec.Code, rec.Body)
	}
	var created linkResp
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.Slug == "" {
		t.Fatal("empty slug")
	}

	var aliceLinks []linkResp
	if err := json.NewDecoder(do(h, http.MethodGet, "/links", "", alice).Body).Decode(&aliceLinks); err != nil {
		t.Fatalf("decode alice: %v", err)
	}
	if len(aliceLinks) != 1 {
		t.Fatalf("alice links = %d, want 1", len(aliceLinks))
	}

	var bobLinks []linkResp
	if err := json.NewDecoder(do(h, http.MethodGet, "/links", "", bob).Body).Decode(&bobLinks); err != nil {
		t.Fatalf("decode bob: %v", err)
	}
	if len(bobLinks) != 0 {
		t.Fatalf("bob links = %d, want 0 (isolation broken)", len(bobLinks))
	}

	// Public redirect works without auth and records a click.
	rec = do(h, http.MethodGet, "/r/"+created.Slug, "", nil)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://example.com/x" {
		t.Fatalf("redirect = %d loc=%q", rec.Code, rec.Header().Get("Location"))
	}
	a.Wait()
	if links.ClickCount() != 1 {
		t.Fatalf("clicks = %d, want 1", links.ClickCount())
	}
}

func TestRedirectUnknownSlug(t *testing.T) {
	a, _ := testAPI()
	rec := do(a.Handler(), http.MethodGet, "/r/nope123", "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown slug = %d, want 404", rec.Code)
	}
}

func TestValidTarget(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"empty", "", false},
		{"not a url", "not-a-url", false},
		{"ftp scheme", "ftp://example.com", false},
		{"http no host", "http://", false},
		{"valid http", "http://example.com", true},
		{"valid https with path", "https://example.com/a/b?c=1", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validTarget(tt.in); got != tt.want {
				t.Fatalf("validTarget(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
