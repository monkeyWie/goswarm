package agents

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/monkeyWie/goswarm/internal/config"
)

func TestZCodeBundledRuntimeTable(t *testing.T) {
	resources := t.TempDir()
	data := t.TempDir()
	bundled := filepath.Join(resources, "config", "provider", zcodeBuiltinFile)
	if err := os.MkdirAll(filepath.Dir(bundled), 0700); err != nil {
		t.Fatal(err)
	}
	const original = `{"revision":2}`
	if err := os.WriteFile(bundled, []byte(original), 0400); err != nil {
		t.Fatal(err)
	}
	personal := filepath.Join(data, "provider_config.json")
	setup := func(dir, table string) string {
		t.Helper()
		def := config.Agent{Protocol: "zcode", Args: []string{filepath.Join(resources, "glm", "zcode.cjs"), "app-server"},
			Env: map[string]string{"ELECTRON_RUN_AS_NODE": "1", zcodeBuiltinEnv: table, zcodePersonalEnv: personal}}
		p := &Provider{dir: dir, id: "test", def: def}
		UseZCodeLogin(p)
		path := p.sessionDefinition("fixture").Env[zcodeBuiltinEnv]
		if path != p.zcodeLogin.def.Env[zcodeBuiltinEnv] || p.def.Env[zcodePersonalEnv] != personal || def.Env[zcodeBuiltinEnv] != table {
			t.Fatal("inconsistent provider configuration")
		}
		return path
	}
	path := setup(data, bundled)
	if rel, err := filepath.Rel(data, path); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("expected a private runtime table", path)
	}
	check := func(name, want string) {
		t.Helper()
		if raw, err := os.ReadFile(name); err != nil || string(raw) != want {
			t.Fatalf("unexpected table at %s: %s, %v", name, raw, err)
		}
	}
	check(path, original)
	for _, rev := range []string{`{"revision":1}`, `{"revision":3}`} {
		if err := os.WriteFile(path, []byte(rev), 0600); err != nil {
			t.Fatal(err)
		}
		if path != setup(data, bundled) {
			t.Fatal("unstable runtime path")
		}
		if rev == `{"revision":1}` {
			check(path, original)
		} else {
			check(path, rev)
		}
	}
	check(bundled, original)
	external := filepath.Join(data, "external", zcodeBuiltinFile)
	if setup(data, external) != external {
		t.Fatal("external cache or custom path changed")
	}
	if setup(bundled, bundled) != "" {
		t.Fatal("unwritable cache should leave the table to the CLI")
	}
}
