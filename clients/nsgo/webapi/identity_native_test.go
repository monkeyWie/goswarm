//go:build !js

package webapi

import (
	"context"
	"encoding/json"
	"github.com/monkeyWie/goswarm/internal/device"
	"github.com/monkeyWie/goswarm/internal/deviceservice"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBrowserRenameKeepsStoredIdentity(t *testing.T) {
	service, e := deviceservice.New(filepath.Join(t.TempDir(), "devices.json"), nil)
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(service)
	defer server.Close()
	api := New(&memoryStore{v: map[string][]byte{}})
	defer api.Close()
	ctx := context.Background()
	first, e := api.loadIdentity(ctx, server.URL, "Goswarm")
	if e != nil {
		t.Fatal(e)
	}
	info := device.ClientInfo{Name: "Microsoft Edge 157", Kind: "browser", Platform: "windows"}
	ctx = device.WithClientInfo(ctx, info)
	named, e := api.loadIdentity(ctx, server.URL, "outdated name")
	if e != nil {
		t.Fatal(e)
	}
	if named["name"] != "Microsoft Edge 157" || named["id"] != first["id"] || named["public"] != first["public"] || named["token"] != first["token"] {
		t.Fatal("browser rename changed identity")
	}
	again, e := api.loadIdentity(context.Background(), server.URL, "")
	var stored device.ClientInfo
	raw, _ := json.Marshal(again["info"])
	_ = json.Unmarshal(raw, &stored)
	if stored != info {
		t.Fatalf("profile not persisted: %#v", stored)
	}
	if e != nil || again["name"] != "Microsoft Edge 157" {
		t.Fatal("reconnect erased browser name", e)
	}
}

func TestWebAccountUsesWebsiteAuthAndDeviceSnapshot(t *testing.T) {
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Path)
		var p Object
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&p) != nil {
			t.Error("missing JSON")
		}
		if r.URL.Path == "/api/account/web-billing" {
			if r.Header.Get("Authorization") != "Bearer controller" || p["checkout"] != "bound" {
				t.Error("checkout missing identity or selection")
			}
			_ = json.NewEncoder(w).Encode(Object{"ticket": "fixture", "checkout": "bound"})
			return
		}
		if r.URL.Path == "/api/account/web-snapshot" {
			if r.Header.Get("Authorization") != "Bearer controller" {
				t.Error("missing controller identity")
			}
			_ = json.NewEncoder(w).Encode(Object{"linked": true, "devices": []Object{}})
			return
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("device credential sent to website authentication")
		}
		if r.URL.Path == "/api/auth/sign-in/social" && (p["disableRedirect"] != true || !strings.HasSuffix(str(p, "callbackURL"), "/api/account/device-login/return?state=fixture")) {
			t.Error("unexpected web callback")
		}
		_ = json.NewEncoder(w).Encode(Object{"ok": true, "token": "controller", "id": "browser", "name": "fixture"})
	}))
	defer server.Close()
	api := New(&memoryStore{v: map[string][]byte{}})
	defer api.Close()
	for _, action := range []string{"send", "verify", "password", "authorize", "exchange", "status", "billing", "logout"} {
		if _, err := api.Call(t.Context(), "client.account."+action, Object{"service": server.URL, "name": "fixture", "state": "fixture", "checkout": "bound"}, "", nil); err != nil {
			t.Fatal(action, err)
		}
	}
	expected := []string{"/api/account/email/send", "/api/account/email/verify", "/api/account/email/password", "/api/auth/sign-in/social", "/p2p/v1/devices/register", "/api/account/web-snapshot", "/api/account/web-snapshot", "/api/account/web-billing", "/api/auth/sign-out"}
	if !slices.Equal(seen, expected) {
		t.Fatal(seen)
	}
}
