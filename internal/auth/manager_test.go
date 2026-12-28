package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/perfectscale/poc-cli/internal/profile"
)

func TestEnsureAccessTokenRejectsLegacyUserProfile(t *testing.T) {
	store, err := profile.NewStore(filepath.Join(t.TempDir(), "profiles"))
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}

	manager := NewManager(store, "pscli/v1.2.3")
	data := &profile.Data{
		SchemaVersion: 1,
		Name:          "default",
		AuthMode:      profile.AuthMode("user_token"),
		AccessToken:   "expired-token",
		ExpiresAt:     time.Now().UTC().Add(-5 * time.Minute),
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	_, err = manager.EnsureAccessToken(context.Background(), data)
	if err == nil {
		t.Fatal("EnsureAccessToken() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "only service-token auth is supported now") {
		t.Fatalf("error = %q, want legacy profile guidance", err)
	}
}

func TestEnsureAccessTokenRefreshSendsUserAgent(t *testing.T) {
	var gotUserAgent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserAgent = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{"data":{"access_token":"new-token","expires_in":3600}}`))
	}))
	defer server.Close()

	store, err := profile.NewStore(filepath.Join(t.TempDir(), "profiles"))
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}

	manager := NewManager(store, "pscli/v1.2.3")
	token, err := manager.EnsureAccessToken(context.Background(), &profile.Data{
		SchemaVersion: 1,
		Name:          "default",
		AuthMode:      profile.AuthModeServiceToken,
		PublicAPIURL:  server.URL + "/public/v1",
		AccessToken:   "expired-token",
		ExpiresAt:     time.Now().UTC().Add(-5 * time.Minute),
		ClientID:      "client-id",
		ClientSecret:  "client-secret",
	})
	if err != nil {
		t.Fatalf("EnsureAccessToken() error = %v", err)
	}
	if token != "new-token" {
		t.Fatalf("token = %q, want new-token", token)
	}
	if gotUserAgent != "pscli/v1.2.3" {
		t.Fatalf("user-agent = %q, want pscli/v1.2.3", gotUserAgent)
	}

	saved, err := manager.Load("default")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if saved.AccessToken != "new-token" {
		t.Fatalf("saved AccessToken = %q, want new-token", saved.AccessToken)
	}
}
