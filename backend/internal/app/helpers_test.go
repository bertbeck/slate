package app_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"slate/internal/app"
	"slate/internal/config"
	"slate/internal/database"
	"slate/internal/mail"
)

type env struct {
	t   *testing.T
	app *app.App
	run string
}

// newEnv connects to TEST_DATABASE_URL (skips when unset) and wires the app with the log mailer.
func newEnv(t *testing.T) *env {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	cfg := &config.Config{Port: "0", Env: "development", DatabaseURL: dsn, JWTSecret: "test-secret", AppBaseURL: "http://app.test",
		CORSOrigins: []string{"*"}, MailProvider: "log", AttachmentsDir: t.TempDir()}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return &env{t: t, app: app.New(cfg, db, &mail.LogMailer{}), run: fmt.Sprintf("%d", time.Now().UnixNano()%1e9)}
}

type resp struct {
	Code int
	Body map[string]any
	Raw  []byte
}

func (r resp) str(path ...string) string {
	var cur any = r.Body
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = m[p]
	}
	if cur == nil {
		return ""
	}
	if f, ok := cur.(float64); ok {
		return fmt.Sprintf("%v", f)
	}
	s, _ := cur.(string)
	return s
}

func (r resp) get(path ...string) any {
	var cur any = r.Body
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	return cur
}

func (r resp) data() []any {
	d, _ := r.Body["data"].([]any)
	return d
}

func (e *env) do(method, path, token string, body any) resp {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Device-Id", "test-device")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.app.Router.ServeHTTP(w, req)
	out := resp{Code: w.Code, Raw: w.Body.Bytes()}
	_ = json.Unmarshal(w.Body.Bytes(), &out.Body)
	return out
}

func (e *env) expect(r resp, code int, what string) resp {
	e.t.Helper()
	if r.Code != code {
		e.t.Fatalf("%s: want HTTP %d, got %d: %s", what, code, r.Code, string(r.Raw))
	}
	return r
}

func (e *env) email(name string) string { return fmt.Sprintf("%s.%s@test.slate", name, e.run) }

// signIn runs the magic-link flow and returns the JWT.
func (e *env) signIn(email string) string {
	r := e.expect(e.do("POST", "/auth/magic-link", "", map[string]any{"email": email}), 202, "magic link")
	link := r.str("dev_link")
	tok := inviteToken(link)
	if tok == "" {
		e.t.Fatalf("bad dev link %q", link)
	}
	v := e.expect(e.do("POST", "/auth/verify", "", map[string]any{"token": tok}), 200, "verify")
	return v.str("token")
}

func (e *env) upload(path, token, filename string, content []byte) resp {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(content)
	mw.Close()
	req := httptest.NewRequest("POST", "/api/v1"+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	e.app.Router.ServeHTTP(w, req)
	out := resp{Code: w.Code, Raw: w.Body.Bytes()}
	_ = json.Unmarshal(w.Body.Bytes(), &out.Body)
	return out
}

func (e *env) rawGet(path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	w := httptest.NewRecorder()
	e.app.Router.ServeHTTP(w, req)
	return w
}

func inviteToken(link string) string {
	// links look like http://host/#/path?token=... (hash routing)
	i := strings.Index(link, "?")
	if i < 0 {
		return ""
	}
	q, _ := url.ParseQuery(link[i+1:])
	return q.Get("token")
}

var _ = strings.TrimSpace
var _ = http.StatusOK
