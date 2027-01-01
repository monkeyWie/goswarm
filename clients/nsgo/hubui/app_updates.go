//go:build windows || linux || (darwin && !ios)

package hubui

import (
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/updater"
)

const nativeAppUpdates = true

// Set only by local builds that opt in to the UI preview.
var updatePreviewBuild string

type updatePhase uint8

const (
	updateIdle updatePhase = iota
	updateChecking
	updateCurrent
	updateUnavailable
	updateStore
	updateCheckFailed
	updateOffered
	updateDownloading
	updateDownloadFailed
	updateReady
	updateInstalling
	updateInstallFailed
	updateStarted
)

type appUpdates struct {
	sidebar      core.Ref
	phase        *core.Signal[updatePhase]
	restart      *core.Signal[bool]
	release      updater.Update
	preview      bool
	previewBytes *core.Signal[int64]
	stopPreview  func() bool
}

func (u *appUpdates) init(cx *core.Scope) {
	u.phase = core.NewSignal(cx, updateIdle)
	u.restart = core.NewSignal(cx, true)
	u.previewBytes = core.NewSignal(cx, int64(0))
}

const updateDueKey = "app-update-due"

func canCheckUpdates(cx *core.Scope) bool {
	switch updater.CapabilityOf(cx).Managed {
	case updater.ManagedSelf, updater.ManagedPage:
		return true
	}
	return false
}

// The workspace owns Find and the download. Closing a dialog or changing
// language never replaces an in-flight operation. CheckDaily would show
// NSGo's own alerts, so use Find and keep a separate due time.
func (u *appUpdates) observe(cx *core.Scope) {
	if !canCheckUpdates(cx) {
		return
	}
	var wake func() bool
	var check func()
	check = func() {
		if cx.Env().Lifecycle() != core.LifecycleActive {
			return
		}
		due, _ := cx.Storage().GetItem(updateDueKey)
		seconds, _ := strconv.ParseInt(due, 10, 64)
		delay := time.Unix(seconds, 0).Sub(cx.WallTime())
		if delay <= 0 || delay > 24*time.Hour {
			u.find(cx, true)
			delay = time.Hour
		}
		wake = cx.AfterFunc(delay, check)
	}
	cx.Effect(func() {
		active := cx.Env().Lifecycle() == core.LifecycleActive
		if wake != nil {
			wake()
			wake = nil
		}
		if active {
			cx.Run(check)
		}
	})
}

// Keep a found version visible for this run and rediscover it on launch.
// Never persist an unsigned offer or a temporary package URL.
func (u *appUpdates) find(cx *core.Scope, background bool) {
	phase := u.phase.GetUntracked()
	if phase >= updateOffered || phase == updateChecking {
		return
	}
	if !canCheckUpdates(cx) {
		u.phase.Set(choose(updater.CapabilityOf(cx).Managed == updater.ManagedStore, updateStore, updateUnavailable))
		return
	}
	u.phase.Set(updateChecking)
	updater.Find(cx, background, func(result updater.Update) {
		next := 24 * time.Hour
		switch {
		case result.Err != nil:
			next = time.Hour
			u.phase.Set(choose(background, updateIdle, updateCheckFailed))
		case result.Found():
			next = 0
			u.release = result
			u.restart.Set(true)
			u.phase.Set(updateOffered)
		case result.Managed == updater.ManagedStore || result.Shown:
			u.phase.Set(updateStore)
		case result.Managed == updater.ManagedChannel || result.Managed == updater.ManagedDevelopment:
			u.phase.Set(updateUnavailable)
		default:
			u.phase.Set(choose(background, updateIdle, updateCurrent))
		}
		_ = cx.Storage().SetItem(updateDueKey, strconv.FormatInt(cx.WallTime().Add(next).Unix(), 10))
	})
}

func (u *appUpdates) loaded(cx *core.Scope) int64 {
	if u.preview {
		return u.previewBytes.Get()
	}
	return core.UpdaterStatus(cx).Loaded
}

func (u *appUpdates) download(cx *core.Scope) {
	switch u.phase.GetUntracked() {
	case updateOffered, updateDownloadFailed:
	default:
		return
	}
	u.phase.Set(updateDownloading)
	if u.preview {
		u.simulateDownload(cx)
		return
	}
	updater.Download(cx, u.release, func(err error) {
		if cx.Disposed() {
			return
		}
		if err != nil {
			u.phase.Set(updateDownloadFailed)
			return
		}
		u.downloaded(cx)
	})
}

func (u *appUpdates) downloaded(cx *core.Scope) {
	u.phase.Set(updateReady)
	if !u.restart.GetUntracked() && !isMobile(cx) {
		if !u.preview {
			updater.InstallOnQuit(cx)
		}
		return
	}
	u.install(cx)
}

func (u *appUpdates) install(cx *core.Scope) {
	if phase := u.phase.GetUntracked(); phase != updateReady && phase != updateInstallFailed {
		return
	}
	if u.preview {
		u.phase.Set(updateStarted)
		return
	}
	u.phase.Set(updateInstalling)
	updater.Install(cx, func(err error) {
		if cx.Disposed() {
			return
		}
		u.phase.Set(choose(err != nil, updateInstallFailed, updateStarted))
	})
}

func (u *appUpdates) togglePreview() {
	if u.preview {
		if u.stopPreview != nil {
			u.stopPreview()
			u.stopPreview = nil
		}
		u.preview = false
		u.release = updater.Update{}
		u.phase.Set(updateIdle)
		return
	}
	u.preview = true
	u.release = updater.Update{Release: updater.Release{Version: "2.0.0-preview"}, Size: 20_000_000}
	u.restart.Set(true)
	u.phase.Set(updateOffered)
}

// The preview has no manifest, download URL or staged package. Only the UI
// clock advances, and both install paths stop before entering the updater.
func (u *appUpdates) simulateDownload(cx *core.Scope) {
	u.previewBytes.Set(0)
	var step func()
	step = func() {
		n := u.previewBytes.GetUntracked() + 200_000
		u.previewBytes.Set(n)
		if n >= u.release.Size {
			u.stopPreview = nil
			u.downloaded(cx)
			return
		}
		u.stopPreview = cx.AfterFunc(120*time.Millisecond, step)
	}
	u.stopPreview = cx.AfterFunc(120*time.Millisecond, step)
}
