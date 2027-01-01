package hubui

import (
	"github.com/nsgo-dev/nsgo/core"
)

func publicDownloadDirectory(cx *core.Scope) string {
	// NSGo reports the Android API level in OSVersion.Major.
	if cx.Env().OSVersion().AtLeast(29, 0) {
		return "Download/Goswarm"
	}
	return ""
}

func forgetDownloadGrant(cx *core.Scope) {
	cx.CallHost("goswarm.reset-download-directory", nil, nil)
}

func openSavedDownload(cx *core.Scope, file savedDownload, folder bool, done func(error)) {
	cx.CallHost("goswarm.open-download", Object{"uri": file.path, "folder": folder}, func(_ any, err error) { done(err) })
}

func pickDownloadDirectory(cx *core.Scope, _ bool, done func(downloadFolder, error)) {
	cx.CallHostTimeout("goswarm.download-directory", nil, 0, func(v any, err error) { dir, _ := v.(string); done(downloadFolder{Path: dir}, err) })
}

func downloadStageDirectory(cx *core.Scope, _ string) string { return cx.CacheDir() }

func saveDownloadFile(cx *core.Scope, dir, name, mime string, f *downloadTemp, done func(savedDownload, error)) {
	cx.CallHostTimeout("goswarm.save-download", Object{"source": f.Name(), "name": name, "mime": mime, "directory": dir}, 0, func(v any, err error) {
		f.remove()
		result := object(v)
		if flag(result, "directoryExpired") {
			done(savedDownload{}, errDownloadDirectoryExpired)
			return
		}
		done(savedDownload{name: str(result, "name"), path: str(result, "uri")}, err)
	})
}
