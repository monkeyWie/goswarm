package system

import "os"

func FindCLI(configured, app string) string {
	paths := append([]string{configured}, bundledCLIPaths(app)...)
	for _, p := range paths {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() && isExecutable(st) {
			return p
		}
	}
	return standaloneCLI()
}
