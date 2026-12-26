package domain

import (
	"time"
)

type SearchFacet string

const (
	SearchIdle            SearchFacet = ""
	SearchRunning         SearchFacet = "RUNNING"
	SearchNothingAccepted SearchFacet = "NOTHING_ACCEPTED"
)

type DownloadFacet string

const (
	DownloadIdle   DownloadFacet = ""
	DownloadActive DownloadFacet = "ACTIVE"
	DownloadFailed DownloadFacet = "FAILED"
	DownloadDone   DownloadFacet = "DONE"
)

type FileFacet string

const (
	FileNone    FileFacet = "NONE"
	FilePresent FileFacet = "PRESENT"
)

const (
	DetailUpgrade                 = "Upgrade"
	DetailWaitingForJellyfin      = "Waiting for Jellyfin"
	DetailNoAcceptedRelease       = "No accepted release"
	DetailNoReleases              = "No releases found"
	DetailWaitingForBetterRelease = "Waiting for a better release"
)

const ActivityPercent = 100

// PipelineFacets are what the pipeline knows about one movie or episode. The stage and chips derive from them.
type PipelineFacets struct {
	Wanted   bool
	Search   SearchFacet
	Download DownloadFacet
	// DownloadID is the grab in progress while Download is ACTIVE.
	DownloadID DownloadID
	File       FileFacet
	MediaFile  MediaFileID
	Jellyfin   bool
	// Note is the latest event's own detail, such as a rejection or failure reason.
	Note  string
	Subs  *SubsChip
	Steps StepRecords
	// At is when the event being applied occurred. It is not stored.
	At time.Time
}

type stageOf struct {
	Stage  PipelineStage
	Failed bool
	Detail string
}

// Derive applies the stage rules top to bottom; the first match wins.
func Derive(f PipelineFacets) stageOf {
	switch {
	case f.Download == DownloadActive:
		if f.File == FilePresent {
			return stageOf{Stage: StageDownloading, Detail: DetailUpgrade}
		}
		return stageOf{Stage: StageDownloading, Detail: f.Note}
	case f.File == FileNone && f.Download == DownloadDone:
		return stageOf{Stage: StageImporting, Detail: f.Note}
	case f.File == FileNone && !f.Wanted:
		return stageOf{Stage: StageRequested}
	case f.File == FileNone && f.Download == DownloadFailed:
		return stageOf{Stage: StageDownloading, Failed: true, Detail: f.Note}
	case f.File == FileNone && f.Search == SearchRunning:
		return stageOf{Stage: StageSearching, Detail: f.Note}
	case f.File == FileNone && f.Search == SearchNothingAccepted:
		return stageOf{Stage: StageSearching, Failed: true, Detail: f.Note}
	case f.File == FileNone:
		return stageOf{Stage: StageRequested, Detail: f.Note}
	case !f.Jellyfin:
		return stageOf{Stage: StageImporting, Detail: DetailWaitingForJellyfin}
	default:
		return stageOf{Stage: StageAvailable}
	}
}
