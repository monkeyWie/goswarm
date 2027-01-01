package app

import (
	"context"
	"os"
	"path/filepath"

	"github.com/monkeyWie/goswarm/internal/agents"
	"github.com/monkeyWie/goswarm/internal/codex"
	"github.com/monkeyWie/goswarm/internal/config"
	"github.com/monkeyWie/goswarm/internal/provider"
	"github.com/monkeyWie/goswarm/internal/tokens"
)

func tokenReader(index *tokens.Index, providers map[string]provider.Provider) func(context.Context, tokens.Query) (tokens.Page, error) {
	return func(ctx context.Context, q tokens.Query) (tokens.Page, error) {
		page, err := index.Read(ctx, q)
		if err != nil {
			return tokens.Page{}, err
		}
		aliases := map[string]map[string]string{}
		for i := range page.Rows {
			row := &page.Rows[i]
			p, ok := providers[row.Agent].(*agents.Provider)
			if !ok {
				continue
			}
			if _, ok := aliases[row.Agent]; !ok {
				aliases[row.Agent] = p.TokenSessionAliases()
			}
			row.Local = aliases[row.Agent][row.Session]
		}
		return page, nil
	}
}

func tokenSources(c config.Config, providers map[string]provider.Provider) []tokens.Source {
	var sources []tokens.Source
	add := func(agent, kind, path string) {
		if filepath.IsAbs(path) {
			sources = append(sources, tokens.Source{Agent: agent, Kind: kind, Path: path})
		}
	}
	if _, ok := providers["codex-app"].(*codex.Provider); ok {
		for _, p := range codex.SessionRoots() {
			add("codex-app", "codex", p)
		}
	}
	for id, def := range agents.Catalog(c.Agents) {
		if _, ok := providers[id].(*agents.Provider); !ok {
			continue
		}
		data, ok := def.Env["XDG_DATA_HOME"]
		if !ok {
			data = os.Getenv("XDG_DATA_HOME")
		}
		if !filepath.IsAbs(data) {
			if home, err := os.UserHomeDir(); err == nil {
				data = filepath.Join(home, ".local", "share")
			}
		}
		switch def.Protocol {
		case "claude":
			if p, err := agents.ClaudeProjects(def.Env); err == nil {
				add(id, "claude", p)
			}
		case "pi":
			if p, _, err := agents.PiSessionDirectory(def); err == nil {
				add(id, "pi", p)
			}
			add(id, "pi", filepath.Join(c.DataDir, "pi", id))
		case "acp":
			switch id {
			case "opencode":
				add(id, "opencode", filepath.Join(data, "opencode"))
			case "muse-code":
				add(id, "muse", filepath.Join(data, "muse", "sessions"))
			}
		}
	}
	return sources
}
