package agents

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

func claudeDesktopStores() []string {
	var stores []string
	add := func(base string, names ...string) {
		if !filepath.IsAbs(base) {
			return
		}
		for _, name := range names {
			stores = append(stores, filepath.Join(base, name, "local-agent-mode-sessions"))
		}
	}
	add(os.Getenv("LOCALAPPDATA"), `Claude-Data\claude_pzs8sxrjxfjjc`, "Claude-3p")
	add(os.Getenv("APPDATA"), "Claude", "Claude-3p")
	return stores
}

func claudeDesktopBinary(dir string) string { return filepath.Join(dir, "claude.exe") }

// The path already ends in .exe. Windows does not use Unix execute bits.
func claudeExecutable(os.FileInfo) bool { return true }

func claudeProcessAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// Access denied does not prove that the owner has exited.
		return !errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)
	status, err := windows.WaitForSingleObject(h, 0)
	return err != nil || status != windows.WAIT_OBJECT_0
}

var claudeWinTrust = windows.NewLazySystemDLL("wintrust.dll")

// Leading fields of CRYPT_PROVIDER_CERT, borrowed until WTD_STATEACTION_CLOSE.
type claudeProviderCert struct {
	size uint32
	cert *windows.CertContext
}

// Inspect the leaf of the chain WinVerifyTrust actually verified, not an
// arbitrary certificate included in the executable's signature block.
func verifyClaudeDesktopCLI(ctx context.Context, path string) bool {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil || ctx.Err() != nil {
		return false
	}
	file := windows.WinTrustFileInfo{Size: uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})), FilePath: name}
	data := windows.WinTrustData{
		Size: uint32(unsafe.Sizeof(windows.WinTrustData{})), UIChoice: windows.WTD_UI_NONE,
		UnionChoice: windows.WTD_CHOICE_FILE, StateAction: windows.WTD_STATEACTION_VERIFY,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&file),
		ProvFlags:                       windows.WTD_CACHE_ONLY_URL_RETRIEVAL,
	}
	err = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	defer func() {
		data.StateAction = windows.WTD_STATEACTION_CLOSE
		windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	}()
	if err != nil || data.StateData == 0 || ctx.Err() != nil {
		return false
	}
	provider, _, _ := claudeWinTrust.NewProc("WTHelperProvDataFromStateData").Call(uintptr(data.StateData))
	if provider == 0 {
		return false
	}
	signer, _, _ := claudeWinTrust.NewProc("WTHelperGetProvSignerFromChain").Call(provider, 0, 0, 0)
	if signer == 0 {
		return false
	}
	var certificate func(uintptr, uint32) *claudeProviderCert
	purego.RegisterFunc(&certificate, claudeWinTrust.NewProc("WTHelperGetProvCertFromChain").Addr())
	leaf := certificate(signer, 0)
	if leaf == nil || leaf.cert == nil {
		return false
	}
	org, _ := windows.BytePtrFromString("2.5.4.10")
	var subject [128]uint16
	n := windows.CertGetNameString(leaf.cert, windows.CERT_NAME_ATTR_TYPE, 0, unsafe.Pointer(org), &subject[0], uint32(len(subject)))
	return n > 1 && windows.UTF16ToString(subject[:]) == "Anthropic, PBC"
}
