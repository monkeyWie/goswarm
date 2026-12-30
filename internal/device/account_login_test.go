package device

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeviceAuthorize(t *testing.T) {
	const endpoint = "https://github.com/login/oauth/authorize"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RequestURI() != "/api/account/device-login/authorize" || r.Header.Get("Authorization") != "Bearer device-fixture" {
			t.Error("missing device authentication or incorrect method or path")
		}
		var fields map[string]string
		if json.NewDecoder(r.Body).Decode(&fields) != nil || len(fields) != 5 || fields["provider"] != "github" || fields["state"] != "state" || fields["challenge"] != "proof" || fields["challengeMethod"] != "S256" || fields["redirectURI"] != "ai.goswarm.app:/api/account/device-login/return" {
			t.Error("unexpected authorization request")
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"url": endpoint})
	}))
	defer server.Close()
	out, err := AccountAction(t.Context(), server.URL, "device-fixture", "authorize", AccountRequest{Provider: "github", State: "state", Challenge: "proof", ChallengeMethod: "S256", RedirectURI: "ai.goswarm.app:/api/account/device-login/return"})
	if err != nil || out["url"] != endpoint {
		t.Fatal("failed to read authorization URL", err)
	}
}

func TestBillingTicketUsesDeviceCredential(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RequestURI() != "/api/account/device-billing" || r.Header.Get("Authorization") != "Bearer test-device" {
			t.Error("invalid billing operation")
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"ticket": "test-ticket"})
	}))
	defer server.Close()
	out, err := AccountAction(t.Context(), server.URL, "test-device", "billing", AccountRequest{})
	if err != nil || out["ticket"] != "test-ticket" {
		t.Fatal("unexpected ticket response", err)
	}
}
