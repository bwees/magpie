package domain

import (
	"time"
)

const (
	// UnavailableRetry is the wait before searching again after OpenSubtitles failed.
	UnavailableRetry = 15 * time.Minute
	// AuthPause stops OpenSubtitles calls after the login was rejected twice in a row.
	AuthPause = 6 * time.Hour
	// FrequentRetries is how long after import a missing track is retried on every sweep; later, daily.
	FrequentRetries = 7 * Day
	// QuotaPeriod is OpenSubtitles' quota day, used when it doesn't say when the quota resets.
	QuotaPeriod = Day

	SrtExt    = ".srt"
	ForcedTag = "forced"
	SdhTag    = "sdh"
	NameSep   = "."

	AuthProblem = "OpenSubtitles rejected the login. Check it under Settings → Connections."
)
