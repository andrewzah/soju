package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewOAuth2DiscoveryURL(t *testing.T) {
	testCases := []struct {
		name       string
		issuerPath string
		wantPath   string
	}{
		{"subpath with trailing slash", "/application/o/soju/", "/.well-known/oauth-authorization-server/application/o/soju/"},
		{"subpath without trailing slash", "/application/o/soju", "/.well-known/oauth-authorization-server/application/o/soju"},
		{"no path", "", "/.well-known/oauth-authorization-server"},
		{"root path", "/", "/.well-known/oauth-authorization-server"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			gotPath := ""
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]any{
					"issuer":                 "https://example.com",
					"introspection_endpoint": "https://example.com/introspect",
				})
			}))
			defer srv.Close()

			if _, err := New(DriverOAuth2, srv.URL+tc.issuerPath); err != nil {
				t.Fatalf("New() = %v", err)
			}
			if gotPath != tc.wantPath {
				t.Errorf("requested discovery path = %q, want %q", gotPath, tc.wantPath)
			}
		})
	}
}
