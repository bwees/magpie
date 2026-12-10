// Package buildinfo holds the release version and build date. The release build sets them with -ldflags -X.
package buildinfo

// DevVersion is the version of a build that the release pipeline did not make.
const DevVersion = "dev"

var (
	Version = DevVersion
	// BuildDate is an RFC 3339 time, or empty when the build did not set it.
	BuildDate = ""
)
