package jellyfin

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"magpie/internal/domain"
)

// A new file gets its owner tags in an NFO before Jellyfin first scans it, so Jellyfin creates the item with
// the tags. The NFO keeps the other content and tags it already has.

const (
	movieNFO      = "movie.nfo"
	seriesNFO     = "tvshow.nfo"
	nfoExt        = ".nfo"
	nfoMode       = 0o644
	nfoTempSuffix = ".magpie-tmp"
	nfoTagLine    = "  <tag>%s</tag>\n"
	newline       = "\n"
)

// nfoRoots are the root elements of the NFO of each Jellyfin item type.
var nfoRoots = map[string]string{itemTypes[domain.MediaKindMovie]: "movie", itemTypes[domain.MediaKindSeries]: "tvshow"}

// ownerTagElement matches one owner tag element with the line break and indent before it.
var ownerTagElement = regexp.MustCompile(`(?i)\n?[ \t]*<tag>` + ownerTagPrefix + `[^<]*</tag>`)

// nfoPath is the NFO Jellyfin reads for the item: tvshow.nfo in a series' folder; for a movie, an NFO named
// after its file when one exists, else movie.nfo next to it.
func nfoPath(item titleItem) string {
	if item.Type == itemTypes[domain.MediaKindSeries] {
		return filepath.Join(item.Path, seriesNFO)
	}
	own := strings.TrimSuffix(item.Path, filepath.Ext(item.Path)) + nfoExt
	if _, err := os.Stat(own); err == nil {
		return own
	}
	return filepath.Join(filepath.Dir(item.Path), movieNFO)
}

// writeNFOTags puts exactly tags as the owner tags of the NFO at path and keeps the rest of the file. It
// writes nothing when the file already has them, and creates no file for no tags.
func writeNFOTags(path, root string, tags []string) error {
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist) && len(tags) == 0:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		raw = []byte(xml.Header + "<" + root + ">" + newline + "</" + root + ">" + newline)
	case err != nil:
		return err
	}
	text := ownerTagElement.ReplaceAllString(string(raw), "")
	closing := strings.LastIndex(text, "</"+root+">")
	if closing < 0 {
		return fmt.Errorf("jellyfin: %s has no </%s>", path, root)
	}
	var updated strings.Builder
	updated.WriteString(text[:closing])
	if len(tags) > 0 && !strings.HasSuffix(text[:closing], newline) {
		updated.WriteString(newline)
	}
	for _, tag := range tags {
		fmt.Fprintf(&updated, nfoTagLine, tag)
	}
	updated.WriteString(text[closing:])
	if updated.String() == string(raw) {
		return nil
	}
	temp := path + nfoTempSuffix
	if err := os.WriteFile(temp, []byte(updated.String()), nfoMode); err != nil {
		return err
	}
	return os.Rename(temp, path)
}
