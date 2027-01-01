package agents

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/monkeyWie/goswarm/internal/config"
	"golang.org/x/sys/windows/registry"
)

// Discovery fixtures contain only empty files. Never start a real Agent.
func installFixture(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// windowsAgentPath puts files of the given names on a PATH and user directory
// of their own, so nothing installed on the machine takes part.
func windowsAgentPath(t *testing.T, names ...string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		installFixture(t, bin, name)
	}
	t.Setenv("USERPROFILE", filepath.Dir(bin))
	t.Setenv("PATH", bin)
	t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	t.Setenv("NoDefaultCurrentDirectoryInExePath", "1")
	return bin
}

// Only a drive-letter path names a local package. Nothing here is followed.
func TestWindowsRejectsNonLocalInstallLocations(t *testing.T) {
	for _, location := range []string{
		"", "   ",
		`ZCode`, `relative\ZCode`, `.\ZCode`,
		`\ZCode`,
		`C:ZCode`, `C:`,
		`1:\ZCode`,
		`\\server\share\ZCode`, `//server/share/ZCode`, `\\server@ssl\ZCode`,
		`\\?\C:\ZCode`, `\\.\C:\ZCode`, `\??\C:\ZCode`, `\\?\UNC\server\share\ZCode`,
		`http://localhost/ZCode`, `"C:\ZCode"`, `%LOCALAPPDATA%\ZCode`,
	} {
		if got, ok := localInstall(location); ok {
			t.Errorf("%q accepted as %q", location, got)
		}
	}
	for _, location := range []string{`C:\`, `C:\Apps\ZCode`, `c:/apps/zcode`, ` D:\Apps\ZCode `} {
		got, ok := localInstall(location)
		if !ok || got != strings.TrimSpace(location) {
			t.Errorf("%q rejected: %q %v", location, got, ok)
		}
	}
}

func TestWindowsKiroInstallPath(t *testing.T) {
	user, machine := filepath.Join(t.TempDir(), "工具", "Kiro Cli"), t.TempDir()
	userCLI := installFixture(t, user, "kiro-cli.exe")
	machineCLI := installFixture(t, machine, "kiro-cli.exe")
	read := func(root registry.Key, value installValue, view uint32) string {
		if value.key != `Software\Kiro\CLI` || value.name != "InstallPath" {
			t.Fatalf("unexpected registry value %+v", value)
		}
		if root == registry.CURRENT_USER {
			return user
		}
		if root == registry.LOCAL_MACHINE && view == registry.WOW64_64KEY {
			return machine
		}
		return ""
	}
	if got := windowsACPExecutable("kiro-cli", read); got != userCLI {
		t.Fatalf("user installation lost priority: %q", got)
	}
	if err := os.Remove(userCLI); err != nil {
		t.Fatal(err)
	}
	if got := windowsACPExecutable("kiro-cli", read); got != machineCLI {
		t.Fatalf("stale user installation masked machine CLI: %q", got)
	}
	if err := os.Remove(machineCLI); err != nil {
		t.Fatal(err)
	}
	installFixture(t, user, "Kiro.exe")
	if got := windowsACPExecutable("kiro-cli", read); got != "" {
		t.Fatalf("IDE selected as CLI: %q", got)
	}
}

func TestWindowsOpenCodeDesktop(t *testing.T) {
	for _, tc := range []struct {
		name   string
		key    installValue
		gui    string
		quoted bool
	}{
		{"desktop", installValue{uninstallKey + "ai.opencode.desktop", "InstallLocation"}, "opencode-desktop.exe", false},
		{"tauri uninstall", installValue{uninstallKey + "OpenCode", "InstallLocation"}, "OpenCode.exe", true},
		{"tauri product", installValue{`Software\opencode\OpenCode`, ""}, "OpenCode.exe", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "OpenCode 桌面")
			gui := installFixture(t, dir, tc.gui)
			read := func(root registry.Key, value installValue, view uint32) string {
				if root == registry.CURRENT_USER {
					return `\\server\share\OpenCode`
				}
				if root != registry.LOCAL_MACHINE || view != registry.WOW64_32KEY || value != tc.key {
					return ""
				}
				if tc.quoted {
					return `"` + dir + `"`
				}
				return dir
			}
			if got := windowsACPExecutable("opencode", read); got != "" {
				t.Fatalf("accepted GUI without CLI: %q", got)
			}
			cli := installFixture(t, dir, "opencode-cli.exe")
			if got := windowsACPExecutable("opencode", read); got != cli {
				t.Fatalf("expected %q, got %q", cli, got)
			}
			if err := os.Remove(gui); err != nil {
				t.Fatal(err)
			}
			if got := windowsACPExecutable("opencode", read); got != "" {
				t.Fatalf("accepted an incomplete package: %q", got)
			}
		})
	}
}

func TestWindowsAgentDiscoveryAndLaunch(t *testing.T) {
	for _, tc := range []struct {
		command, base, path string
	}{
		{"agy", "LOCALAPPDATA", `agy\bin\agy.exe`},
		{"grok", "USERPROFILE", `.grok\bin\grok.exe`},
	} {
		t.Run(tc.command, func(t *testing.T) {
			bin := windowsAgentPath(t, tc.command+".cmd")
			root := t.TempDir()
			t.Setenv(tc.base, root)
			def := config.Agent{Protocol: "acp", Command: tc.command, Args: []string{"acp"}}
			p := New(t.Context(), "test-agent", def, t.TempDir(), nil)
			t.Cleanup(func() { _ = p.Close() })
			if status := p.Status(t.Context()); status.Installed || status.InstallPath != "" {
				t.Fatalf("script-only installation: %+v", status)
			}
			if _, err := agentCommand(t.Context(), def, nil, ""); err == nil {
				t.Fatal("accepted a script launcher")
			}
			check := func(want string) {
				t.Helper()
				if status := p.Status(t.Context()); !status.Installed || status.InstallPath != want {
					t.Fatalf("status: installed=%v path=%q want=%q", status.Installed, status.InstallPath, want)
				}
				cmd, err := agentCommand(t.Context(), def, nil, "")
				if err != nil {
					t.Fatal(err)
				}
				if cmd.Path != want || !slices.Equal(cmd.Args, []string{want, "acp"}) {
					t.Fatalf("launch: %q %q", cmd.Path, cmd.Args)
				}
			}
			installed := installFixture(t, root, tc.path)
			check(installed)
			native := installFixture(t, t.TempDir(), tc.command+".exe")
			t.Setenv("PATH", bin+";"+filepath.Dir(native))
			check(native)
			def.Env = map[string]string{"PATH": bin}
			if _, err := resolveAgentExecutable(def); err == nil {
				t.Fatal("explicit PATH escaped to the host PATH or vendor directory")
			}
			def.Env["PATH"] = bin + ";" + filepath.Dir(native)
			if got, err := resolveAgentExecutable(def); err != nil || got != native {
				t.Fatalf("explicit PATH: %q %v", got, err)
			}
			def.Command = filepath.Join(bin, tc.command+".cmd")
			if _, err := resolveAgentExecutable(def); err == nil {
				t.Fatal("explicit script replaced with a different executable")
			}
		})
	}
}

func TestWindowsAgentFallbackIsCommandSpecific(t *testing.T) {
	for _, command := range []string{"cursor-agent", "claude", "kiro", "gemini", "pi", "dsh", "muse", "custom"} {
		if got := windowsACPExecutable(command, func(registry.Key, installValue, uint32) string {
			t.Fatalf("unexpected registry lookup for %q", command)
			return ""
		}); got != "" {
			t.Fatalf("unexpected fallback for %q: %q", command, got)
		}
	}
}
