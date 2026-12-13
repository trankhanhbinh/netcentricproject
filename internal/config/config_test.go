package config

import (
	"reflect"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	for _, k := range []string{"HTTP_ADDR", "TCP_ADDR", "UDP_ADDR", "CATALOG_ADDR", "BACKEND_DB", "JWT_SECRET", "ADMIN_USERNAMES"} {
		t.Setenv(k, "")
	}

	cfg := Load()

	want := Config{
		HTTPAddr:    ":8080",
		TCPAddr:     ":9090",
		UDPAddr:     ":9091",
		CatalogAddr: "localhost:9092",
		BackendDB:   "data/backend.db",
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("Load() = %+v, want %+v", cfg, want)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":8081")
	t.Setenv("TCP_ADDR", "127.0.0.1:7000")
	t.Setenv("JWT_SECRET", "s3cret")
	t.Setenv("ADMIN_USERNAMES", " alice, ,bob ")

	cfg := Load()

	if cfg.HTTPAddr != ":8081" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":8081")
	}
	if cfg.TCPAddr != "127.0.0.1:7000" {
		t.Errorf("TCPAddr = %q, want %q", cfg.TCPAddr, "127.0.0.1:7000")
	}
	if cfg.JWTSecret != "s3cret" {
		t.Errorf("JWTSecret = %q, want %q", cfg.JWTSecret, "s3cret")
	}
	if want := []string{"alice", "bob"}; !reflect.DeepEqual(cfg.AdminUsernames, want) {
		t.Errorf("AdminUsernames = %q, want %q", cfg.AdminUsernames, want)
	}
}
