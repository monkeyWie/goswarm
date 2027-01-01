package agents

import (
	"os"
	"path/filepath"

	"github.com/monkeyWie/goswarm/internal/config"
)

// Some ZCode Desktop installers write InstallLocation only to the product
// key, even when the matching uninstall entry exists.
const zcodeProductID = "268ce9e6-a30b-5890-ad18-d4b3ebba5377"

func zcodeInstallLocations(read installReader) []string {
	return installLocations(read,
		installValue{uninstallKey + zcodeProductID, "InstallLocation"},
		installValue{`Software\` + zcodeProductID, "InstallLocation"},
	)
}

func zcodePreset() config.Agent {
	def := zcodeCLI()
	// The npm shim (zcode.cmd) lets cmd.exe re-quote every argument, so it
	// counts as absent and the desktop package below takes its place.
	if _, err := resolveExecutable(def.Command); err == nil {
		return def
	}
	home, _ := os.UserHomeDir()
	return zcodeDesktopPreset(def, zcodeInstallLocations(readInstallValue), home)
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
		root, ok := localInstall(location)
		if !ok {
			continue
		}
		executable := filepath.Join(root, "ZCode.exe")
		entry := filepath.Join(root, "resources", "glm", "zcode.cjs")
		builtin := filepath.Join(root, "resources", "config", "provider", zcodeBuiltinFile)
		if !regularFiles(executable, entry, builtin) {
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
