package cli

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/perfectscale/poc-cli/internal/auth"
	"github.com/perfectscale/poc-cli/internal/config"
	"github.com/perfectscale/poc-cli/internal/profile"
)

func TestLoginWithServiceTokenSendsUserAgent(t *testing.T) {
	var gotUserAgent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserAgent = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{"data":{"access_token":"token-123","expires_in":3600}}`))
	}))
	defer server.Close()

	store, err := profile.NewStore(filepath.Join(t.TempDir(), "profiles"))
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	rt := &Runtime{
		Config: config.Settings{Profile: "default", PublicAPIURL: server.URL + "/public/v1"},
		Store:  store,
		Auth:   auth.NewManager(store, config.UserAgent("v1.2.3")),
		Writer: io.Discard,
	}

	if err := loginWithServiceToken(context.Background(), rt, "client-id", "client-secret"); err != nil {
		t.Fatalf("loginWithServiceToken() error = %v", err)
	}
	if gotUserAgent != "pscli/v1.2.3" {
		t.Fatalf("user-agent = %q, want pscli/v1.2.3", gotUserAgent)
	}

	saved, err := rt.LoadProfile()
	if err != nil {
		t.Fatalf("LoadProfile() error = %v", err)
	}
	if saved.AccessToken != "token-123" {
		t.Fatalf("saved AccessToken = %q, want token-123", saved.AccessToken)
	}
}
