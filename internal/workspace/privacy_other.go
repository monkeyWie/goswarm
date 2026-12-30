//go:build !darwin || ios

package workspace

func protectedSessionPath(string) bool { return false }
