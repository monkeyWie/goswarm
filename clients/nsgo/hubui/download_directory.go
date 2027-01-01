package hubui

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

const downloadFolderKey = "download-folder"

// Path is local to the controller. Android uses a public relative path or a granted tree URI.
// A native picker may also supply an opaque bookmark that must be reopened.
type downloadFolder struct {
	Path  string `json:"path"`
	Token string `json:"token,omitempty"`
}

func (d downloadFolder) label(l locales.Messages) string {
	if !strings.HasPrefix(d.Path, "content://") {
		return d.Path
	}
	u, err := url.Parse(d.Path)
	if err != nil {
		return ""
	}
	tree, ok := strings.CutPrefix(u.Path, "/tree/")
	if !ok {
		return ""
	}
	// Only Android's storage provider defines tree IDs as volume:relative/path.
	volume, path, ok := strings.Cut(tree, ":")
	if u.Host != "com.android.externalstorage.documents" || !ok {
		return tree
	}
	root := l.DownloadExternalStorage()
	switch volume {
	case "primary":
		root = l.DownloadInternalStorage()
	case "home":
		root = l.DownloadDocuments()
	}
	if path = strings.Trim(path, "/"); path == "" {
		return root
	}
	return root + " / " + strings.ReplaceAll(path, "/", " / ")
}

func loadDownloadFolder(cx *core.Scope, publicDir string) downloadFolder {
	if isWeb() {
		return downloadFolder{}
	}
	if raw, _ := cx.Storage().GetItem(downloadFolderKey); raw != "" {
		var d downloadFolder
		if json.Unmarshal([]byte(raw), &d) == nil && (d.Path == "" || filepath.IsAbs(d.Path) || strings.HasPrefix(d.Path, "content://")) {
			return d
		}
	}
	if publicDir != "" {
		return downloadFolder{Path: publicDir}
	}
	if cx.Env().Desktop() {
		if dir, err := cx.UserDir(core.DownloadsDir); err == nil && filepath.IsAbs(dir) {
			return downloadFolder{Path: dir}
		}
	}
	return downloadFolder{}
}

func (s *State) setDownloadFolder(next downloadFolder) {
	m := &s.downloads
	old := m.folder.GetUntracked()
	m.restore = false
	m.folder.Set(next)
	storage := s.cx.Storage()
	if m.publicDir != "" && next.Path == m.publicDir {
		storage.RemoveItem(downloadFolderKey)
		if storage.Err() == nil {
			forgetDownloadGrant(s.cx)
		}
	} else {
		raw, _ := json.Marshal(next)
		storage.SetItem(downloadFolderKey, string(raw))
	}
	if storage.Err() != nil {
		s.showNotice(s.messages().DownloadFolderNotSaved())
	}
	if old.Token != next.Token {
		s.releaseDownloadFolder(old.Token)
	}
}

func (s *State) releaseDownloadFolder(token string) {
	if token == "" || s.downloads.folder.GetUntracked().Token == token {
		return
	}
	for _, t := range s.downloads.tasks.GetUntracked() {
		if t.folderToken == token {
			return
		}
	}
	s.cx.ReleaseDirectory(token, nil)
}

// A picker and any bookmark renewal belong to the workspace, not the menu,
// settings pane or session that initiated the request.
func (s *State) pickFolder(remember bool, done func(downloadFolder, error)) {
	m := &s.downloads
	if m.choosing.GetUntracked() {
		s.showNotice(s.messages().DownloadChoosingDir())
		done(downloadFolder{}, nil)
		return
	}
	m.choosing.Set(true)
	s.cx.Run(func() {
		m.pick(s.cx, remember, func(d downloadFolder, err error) {
			m.choosing.Set(false)
			if s.ctx.Err() != nil {
				return
			}
			done(d, err)
		})
	})
}

