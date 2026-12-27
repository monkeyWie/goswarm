package agents

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/monkeyWie/goswarm/internal/config"
	"golang.org/x/sys/windows/registry"
)

// The desktop package and the standalone CLI expose the same ZCode Protocol.
// ZCode Desktop registers one uninstall entry under a fixed product GUID. Only
// its InstallLocation is read; UninstallString is never interpreted.
const zcodeUninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\268ce9e6-a30b-5890-ad18-d4b3ebba5377`

// A per-user installation registers under HKCU. A machine-wide one appears in
// one of the two HKLM views, so each is asked in turn.
var zcodeUninstallRoots = []struct {
	root registry.Key
	view uint32
}{
	{registry.CURRENT_USER, 0},
	{registry.LOCAL_MACHINE, registry.WOW64_64KEY},
	{registry.LOCAL_MACHINE, registry.WOW64_32KEY},
}

// zcodeInstallLocations returns every InstallLocation that could be read. A
// missing, unreadable or non-string entry is skipped on its own.
func zcodeInstallLocations() []string {
	var locations []string
	for _, candidate := range zcodeUninstallRoots {
		key, err := registry.OpenKey(candidate.root, zcodeUninstallKey, registry.QUERY_VALUE|candidate.view)
		if err != nil {
			continue
		}
		location, _, err := key.GetStringValue("InstallLocation")
		key.Close()
		if err != nil {
			continue
		}
		locations = append(locations, location)
	}
	return locations
}

func zcodePreset() config.Agent {
	def := zcodeCLI()
	// The npm shim (zcode.cmd) lets cmd.exe re-quote every argument, so it
	// counts as absent and the desktop package below takes its place.
	if path, err := resolveExecutable(def.Command); err == nil && validateExecutable(path) == nil {
		return def
	}
	home, _ := os.UserHomeDir()
	return zcodeDesktopPreset(def, zcodeInstallLocations(), home)
}

// zcodeDesktopPreset takes the first complete desktop package among the
// InstallLocation candidates. Without one it returns def unchanged, so the CLI
// is still reported as missing and a saved override keeps its meaning.
func zcodeDesktopPreset(def config.Agent, locations []string, home string) config.Agent {
	v2 := ""
	if filepath.IsAbs(home) {
		v2 = filepath.Join(home, ".zcode", "v2")
	}
	for _, location := range locations {
		root, ok := zcodeLocalInstall(location)
		if !ok {
			continue
		}
		executable := filepath.Join(root, "ZCode.exe")
		entry := filepath.Join(root, "resources", "glm", "zcode.cjs")
		builtin := filepath.Join(root, "resources", "config", "provider", zcodeBuiltinFile)
		if !zcodeRegularFiles(executable, entry, builtin) {
			continue
		}
		def.Command = executable
		def.Args = []string{entry, "app-server"}
		// ZCode.exe is the Electron binary. ELECTRON_RUN_AS_NODE turns it into a
		// Node runtime for this child only: the entry runs without a window.
		def.Env = map[string]string{"ELECTRON_RUN_AS_NODE": "1", zcodeBuiltinEnv: builtin}
		if v2 != "" {
			// Both provider paths stay explicit: the runtime boots from the table
			// this host names, so account discovery derives the revision it expects.
			def.Env[zcodeBuiltinEnv] = zcodeNewestTable(builtin, v2)
			def.Env[zcodePersonalEnv] = filepath.Join(v2, "provider_config.json")
		}
		return def
	}
	return def
}

// zcodeLocalInstall accepts a drive-letter path such as C:\Apps\ZCode. Network
// shares, device namespaces and relative values name no local package and are
// not followed.
func zcodeLocalInstall(location string) (string, bool) {
	location = strings.TrimSpace(location)
	if len(location) < 3 || !zcodeDriveLetter(location[0]) || location[1] != ':' || !os.IsPathSeparator(location[2]) {
		return "", false
	}
	return location, true
}

func zcodeDriveLetter(c byte) bool {
	return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z'
}

// zcodeRegularFiles reports whether every path is an existing regular file.
func zcodeRegularFiles(paths ...string) bool {
	for _, path := range paths {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}
