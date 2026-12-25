package disk

import (
	"os"

	"magpie/internal/clients"
)

// FileStat implements Transcode's FileStat port on the server's own disks.
type FileStat struct{}

var _ clients.FileStat = FileStat{}

func NewFileStat() FileStat { return FileStat{} }

func (FileStat) Stat(path string) (clients.TranscodeFileInfo, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return clients.TranscodeFileInfo{}, err
	}
	info := infoOf(path, fi)
	return clients.TranscodeFileInfo{Size: info.Size, ModTime: info.ModTime, Inode: info.Inode, Device: info.Device}, nil
}
