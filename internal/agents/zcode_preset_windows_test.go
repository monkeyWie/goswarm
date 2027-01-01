package agents

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// zcodeWindowsPackage writes an empty desktop package below root. Its files are
// never executed: the preset is verified through the paths it names.
func zcodeWindowsPackage(t *testing.T, root string) (executable, entry, builtin string) {
	t.Helper()
	entry = filepath.Join(root, "resources", "glm", "zcode.cjs")
	builtin = filepath.Join(root, "resources", "config", "provider", zcodeBuiltinFile)
	for _, path := range []string{filepath.Join(root, "ZCode.exe"), entry, builtin} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		body := ""
		if path == builtin {
			body = `{"revision":1}`
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(root, "ZCode.exe"), entry, builtin
}

// A CLI that starts directly keeps the plain preset; the desktop package is
// not consulted, and PATHEXT prefers zcode.exe over the shim beside it.
func TestZCodeWindowsPresetKeepsCLI(t *testing.T) {
	for _, names := range [][]string{{"zcode.exe"}, {"zcode.cmd", "zcode.exe"}} {
		bin := windowsAgentPath(t, names...)
		def := zcodePreset()
		if def.Name != "ZCode" || def.Protocol != "zcode" || def.Command != "zcode" || !slices.Equal(def.Args, []string{"app-server"}) || def.Env != nil {
			t.Fatalf("%v: usable CLI replaced by %+v", names, def)
		}
		if path, err := resolveAgentExecutable(def); err != nil || path != filepath.Join(bin, "zcode.exe") {
			t.Fatalf("%v: resolved to %q, %v", names, path, err)
		}
	}
}

// cmd.exe re-quotes the arguments of an npm shim, so a machine whose PATH holds
// only zcode.cmd or zcode.bat is served by the desktop package instead.
func TestZCodeWindowsPresetScriptShimFallsBackToDesktop(t *testing.T) {
	for _, name := range []string{"zcode.cmd", "zcode.bat"} {
		t.Run(name, func(t *testing.T) {
			bin := windowsAgentPath(t, name)
			path, err := exec.LookPath("zcode")
			if err != nil || path != filepath.Join(bin, name) {
				t.Fatalf("shim did not resolve to itself: %q %v", path, err)
			}
			if _, err := resolveExecutable("zcode"); err == nil {
				t.Fatal("the shell shim would be started directly")
			}
			executable, entry, _ := zcodeWindowsPackage(t, filepath.Join(t.TempDir(), "ZCode"))
			def := zcodeDesktopPreset(zcodeCLI(), []string{filepath.Dir(executable)}, t.TempDir())
			if def.Command != executable || !slices.Equal(def.Args, []string{entry, "app-server"}) {
				t.Fatalf("desktop package did not replace the shim: %+v", def)
			}
		})
	}
}

func TestZCodeWindowsPresetProductRegistryKey(t *testing.T) {
	// ZCode 3.17.2 registers a machine-wide uninstall entry without an
	// InstallLocation. Its NSIS product key holds the actual directory.
	executable, entry, _ := zcodeWindowsPackage(t, filepath.Join(t.TempDir(), "软件", "ZCode"))
	for _, tc := range []struct {
		name string
		root registry.Key
		view uint32
	}{
		{"machine64", registry.LOCAL_MACHINE, registry.WOW64_64KEY},
		{"machine32", registry.LOCAL_MACHINE, registry.WOW64_32KEY},
		{"user", registry.CURRENT_USER, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			locations := zcodeInstallLocations(func(root registry.Key, value installValue, view uint32) string {
				if root == tc.root && view == tc.view && value.name == "InstallLocation" && value.key == `Software\268ce9e6-a30b-5890-ad18-d4b3ebba5377` {
					return filepath.Dir(executable)
				}
				return ""
			})
			def := zcodeDesktopPreset(zcodeCLI(), locations, t.TempDir())
			if def.Command != executable || !slices.Equal(def.Args, []string{entry, "app-server"}) {
				t.Fatalf("product key not used: %q %q", def.Command, def.Args)
			}
		})
	}
}

