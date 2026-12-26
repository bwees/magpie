package domain

// FileScore is Acquisition's own view of one library file: what it was scored from, its CF score under the
// title's profile, and whether that meets the cutoff.
type FileScore struct {
	File     MediaFileID
	Title    TitleID
	Episodes []EpisodeID
	Quality  Quality
	// ReleaseName and Path are what the score is computed from: the release name, else the file's path.
	ReleaseName string
	Path        string
	SizeBytes   int64
	CFScore     int
	// Profile is the title's profile at the last evaluation.
	Profile    ProfileID
	CutoffMet  bool
	Transcoded bool
	Origin     Origin
}
