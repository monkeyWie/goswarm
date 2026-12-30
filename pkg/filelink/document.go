package filelink

import (
	"net/url"
	"path/filepath"
	"strings"
)

// DocumentImage returns a relative raster filename. The owner must still
// open it under the document directory with os.Root to contain symlinks.
func DocumentImage(source string) string {
	u, err := url.Parse(source)
	if err != nil || u.Scheme != "" || u.Host != "" || strings.ContainsAny(u.Path, "\x00:\\") || !IsRasterImage(u.Path) {
		return ""
	}
	name := filepath.FromSlash(u.Path)
	if !filepath.IsLocal(name) {
		return ""
	}
	return filepath.Clean(name)
}

const MaxDocumentBytes = 8 << 20
const MaxDocumentImageBytes = 16 << 20
