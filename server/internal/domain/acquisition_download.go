package domain

// TrackedDownload is a stored Download plus what Acquisition needs to manage it in qBittorrent.
type TrackedDownload struct {
	Download
	IndexerID int
	// QbitHash is the torrent's ID in qBittorrent.
	QbitHash  string
	Release   ReleaseID
	SizeBytes int64
	Trigger   SearchTrigger
	Override  bool
	// Failure says why the download was dropped.
	Failure string
}

// GrabStatus is where a grab stands when the grab request answers.
type GrabStatus string

const (
	// GrabChecking: a magnet waits for its file list before any content downloads.
	GrabChecking    GrabStatus = "CHECKING"
	GrabDownloading GrabStatus = "DOWNLOADING"
	// GrabRejected: the release held a Blocked file; Next is the release grabbed instead, if any.
	GrabRejected GrabStatus = "REJECTED"
)

func (GrabStatus) Values() []GrabStatus {
	return []GrabStatus{GrabChecking, GrabDownloading, GrabRejected}
}