func (s *State) downloadDestination(saveAs bool, done func(downloadFolder, error)) {
	m := &s.downloads
	if isWeb() {
		m.pick(s.cx, false, done)
		return
	}
	if saveAs {
		s.pickFolder(false, done)
		return
	}
	d := m.folder.GetUntracked()
	if d.Path != "" && !m.restore {
		done(d, nil)
		return
	}
	// Multiple downloads can arrive while the first permission prompt is open.
	m.waiting = append(m.waiting, done)
	if len(m.waiting) > 1 {
		return
	}
	complete := func(dir downloadFolder, err error) {
		waiting := m.waiting
		m.waiting = nil
		if err == nil && dir.Path != "" {
			s.setDownloadFolder(dir)
		}
		for _, fn := range waiting {
			fn(dir, err)
		}
	}
	if !m.restore {
		s.pickFolder(true, complete)
		return
	}
	m.choosing.Set(true)
	s.cx.Run(func() {
		s.cx.OpenDirectory(d.Token, func(dir core.Directory, err error) {
			m.choosing.Set(false)
			if s.ctx.Err() != nil {
				return
			}
			if err != nil || dir.Path == "" || !dir.Writable {
				s.setDownloadFolder(downloadFolder{})
				s.pickFolder(true, complete)
				return
			}
			d.Path = dir.Path
			if dir.Token != "" {
				d.Token = dir.Token
			}
			complete(d, nil)
		})
	})
}

func (s *State) downloadFolderSetting(cx *core.Scope) core.Node {
	l := locales.For(cx)
	current := func() string {
		if s.downloads.choosing.Get() {
			return l.DownloadChoosingDir()
		}
		folder := s.downloads.folder.Get()
		if dir := s.downloads.publicDir; dir != "" && folder.Path == dir {
			return l.DownloadInternalStorage() + " / " + strings.ReplaceAll(dir, "/", " / ")
		}
		if name := folder.label(l); name != "" {
			return name
		}
		return l.ChooseDownloadDir()
	}
	hint := dynamicText(cx, current, 12, true)
	hint.TestID, hint.MaxLines = "download-folder-value", 2
	hint.Style.WhiteSpace = core.WhiteSpaceNormal
	pick := func() {
		s.pickFolder(true, func(d downloadFolder, err error) {
			if err != nil {
				s.showNotice(l.CannotPickDownloadDir(userErrorText(l, err)))
			} else if d.Path != "" {
				s.setDownloadFolder(d)
			}
		})
	}
	row := settingsAction(cx, "settings-download-folder", l.DefaultDownloadFolder(), lucide.FolderDown, hint, pick)
	row.Disabled = s.downloads.choosing.Get
	row.Label = ""
	row.LabelFunc = func() string { return l.DefaultDownloadFolder() + ", " + current() }
	if cx.Env().Desktop() {
		row.Tooltip = tooltipCard(cx, dynamicText(cx, current, 12, false))
	}
	if dir := s.downloads.publicDir; dir != "" {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			if s.downloads.choosing.Get() || s.downloads.folder.Get().Path == dir {
				return row
			}
			return base.Menu{
				TestID: row.TestID, LabelFunc: row.LabelFunc, Trigger: core.Group(row.Children),
				Style: row.Style, StyleFunc: row.StyleFunc, Placement: core.PlaceBottom, Align: core.AlignEnd, Margin: 8,
				PopupStyleFunc: func() core.Style { return contextMenuSurface(cx) },
				Children: []core.Node{
					contextMenuItem{TestID: "settings-download-choose", Text: l.ChooseDownloadDir(), Icon: lucide.FolderOpen, OnSelect: pick},
					contextMenuItem{TestID: "settings-download-reset", Text: l.RestoreDownloadFolder(), Icon: lucide.RotateCcw, OnSelect: func() {
						s.setDownloadFolder(downloadFolder{Path: dir})
					}},
				},
			}
		})
	}
	return row
}

func (s *State) downloadButtonMenu(cx *core.Scope, button core.Node, saveAs func()) core.Node {
	if !s.canSaveAs(cx) {
		return button
	}
	return contextMenu{Open: core.NewSignal(cx, false), Trigger: button, Children: []core.Node{
		contextMenuItem{TestID: "download-save-as", Text: locales.For(cx).SaveAs(), Icon: lucide.Save, OnSelect: saveAs},
	}}
}
