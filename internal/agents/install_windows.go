package agents

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\`

type installValue struct {
	key, name string
}

type installReader func(registry.Key, installValue, uint32) string

func readInstallValue(root registry.Key, value installValue, view uint32) string {
	key, err := registry.OpenKey(root, value.key, registry.QUERY_VALUE|view)
	if err != nil {
		return ""
	}
	defer key.Close()
	location, _, err := key.GetStringValue(value.name)
	if err != nil {
		return ""
	}
	return location
}

// Check all known keys for the current user before either machine view.
// An uninstall entry can survive a move or lack its installation directory.
func installLocations(read installReader, values ...installValue) []string {
	var locations []string
	for _, hive := range []struct {
		root registry.Key
		view uint32
	}{
		{registry.CURRENT_USER, 0},
		{registry.LOCAL_MACHINE, registry.WOW64_64KEY},
		{registry.LOCAL_MACHINE, registry.WOW64_32KEY},
	} {
		for _, value := range values {
			if location := read(hive.root, value, hive.view); location != "" {
				locations = append(locations, location)
			}
		}
	}
	return locations
}

// Accept drive-letter paths only. Never follow a UNC path, device namespace
// or relative path from an installer.
func localInstall(location string) (string, bool) {
	location = strings.TrimSpace(location)
	if len(location) < 3 || !driveLetter(location[0]) || location[1] != ':' || !os.IsPathSeparator(location[2]) {
		return "", false
	}
	return location, true
}

func driveLetter(c byte) bool {
	return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z'
}

func regularFiles(paths ...string) bool {
	for _, path := range paths {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

func installedACPExecutable(command string) string {
	return windowsACPExecutable(command, readInstallValue)
}

// Only use a documented CLI belonging to this command. A desktop app or IDE
// by itself cannot serve the ACP protocol.
func windowsACPExecutable(command string, read installReader) string {
	switch command {
	case "kiro-cli":
		for _, dir := range installLocations(read, installValue{`Software\Kiro\CLI`, "InstallPath"}) {
			if path := installedFile(dir, "kiro-cli.exe"); path != "" {
				return path
			}
		}
	case "opencode":
		for _, dir := range installLocations(read,
			installValue{uninstallKey + "ai.opencode.desktop", "InstallLocation"},
			installValue{uninstallKey + "OpenCode", "InstallLocation"},
			installValue{`Software\opencode\OpenCode`, ""},
		) {
			if cli := openCodeDesktopCLI(dir); cli != "" {
				return cli
			}
		}
	case "agy":
		return installedFile(os.Getenv("LOCALAPPDATA"), `agy\bin\agy.exe`)
	case "grok":
		return installedFile(os.Getenv("USERPROFILE"), `.grok\bin\grok.exe`)
	}
	return ""
}

func openCodeDesktopCLI(dir string) string {
	// Tauri's NSIS installer quotes InstallLocation and also writes the
	// unquoted directory as the default value of its product key.
	dir = strings.TrimSpace(dir)
	if len(dir) >= 2 && dir[0] == '"' && dir[len(dir)-1] == '"' {
		dir = dir[1 : len(dir)-1]
	}
	cli := installedFile(dir, "opencode-cli.exe")
	if cli == "" {
		return ""
	}
	root := filepath.Dir(cli)
	if regularFiles(filepath.Join(root, "opencode-desktop.exe")) || regularFiles(filepath.Join(root, "OpenCode.exe")) {
		return cli
	}
	return ""
}

func installedFile(dir, name string) string {
	root, ok := localInstall(dir)
	if !ok {
		return ""
	}
	path := filepath.Join(root, name)
	if !regularFiles(path) {
		return ""
	}
	return path
}
