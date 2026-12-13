package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Identity is the verified user behind a request. Handlers, the TCP hub,
// the UDP notifier and the WebSocket hub all use this instead of any
// client-supplied user ID.
type Identity struct {
	UserID   int64
	Username string
	Admin    bool
}

// claims is the JWT payload: sub = user id, plus username and admin flag.
type claims struct {
	Username string `json:"username"`
	Admin    bool   `json:"admin,omitempty"`
	jwt.RegisteredClaims
}

// ErrInvalidToken covers every reason a token is rejected (bad signature,
// wrong algorithm, expired, malformed).
var ErrInvalidToken = errors.New("invalid or expired token")

// Tokens issues and verifies HS256 JWTs with one secret.
type Tokens struct {
	secret []byte
	ttl    time.Duration
}

// NewTokens returns a Tokens that signs with secret; issued tokens expire after ttl.
func NewTokens(secret string, ttl time.Duration) *Tokens {
	return &Tokens{secret: []byte(secret), ttl: ttl}
}

// Issue signs a token for id.
func (t *Tokens) Issue(id Identity) (string, error) {
	now := time.Now()
	c := claims{
		Username: id.Username,
		Admin:    id.Admin,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(id.UserID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(t.ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(t.secret)
}

// Parse verifies the signature and expiry and returns the identity inside.
// Only HS256 is accepted, so a token with "alg":"none" or another algorithm
// is rejected even if it is otherwise well formed.
func (t *Tokens) Parse(token string) (Identity, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c,
		func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	uid, err := strconv.ParseInt(c.Subject, 10, 64)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: bad subject", ErrInvalidToken)
	}
	return Identity{UserID: uid, Username: c.Username, Admin: c.Admin}, nil
}
