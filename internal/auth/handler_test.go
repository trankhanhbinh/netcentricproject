package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"mangahub/internal/store"
)

func init() { gin.SetMode(gin.TestMode) }

// newTestServer returns a router with the auth routes on a fresh in-memory DB.
func newTestServer(t *testing.T, admins ...string) (*gin.Engine, *Tokens) {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	tokens := NewTokens("test-secret", time.Hour)
	r := gin.New()
	NewHandler(NewUsers(db), tokens, admins).Routes(r.Group("/api"))
	return r, tokens
}

// do sends a JSON request and returns the recorder.
func do(t *testing.T, r http.Handler, method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestRegisterThenLogin(t *testing.T) {
	r, tokens := newTestServer(t)

	w := do(t, r, "POST", "/api/auth/register", `{"username":"alice","password":"secret1"}`, nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("register: got %d %s, want 201", w.Code, w.Body)
	}

	w = do(t, r, "POST", "/api/auth/register", `{"username":"alice","password":"another1"}`, nil)
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate register: got %d, want 409", w.Code)
	}

	w = do(t, r, "POST", "/api/auth/login", `{"username":"alice","password":"secret1"}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("login: got %d %s, want 200", w.Code, w.Body)
	}
	var resp struct{ Token, Username string }
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	id, err := tokens.Parse(resp.Token)
	if err != nil {
		t.Fatalf("issued token does not verify: %v", err)
	}
	if id.Username != "alice" || id.UserID == 0 || id.Admin {
		t.Fatalf("identity = %+v, want alice, non-zero id, not admin", id)
	}
}

func TestLoginFailuresLookTheSame(t *testing.T) {
	r, _ := newTestServer(t)
	do(t, r, "POST", "/api/auth/register", `{"username":"alice","password":"secret1"}`, nil)

	wrongPass := do(t, r, "POST", "/api/auth/login", `{"username":"alice","password":"WRONG!!"}`, nil)
	noUser := do(t, r, "POST", "/api/auth/login", `{"username":"nobody","password":"secret1"}`, nil)

	if wrongPass.Code != http.StatusUnauthorized || noUser.Code != http.StatusUnauthorized {
		t.Fatalf("got %d and %d, want 401 for both", wrongPass.Code, noUser.Code)
	}
	if wrongPass.Body.String() != noUser.Body.String() {
		t.Fatalf("bodies differ: %s vs %s", wrongPass.Body, noUser.Body)
	}
}

func TestRegisterValidation(t *testing.T) {
	r, _ := newTestServer(t)
	cases := map[string]string{
		"not json":         `{bad`,
		"short username":   `{"username":"al","password":"secret1"}`,
		"bad characters":   `{"username":"al ice!","password":"secret1"}`,
		"short password":   `{"username":"alice","password":"123"}`,
		"missing password": `{"username":"alice"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if w := do(t, r, "POST", "/api/auth/register", body, nil); w.Code != http.StatusBadRequest {
				t.Fatalf("got %d, want 400", w.Code)
			}
		})
	}
}

func TestAdminFlagFromConfig(t *testing.T) {
	r, tokens := newTestServer(t, "teacher")
	do(t, r, "POST", "/api/auth/register", `{"username":"teacher","password":"secret1"}`, nil)
	w := do(t, r, "POST", "/api/auth/login", `{"username":"teacher","password":"secret1"}`, nil)

	var resp struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &resp)
	id, err := tokens.Parse(resp.Token)
	if err != nil || !id.Admin {
		t.Fatalf("teacher identity = %+v, err %v; want admin", id, err)
	}
}
