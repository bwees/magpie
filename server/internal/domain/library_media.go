package domain

// FileKind is how an import treats a file of a download.
type FileKind string

const (
	FileVideo    FileKind = "VIDEO"
	FileSubtitle FileKind = "SUBTITLE"
	FileIgnored  FileKind = "IGNORED"
)

func (FileKind) Values() []FileKind { return []FileKind{FileVideo, FileSubtitle, FileIgnored} }