func TestZCodeWindowsPresetDesktopLocations(t *testing.T) {
	for _, tc := range []struct {
		name string
		path string
		read func(root string) string
	}{
		{"plain", `ZCode`, func(root string) string { return root }},
		{"spaces", `Program Files\ZCode`, func(root string) string { return root }},
		{"chinese", `工具\ZCode 桌面版`, func(root string) string { return root }},
		{"special characters", `Apps (x86)\zcode [4.2.1] & z.ai's build`, func(root string) string { return root }},
		{"forward slashes", `ZCode`, func(root string) string { return strings.ReplaceAll(root, `\`, "/") }},
		{"padded", `ZCode`, func(root string) string { return "  " + root + `\  ` }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), tc.path)
			executable, entry, builtin := zcodeWindowsPackage(t, root)
			home := t.TempDir()
			def := zcodeDesktopPreset(zcodeCLI(), []string{tc.read(root)}, home)
			if def.Name != "ZCode" || def.Protocol != "zcode" {
				t.Fatalf("identity changed: %+v", def)
			}
			if def.Command != executable || !slices.Equal(def.Args, []string{entry, "app-server"}) {
				t.Fatalf("launch: %q %q", def.Command, def.Args)
			}
			want := map[string]string{
				"ELECTRON_RUN_AS_NODE": "1",
				zcodeBuiltinEnv:        builtin,
				zcodePersonalEnv:       filepath.Join(home, ".zcode", "v2", "provider_config.json"),
			}
			if !maps.Equal(def.Env, want) {
				t.Fatalf("environment: %v", def.Env)
			}
			if !zcodeBundledCLI(def) {
				t.Fatal("the desktop package was not recognized as the bundled CLI")
			}
		})
	}
}

func TestZCodeWindowsPresetRequiresPackageFiles(t *testing.T) {
	for _, tc := range []struct {
		label   string
		missing string
	}{
		{"executable", `ZCode.exe`},
		{"entry script", `resources\glm\zcode.cjs`},
		{"provider table", `resources\config\provider\zcode-builtin.json`},
	} {
		for _, instead := range []string{"absent", "a directory"} {
			t.Run(tc.label+" "+instead, func(t *testing.T) {
				root := filepath.Join(t.TempDir(), "ZCode")
				zcodeWindowsPackage(t, root)
				target := filepath.Join(root, tc.missing)
				if err := os.Remove(target); err != nil {
					t.Fatal(err)
				}
				if instead == "a directory" {
					if err := os.Mkdir(target, 0700); err != nil {
						t.Fatal(err)
					}
				}
				def := zcodeDesktopPreset(zcodeCLI(), []string{root}, t.TempDir())
				if def.Command != "zcode" || def.Env != nil {
					t.Fatalf("incomplete package accepted: %+v", def)
				}
			})
		}
	}
}

// An uninstall entry outlives an emptied or moved installation. The first
// complete candidate wins.
func TestZCodeWindowsPresetSkipsStaleLocation(t *testing.T) {
	base := t.TempDir()
	stale := filepath.Join(base, "stale", "ZCode")
	if err := os.MkdirAll(stale, 0700); err != nil {
		t.Fatal(err)
	}
	executable, _, _ := zcodeWindowsPackage(t, filepath.Join(base, "moved", "ZCode"))
	def := zcodeDesktopPreset(zcodeCLI(), []string{stale, "", filepath.Join(base, "uninstalled"), filepath.Dir(executable)}, t.TempDir())
	if def.Command != executable {
		t.Fatalf("stale entry %q shadowed the installed package %q", def.Command, executable)
	}
}

// Without a package the CLI definition stays as it was: the host keeps
// reporting the CLI as missing instead of presenting an unusable Agent.
func TestZCodeWindowsPresetWithoutDesktopKeepsCLI(t *testing.T) {
	windowsAgentPath(t)
	gone := filepath.Join(t.TempDir(), "ZCode")
	for _, locations := range [][]string{nil, {}, {"", gone, `relative`, `\ZCode`}} {
		def := zcodeDesktopPreset(zcodeCLI(), locations, t.TempDir())
		if def.Name != "ZCode" || def.Protocol != "zcode" || def.Command != "zcode" || !slices.Equal(def.Args, []string{"app-server"}) || def.Env != nil {
			t.Fatalf("%q replaced the CLI definition: %+v", locations, def)
		}
		if _, err := resolveAgentExecutable(def); err == nil {
			t.Fatalf("%q hid that the CLI is missing", locations)
		}
	}
}

// Desktop refreshes its provider table below the user's data directory. The
// preset names the newest revision, and without a usable home directory names
// no path of its own.
func TestZCodeWindowsPresetProviderTables(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(t.TempDir(), "ZCode")
	_, _, builtin := zcodeWindowsPackage(t, root)
	personal := filepath.Join(home, ".zcode", "v2", "provider_config.json")
	cached := filepath.Join(home, ".zcode", "v2", "runtime", "provider", zcodeClientPlatform(), "4.2.1", "endpoint-us", zcodeBuiltinFile)
	refresh := func(revision int) {
		if err := os.MkdirAll(filepath.Dir(cached), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(cached, []byte(fmt.Sprintf(`{"revision":%d}`, revision)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		def := zcodeDesktopPreset(zcodeCLI(), []string{root}, home)
		if !maps.Equal(def.Env, map[string]string{"ELECTRON_RUN_AS_NODE": "1", zcodeBuiltinEnv: want, zcodePersonalEnv: personal}) {
			t.Fatalf("provider table %q: %v", want, def.Env)
		}
	}
	check(builtin)
	refresh(1)
	check(builtin)
	refresh(2)
	check(cached)

	for _, unknown := range []string{"", ".", `relative\home`} {
		def := zcodeDesktopPreset(zcodeCLI(), []string{root}, unknown)
		if !maps.Equal(def.Env, map[string]string{"ELECTRON_RUN_AS_NODE": "1", zcodeBuiltinEnv: builtin}) {
			t.Fatalf("home %q: %v", unknown, def.Env)
		}
		if !zcodeBundledCLI(def) {
			t.Fatalf("home %q: the desktop package was not recognized as the bundled CLI", unknown)
		}
	}
}

// The status read and the executor launch resolve the package through the
// command every Agent uses. Nothing is started.
func TestZCodeWindowsPresetLaunchChain(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ZCode")
	executable, entry, builtin := zcodeWindowsPackage(t, root)
	def := zcodeDesktopPreset(zcodeCLI(), []string{root}, t.TempDir())
	if err := Validate("zcode", def); err != nil {
		t.Fatal(err)
	}
	if !zcodeBundledCLI(def) || zcodeBundledCLI(zcodeCLI()) {
		t.Fatalf("bundled CLI: desktop=%v plain=%v", zcodeBundledCLI(def), zcodeBundledCLI(zcodeCLI()))
	}
	p := New(context.Background(), "zcode-test", def, t.TempDir(), nil)
	t.Cleanup(func() { _ = p.Close() })
	if status := p.Status(context.Background()); !status.Installed || status.InstallPath != executable {
		t.Fatalf("status: installed=%v path=%q", status.Installed, status.InstallPath)
	}

	before, _ := os.LookupEnv("ELECTRON_RUN_AS_NODE")
	cmd, err := agentCommand(context.Background(), def, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Path != executable || !slices.Equal(cmd.Args, []string{executable, entry, "app-server"}) {
		t.Fatalf("launch: %q %q", cmd.Path, cmd.Args)
	}
	want := map[string]string{"ELECTRON_RUN_AS_NODE": "1", zcodeBuiltinEnv: builtin, zcodePersonalEnv: def.Env[zcodePersonalEnv]}
	for key, value := range want {
		line := ""
		for _, candidate := range cmd.Env {
			if strings.HasPrefix(candidate, key+"=") {
				line = candidate
			}
		}
		// A repeated name keeps its last value, so the package wins over the host.
		if line != key+"="+value {
			t.Fatalf("%s in the child environment: %q", key, line)
		}
	}
	if after, _ := os.LookupEnv("ELECTRON_RUN_AS_NODE"); after != before {
		t.Fatal("the child-only variable changed the host environment")
	}
}
