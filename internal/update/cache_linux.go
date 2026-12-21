//go:build linux

package update

import "path/filepath"

func writeUpdateCache(cacheDir string, data any, now float64) {
	_ = WriteCache(filepath.Join(cacheDir, "update_check.json"), data, now)
}
