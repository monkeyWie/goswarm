package filelink

// LargeImage identifies rasters that require a host thumbnail before the
// controller can offer a preview. Keep the original available for download.
func LargeImage(width, height int64) bool {
	return height > 0 && width > 24_000_000/height
}
