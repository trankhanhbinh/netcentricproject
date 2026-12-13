package auth

import (
	"errors"
	"log"
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"
)

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9_]{3,32}$`)

const (
	minPasswordLen = 6
	maxPasswordLen = 72 // bcrypt only uses the first 72 bytes
)

// Handler serves POST /api/auth/register and /api/auth/login.
type Handler struct {
	users  *Users
	tokens *Tokens
	admins map[string]bool

	// dummyHash is compared against when the username does not exist, so a
	// failed login takes about as long whether or not the user exists.
	dummyHash string
}

// NewHandler builds the auth handler. adminUsernames get "admin": true in their token.
func NewHandler(users *Users, tokens *Tokens, adminUsernames []string) *Handler {
	admins := make(map[string]bool, len(adminUsernames))
	for _, name := range adminUsernames {
		admins[name] = true
	}
	dummy, _ := HashPassword("dummy-password-for-timing")
	return &Handler{users: users, tokens: tokens, admins: admins, dummyHash: dummy}
}

// Routes registers the auth endpoints under rg (expected to be /api).
func (h *Handler) Routes(rg *gin.RouterGroup) {
	rg.POST("/auth/register", h.register)
	rg.POST("/auth/login", h.login)
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *Handler) register(c *gin.Context) {
	var req credentials
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return
	}
	if !usernameRe.MatchString(req.Username) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username must be 3-32 characters: letters, digits, underscore"})
		return
	}
	if len(req.Password) < minPasswordLen || len(req.Password) > maxPasswordLen {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password must be 6-72 characters"})
		return
	}

	hash, err := HashPassword(req.Password)
	if err != nil {
		log.Printf("register: hash: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	user, err := h.users.Create(c.Request.Context(), req.Username, hash)
	if errors.Is(err, ErrUsernameTaken) {
		c.JSON(http.StatusConflict, gin.H{"error": "username already exists"})
		return
	}
	if err != nil {
		log.Printf("register: create: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"id": user.ID, "username": user.Username})
}

func (h *Handler) login(c *gin.Context) {
	var req credentials
	if err := c.ShouldBindJSON(&req); err != nil || req.Username == "" || req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username and password are required"})
		return
	}

	user, err := h.users.GetByUsername(c.Request.Context(), req.Username)
	if err != nil && !errors.Is(err, ErrUserNotFound) {
		log.Printf("login: lookup: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	// Same response for "no such user" and "wrong password", so the
	// endpoint cannot be used to discover which usernames exist.
	hash := user.PasswordHash
	if errors.Is(err, ErrUserNotFound) {
		hash = h.dummyHash
	}
	if !CheckPassword(hash, req.Password) || errors.Is(err, ErrUserNotFound) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid username or password"})
		return
	}

	token, err := h.tokens.Issue(Identity{
		UserID:   user.ID,
		Username: user.Username,
		Admin:    h.admins[user.Username],
	})
	if err != nil {
		log.Printf("login: sign: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"token": token, "username": user.Username})
}
