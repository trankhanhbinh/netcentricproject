// Package config loads runtime settings from environment variables.
// It is the single place where default addresses and ports are defined.
package config

import (
	"os"
	"strings"
)

// Config holds the settings shared by the backend process.
type Config struct {
	HTTPAddr    string // Gin HTTP + WebSocket listener
	TCPAddr     string // TCP progress-sync listener
	UDPAddr     string // UDP notification listener
	CatalogAddr string // gRPC catalog service (dial target)
	BackendDB   string // SQLite file for users and user_library

	JWTSecret      string   // HMAC key for signing JWTs (enforced in the auth step)
	AdminUsernames []string // users allowed to call admin endpoints
}

// Load reads the environment, falling back to the defaults from docs/contract.md §8.2.
func Load() Config {
	return Config{
		HTTPAddr:       getenv("HTTP_ADDR", ":8080"),
		TCPAddr:        getenv("TCP_ADDR", ":9090"),
		UDPAddr:        getenv("UDP_ADDR", ":9091"),
		CatalogAddr:    getenv("CATALOG_ADDR", "localhost:9092"),
		BackendDB:      getenv("BACKEND_DB", "data/backend.db"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		AdminUsernames: splitList(os.Getenv("ADMIN_USERNAMES")),
	}
}

// getenv returns the variable's value, or def when it is unset or empty.
func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// splitList turns "alice, bob" into ["alice", "bob"], dropping empty items.
func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
