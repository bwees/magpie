package domain

// LinkMode is how imports reach a root folder from qBittorrent's download folder.
type LinkMode string

func (LinkMode) Values() []LinkMode { return []LinkMode{LinkHardlink, LinkCopy, LinkUnknown} }

const (
	// LinkHardlink: both are on one filesystem, so seeding imports cost no space.
	LinkHardlink LinkMode = "HARDLINK"
	// LinkCopy: different filesystems, so seeding imports are copied.
	LinkCopy LinkMode = "COPY"
	// LinkUnknown: the download folder isn't known or isn't visible to Magpie.
	LinkUnknown LinkMode = "UNKNOWN"
)
