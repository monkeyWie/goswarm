// Package brandicons shares platform, Agent and browser artwork with the website.
package brandicons

import (
	"embed"
	"encoding/json"
	"strings"
)

//go:embed paths.json
var pathsJSON []byte

//go:embed agents/*.svg
var agents embed.FS

// AgentSVGs keeps the product artwork's own fills and gradients. Each
// filename is the exact Provider ID, independent of display name or model.
func AgentSVGs() map[string][]byte {
	files, err := agents.ReadDir("agents")
	if err != nil {
		panic(err)
	}
	icons := make(map[string][]byte, len(files))
	for _, file := range files {
		data, err := agents.ReadFile("agents/" + file.Name())
		if err != nil {
			panic(err)
		}
		icons[strings.TrimSuffix(file.Name(), ".svg")] = data
	}
	return icons
}

func Paths() map[string]string {
	var paths map[string]string
	if err := json.Unmarshal(pathsJSON, &paths); err != nil {
		panic(err)
	}
	return paths
}

//go:embed google.json
var googleJSON []byte

// GoogleSVG shares the four-color sign-in mark with the account page.
func GoogleSVG() []byte {
	var parts []struct{ Fill, D string }
	if err := json.Unmarshal(googleJSON, &parts); err != nil {
		panic(err)
	}
	var svg strings.Builder
	svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">`)
	for _, part := range parts {
		svg.WriteString(`<path fill="` + part.Fill + `" d="` + part.D + `"/>`)
	}
	svg.WriteString("</svg>")
	return []byte(svg.String())
}

//go:embed tiers.json
var tierJSON []byte

// TierPaths is keyed by the fixed membership rank, never a display name.
func TierPaths() map[int64]string {
	var tiers []struct {
		Level int64
		Path  string
	}
	if err := json.Unmarshal(tierJSON, &tiers); err != nil {
		panic(err)
	}
	paths := make(map[int64]string, len(tiers))
	for _, t := range tiers {
		paths[t.Level] = t.Path
	}
	return paths
}
