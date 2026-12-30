//go:build !js

package hubui

import (
	"testing"
	"time"
)

func TestNativeServiceDefault(t *testing.T) {
	original := DefaultService
	t.Cleanup(func() { DefaultService = original })
	const custom = "https://self.example.test"
	DefaultService = custom + "/"
	t.Setenv("GOSWARM_SERVER_URL", "https://runtime.example.test")

	app, _ := welcomeApp(t, newWelcomeFixture(), true)
	app.Find("id:welcome-pair")
	if app.Exists("id:account-start") || serviceOrigin() != custom {
		t.Fatalf("expected pairing on the built-in self-hosted service, got %q", serviceOrigin())
	}
	app.Press("id:welcome-settings")
	app.WaitFor("id:server-url", time.Second)
	app.Clear("id:server-url")
	app.Type("id:server-url", officialServiceOrigin)
	app.Press("id:dialog-save")
	// The fixture restores a linked account. Sign out to check the login entry.
	app.WaitFor("id:session-list-placeholder", time.Second)
	app.Press("id:sidebar-menu")
	app.WaitFor("id:account-logout", time.Second)
	app.Press("id:account-logout")
	app.WaitFor("id:account-start", time.Second)
	app.Press("id:welcome-settings")
	app.WaitFor("id:server-url", time.Second)
	if got := app.Find("id:server-url").Text; got != officialServiceOrigin {
		t.Fatalf("saved service = %q", got)
	}
	app.Press("id:restore-server")
	if got := app.Find("id:server-url").Text; got != custom {
		t.Fatalf("restored service = %q", got)
	}
}
