package disk

import (
	"os"
	"path/filepath"

	"magpie/internal/arrimport"
)

// writeProbe is created and removed to check that the server can write to a folder.
const (
	writeProbe     = ".magpie-migration-check"
	writeProbeMode = 0o755
)

// ArrImportDisk checks paths on the server's own filesystem.
type ArrImportDisk struct{}

func NewArrImportDisk() ArrImportDisk { return ArrImportDisk{} }

func (ArrImportDisk) CheckFolder(path string) arrimport.PathAccess {
	if !filepath.IsAbs(path) {
		return arrimport.PathNotAbsolute
	}
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return arrimport.PathMissing
	case !info.IsDir():
		return arrimport.PathNotFolder
	}
	probe := filepath.Join(path, writeProbe)
	if err := os.Mkdir(probe, writeProbeMode); err != nil && !os.IsExist(err) {
		return arrimport.PathNotWritable
	}
	if err := os.Remove(probe); err != nil {
		return arrimport.PathNotWritable
	}
	return arrimport.PathOK
}

func (ArrImportDisk) Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
