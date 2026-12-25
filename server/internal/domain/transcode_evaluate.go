package domain

import (
	"path/filepath"
)

// CleanFolder is how a root folder exclusion is stored and compared.
func CleanFolder(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Clean(path)
}
