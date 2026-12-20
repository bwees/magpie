package jellyfin

import (
	"os"
	"path/filepath"
	"testing"

	"magpie/internal/domain"
)

const radarrNFO = `<?xml version="1.0" encoding="utf-8" standalone="yes"?>
<movie>
  <title>Dune</title>
  <tag>space opera</tag>
  <tag>magpie-user-old</tag>
</movie>
`

func readNFO(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestWriteNFOTagsCreatesAMinimalNFO(t *testing.T) {
	path := filepath.Join(t.TempDir(), movieNFO)

	if err := writeNFOTags(path, "movie", []string{"magpie-user-a", "magpie-user-b"}); err != nil {
		t.Fatal(err)
	}

	want := `<?xml version="1.0" encoding="UTF-8"?>
<movie>
  <tag>magpie-user-a</tag>
  <tag>magpie-user-b</tag>
</movie>
`
	if got := readNFO(t, path); got != want {
		t.Errorf("nfo =\n%s\nwant\n%s", got, want)
	}
}

func TestWriteNFOTagsReplacesOnlyTheOwnerTags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Dune (2021).nfo")
	if err := os.WriteFile(path, []byte(radarrNFO), nfoMode); err != nil {
		t.Fatal(err)
	}

	if err := writeNFOTags(path, "movie", []string{"magpie-user-new"}); err != nil {
		t.Fatal(err)
	}

	want := `<?xml version="1.0" encoding="utf-8" standalone="yes"?>
<movie>
  <title>Dune</title>
  <tag>space opera</tag>
  <tag>magpie-user-new</tag>
</movie>
`
	if got := readNFO(t, path); got != want {
		t.Errorf("nfo =\n%s\nwant\n%s", got, want)
	}
}

func TestWriteNFOTagsWithoutTagsRemovesThemAndCreatesNothing(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, seriesNFO)
	if err := os.WriteFile(existing, []byte("<tvshow>\n  <tag>magpie-user-a</tag>\n</tvshow>\n"), nfoMode); err != nil {
		t.Fatal(err)
	}

	if err := writeNFOTags(existing, "tvshow", nil); err != nil {
		t.Fatal(err)
	}
	if err := writeNFOTags(filepath.Join(dir, movieNFO), "movie", nil); err != nil {
		t.Fatal(err)
	}

	if got := readNFO(t, existing); got != "<tvshow>\n</tvshow>\n" {
		t.Errorf("nfo = %q, want the tag gone", got)
	}
	if _, err := os.Stat(filepath.Join(dir, movieNFO)); !os.IsNotExist(err) {
		t.Errorf("an NFO without tags was created: %v", err)
	}
}

func TestNFOPathPrefersAMovieNFONamedAfterItsFile(t *testing.T) {
	dir := t.TempDir()
	movie := titleItem{Type: itemTypes[domain.MediaKindMovie], Path: filepath.Join(dir, "Dune (2021).mkv")}

	if got := nfoPath(movie); got != filepath.Join(dir, movieNFO) {
		t.Errorf("nfo path = %s, want movie.nfo", got)
	}
	own := filepath.Join(dir, "Dune (2021).nfo")
	if err := os.WriteFile(own, []byte(radarrNFO), nfoMode); err != nil {
		t.Fatal(err)
	}
	if got := nfoPath(movie); got != own {
		t.Errorf("nfo path = %s, want the file's own NFO", got)
	}
	if got := nfoPath(titleItem{Type: itemTypes[domain.MediaKindSeries], Path: dir}); got != filepath.Join(dir, seriesNFO) {
		t.Errorf("series nfo path = %s", got)
	}
}
