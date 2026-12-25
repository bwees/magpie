package services

import "testing"

func TestOnlyPathsStrictlyInsideTheSavePathAreAccepted(t *testing.T) {
	const savePath = "/downloads"
	for path, inside := range map[string]bool{
		savePath + "/movie":     true,
		savePath + "/Movie.mkv": true,
		savePath:                false,
		savePath + "/":          false,
		savePath + "/movie/..":  false,
		savePath + "/../movies": false,
		savePath + "-old/movie": false,
		"/":                     false,
		"downloads/movie":       false,
		"":                      false,
	} {
		if got := insideSavePath(savePath, path); got != inside {
			t.Errorf("insideSavePath(%q) = %v, want %v", path, got, inside)
		}
	}
}
