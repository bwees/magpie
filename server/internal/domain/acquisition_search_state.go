package domain

import (
	"cmp"
)

// ReleaseGUID identifies a release within one indexer's answers.
func ReleaseGUID(item TorznabItem) string {
	return cmp.Or(item.GUID, item.DownloadURL, item.MagnetURI, item.Title)
}
