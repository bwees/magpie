package clients

import (
	"fmt"
	"time"
)

// FileStat is used for staging and source checks. Transcode has no third-party adapters; its only
// external party is the agent, through the protocol in api/agentproto.
type FileStat interface {
	// Stat returns size, mtime and inode for an absolute path; ETag is derived from them.
	// A missing path returns an error matching fs.ErrNotExist.
	Stat(path string) (TranscodeFileInfo, error)
}

type TranscodeFileInfo struct {
	Size    int64
	ModTime time.Time
	Inode   uint64
	Device  uint64
}

// ETag is the strong HTTP entity tag of the file: it changes whenever the file is replaced or written.
func (i TranscodeFileInfo) ETag() string {
	return fmt.Sprintf(`"%d-%d-%d"`, i.Inode, i.Size, i.ModTime.UnixNano())
}
