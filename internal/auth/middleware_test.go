package auth

import (
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// protectedRouter exposes /me (any user) and /admin (admins only).
func protectedRouter(tokens *Tokens) *gin.Engine {
	r := gin.New()
	g := r.Group("/", RequireAuth(tokens))
	g.GET("/me", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"username": CurrentUser(c).Username}) })
	g.GET("/admin", RequireAdmin(), func(c *gin.Context) { c.Status(http.StatusOK) })
	return r
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func TestRequireAuth(t *testing.T) {
	tokens := NewTokens("test-secret", time.Hour)
	r := protectedRouter(tokens)

	valid, _ := tokens.Issue(Identity{UserID: 7, Username: "alice"})
	otherSecret, _ := NewTokens("other-secret", time.Hour).Issue(Identity{UserID: 7, Username: "alice"})
	expired, _ := NewTokens("test-secret", -time.Minute).Issue(Identity{UserID: 7, Username: "alice"})
	algNone, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"sub": "7", "username": "alice", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)

	cases := []struct {
		name   string
		header map[string]string
		want   int
	}{
		{"valid token", bearer(valid), http.StatusOK},
		{"no header", nil, http.StatusUnauthorized},
		{"not bearer", map[string]string{"Authorization": "Basic abc"}, http.StatusUnauthorized},
		{"garbage", bearer("not.a.jwt"), http.StatusUnauthorized},
		{"wrong secret", bearer(otherSecret), http.StatusUnauthorized},
		{"expired", bearer(expired), http.StatusUnauthorized},
		{"alg none", bearer(algNone), http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if w := do(t, r, "GET", "/me", "", tc.header); w.Code != tc.want {
				t.Fatalf("got %d %s, want %d", w.Code, w.Body, tc.want)
			}
		})
	}
}

func TestRequireAdmin(t *testing.T) {
	tokens := NewTokens("test-secret", time.Hour)
	r := protectedRouter(tokens)

	user, _ := tokens.Issue(Identity{UserID: 1, Username: "alice"})
	admin, _ := tokens.Issue(Identity{UserID: 2, Username: "teacher", Admin: true})

	if w := do(t, r, "GET", "/admin", "", bearer(user)); w.Code != http.StatusForbidden {
		t.Fatalf("non-admin: got %d, want 403", w.Code)
	}
	if w := do(t, r, "GET", "/admin", "", bearer(admin)); w.Code != http.StatusOK {
		t.Fatalf("admin: got %d, want 200", w.Code)
	}
}
