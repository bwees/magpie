package disk

import (
	"syscall"

	"magpie/internal/clients"
)

var _ clients.DiskSpace = FileSystem{}

// Usage counts only the blocks an unprivileged process can use as free, like df.
func (FileSystem) Usage(path string) (clients.DiskUsage, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return clients.DiskUsage{}, err
	}
	block := uint64(st.Bsize) //nolint:gosec // block sizes are small positive numbers
	return clients.DiskUsage{
		Total: int64(st.Blocks * block), //nolint:gosec // no filesystem is 8 EiB
		Free:  int64(st.Bavail * block), //nolint:gosec // no filesystem is 8 EiB
	}, nil
}
