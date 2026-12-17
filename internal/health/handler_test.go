package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type fakePinger struct {
	err   error
	delay time.Duration
}

func (f fakePinger) Ping(ctx context.Context) error {
	select {
	case <-time.After(f.delay):
		return f.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func get(t *testing.T, p Pinger) map[string]string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	Routes(r.Group("/api"), p)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/health", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", w.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestHealth(t *testing.T) {
	if b := get(t, fakePinger{}); b["status"] != "ok" || b["catalog"] != "up" {
		t.Fatalf("catalog up: body = %v", b)
	}
	if b := get(t, fakePinger{err: errors.New("unavailable")}); b["status"] != "ok" || b["catalog"] != "down" {
		t.Fatalf("catalog down: body = %v", b)
	}
}

func TestHealthCatalogHangs(t *testing.T) {
	start := time.Now()
	b := get(t, fakePinger{delay: time.Minute})
	if b["catalog"] != "down" {
		t.Fatalf("body = %v, want catalog down", b)
	}
	if d := time.Since(start); d > 2*pingTimeout {
		t.Fatalf("health took %v, want about %v", d, pingTimeout)
	}
}
