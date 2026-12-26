package services

import (
	"cmp"

	"magpie/internal/domain"
	"magpie/internal/events"
)

// rowTarget selects the pipeline rows an event changes. Exactly one way of selecting is set:
// a file, the rows downloading a download now, a download or search (falling back to the title's rows),
// or the title itself.
type rowTarget struct {
	Title domain.TitleID
	// Movie selects the movie's single row.
	Movie bool
	// Episodes selects these episodes' rows; empty selects every row of the title.
	Episodes    []domain.EpisodeID
	File        domain.MediaFileID
	Downloading domain.DownloadID
	Download    domain.DownloadID
	Search      domain.SearchID
}

// pipelineChange is one facet change. Create adds the target's missing rows first.
type pipelineChange struct {
	Target rowTarget
	Create bool
	Apply  func(*domain.PipelineFacets)
}

var pipelineChanges = map[string]func(domain.Message) []pipelineChange{}

// onPipeline registers how events of one type change pipeline facets.
func onPipeline[T domain.Message](fn func(T) []pipelineChange) {
	var zero T
	pipelineChanges[zero.Type()] = func(m domain.Message) []pipelineChange { return fn(m.(T)) }
}

func change(target rowTarget, apply func(*domain.PipelineFacets)) []pipelineChange {
	return []pipelineChange{{Target: target, Apply: apply}}
}

func setWanted(wanted bool) func(*domain.PipelineFacets) {
	return func(f *domain.PipelineFacets) { f.Wanted = wanted }
}

func setTranscode(state domain.PipelineStepState, reason string) func(*domain.PipelineFacets) {
	return func(f *domain.PipelineFacets) { f.Steps.Transcode = reached(state, f.At, reason) }
}

func init() {
	onPipeline(func(e events.TitleAdded) []pipelineChange {
		target := rowTarget{Title: e.Title, Movie: e.Kind == domain.MediaKindMovie, Episodes: e.Monitored}
		return []pipelineChange{{Target: target, Create: true, Apply: setWanted(true)}}
	})
	onPipeline(func(e events.MonitoringChanged) []pipelineChange {
		if e.Movie != nil {
			return []pipelineChange{{Target: rowTarget{Title: e.Title, Movie: true}, Create: *e.Movie, Apply: setWanted(*e.Movie)}}
		}
		var changes []pipelineChange
		if len(e.Added) > 0 {
			changes = append(changes, pipelineChange{Target: rowTarget{Title: e.Title, Episodes: e.Added}, Create: true, Apply: setWanted(true)})
		}
		if len(e.Removed) > 0 {
			changes = append(changes, pipelineChange{Target: rowTarget{Title: e.Title, Episodes: e.Removed}, Apply: setWanted(false)})
		}
		return changes
	})

	onPipeline(func(e events.EpisodesUnreleased) []pipelineChange {
		return change(rowTarget{Title: e.Title, Episodes: e.Episodes}, func(f *domain.PipelineFacets) {
			f.Search, f.Note = domain.SearchIdle, ""
		})
	})

	onPipeline(func(e events.SearchStarted) []pipelineChange {
		return change(rowTarget{Title: e.Title, Episodes: e.Episodes}, func(f *domain.PipelineFacets) {
			f.Search, f.Note = domain.SearchRunning, ""
		})
	})
	onPipeline(func(e events.SearchCompleted) []pipelineChange {
		return change(rowTarget{Title: e.Title, Search: e.Search}, func(f *domain.PipelineFacets) {
			switch e.Outcome {
			case events.OutcomeNothingAccepted:
				f.Search, f.Note = domain.SearchNothingAccepted, domain.DetailNoAcceptedRelease
			case events.OutcomeNoReleases:
				f.Search, f.Note = domain.SearchIdle, domain.DetailNoReleases
			case events.OutcomePendingDelay:
				f.Search, f.Note = domain.SearchIdle, domain.DetailWaitingForBetterRelease
			default:
				f.Search, f.Note = domain.SearchIdle, ""
			}
		})
	})
	onPipeline(func(e events.ReleaseRejected) []pipelineChange {
		note := RejectedNote(e.Reason)
		changes := change(rowTarget{Title: e.Title}, func(f *domain.PipelineFacets) {
			if f.Search == domain.SearchRunning || f.Download == domain.DownloadActive {
				f.Note = note
			}
		})
		if e.Download == nil {
			return changes
		}
		return append(changes, pipelineChange{Target: rowTarget{Downloading: *e.Download}, Apply: func(f *domain.PipelineFacets) {
			f.Download, f.Note = domain.DownloadIdle, note
			f.Steps.Download = withRelease(reached(domain.StepFailed, f.At, note), f.Steps.Download.Release)
		}})
	})
	onPipeline(func(e events.ReleaseGrabbed) []pipelineChange {
		return change(rowTarget{Title: e.Title, Episodes: e.Episodes}, func(f *domain.PipelineFacets) {
			f.Download, f.DownloadID, f.Note = domain.DownloadActive, e.Download, ""
			f.Steps = domain.StepRecords{Download: withRelease(reached(domain.StepRunning, f.At, ""), e.Release)}
		})
	})
	onPipeline(func(e events.DownloadFailed) []pipelineChange {
		return change(rowTarget{Downloading: e.Download}, func(f *domain.PipelineFacets) {
			f.Download, f.Note = domain.DownloadFailed, e.Reason
			f.Steps.Download = withRelease(reached(domain.StepFailed, f.At, e.Reason), f.Steps.Download.Release)
		})
	})
	onPipeline(func(e events.DownloadRemoved) []pipelineChange {
		return change(rowTarget{Downloading: e.Download}, func(f *domain.PipelineFacets) {
			f.Download = domain.DownloadIdle
			if f.Steps.Download.State == domain.StepRunning {
				f.Steps.Download = domain.StepRecord{}
			}
		})
	})
	onPipeline(func(e events.DownloadCompleted) []pipelineChange {
		return change(rowTarget{Title: e.Title, Episodes: e.Episodes}, func(f *domain.PipelineFacets) {
			f.Download, f.Note = domain.DownloadDone, ""
			release := cmp.Or(e.ReleaseName, f.Steps.Download.Release)
			f.Steps.Download = withRelease(reached(domain.StepDone, f.At, ""), release)
			f.Steps.Import = withRelease(reached(domain.StepRunning, f.At, ""), release)
		})
	})

	onPipeline(func(e events.FileImported) []pipelineChange {
		return change(rowTarget{Title: e.Title, Episodes: subtitleEpisodeIDs(e.Episodes)}, func(f *domain.PipelineFacets) {
			f.File, f.MediaFile, f.Jellyfin = domain.FilePresent, e.MediaFile, false
			f.Download, f.Note = domain.DownloadIdle, ""
			f.Subs = &domain.SubsChip{State: domain.SubsPending, Satisfied: []domain.Language{}, Missing: []domain.Language{}}
			release := cmp.Or(e.ReleaseName, f.Steps.Download.Release)
			if skipped, ok := skippedDownload(e.Origin); ok {
				f.Steps.Download = skipped
			} else if f.Steps.Download.State != domain.StepDone {
				f.Steps.Download = withRelease(reached(domain.StepDone, f.At, ""), release)
			}
			f.Steps.Import = withRelease(reached(domain.StepDone, f.At, ""), release)
			f.Steps.Subtitles = reached(domain.StepRunning, f.At, "")
			f.Steps.Transcode = domain.StepRecord{}
		})
	})
	onPipeline(func(e events.ImportFailed) []pipelineChange {
		return change(rowTarget{Download: e.Download}, func(f *domain.PipelineFacets) {
			f.Download, f.Note = domain.DownloadFailed, e.Reason
			f.Steps.Import = withRelease(reached(domain.StepFailed, f.At, e.Reason), f.Steps.Download.Release)
		})
	})
	onPipeline(func(e events.ItemAvailable) []pipelineChange {
		return change(rowTarget{Title: e.Title, Episodes: e.Episodes}, func(f *domain.PipelineFacets) { f.Jellyfin = true })
	})
	onPipeline(func(e events.FileTranscoded) []pipelineChange {
		return change(rowTarget{File: e.MediaFile}, setTranscode(domain.StepDone, ""))
	})
	onPipeline(func(e events.FileDeleted) []pipelineChange {
		if e.Reason == events.DeleteUpgraded {
			return nil
		}
		return change(rowTarget{File: e.MediaFile}, func(f *domain.PipelineFacets) {
			f.File, f.MediaFile, f.Jellyfin = domain.FileNone, "", false
			f.Subs = nil
			f.Steps = domain.StepRecords{}
		})
	})

	onPipeline(func(e events.CoverageSettled) []pipelineChange {
		return change(rowTarget{File: e.MediaFile}, func(f *domain.PipelineFacets) {
			f.Subs = &domain.SubsChip{State: domain.SubsSettled, Satisfied: activityNonNil(e.Satisfied), Missing: activityNonNil(e.Missing)}
			f.Steps.Subtitles = subtitlesSettled(f.At, e.Missing)
		})
	})

	onPipeline(func(e events.JobQueued) []pipelineChange {
		if e.Kind != domain.JobKindTranscode {
			return nil
		}
		return change(rowTarget{File: e.MediaFile}, setTranscode(domain.StepQueued, ""))
	})
	onPipeline(func(e events.JobStarted) []pipelineChange {
		if e.Kind != domain.JobKindTranscode {
			return nil
		}
		return change(rowTarget{File: e.MediaFile}, func(f *domain.PipelineFacets) {
			f.Steps.Transcode = reached(domain.StepRunning, f.At, "")
			f.Steps.Transcode.Job, f.Steps.Transcode.Agent = &e.Job, &e.Agent
		})
	})
	onPipeline(func(e events.TranscodeSkipped) []pipelineChange {
		return change(rowTarget{File: e.MediaFile}, setTranscode(domain.StepSkipped, skipDetail(e)))
	})
	onPipeline(func(e events.JobFailed) []pipelineChange {
		switch {
		case e.Kind != domain.JobKindTranscode:
			return nil
		case !e.Final:
			return change(rowTarget{File: e.MediaFile}, setTranscode(domain.StepQueued, e.Reason))
		}
		return change(rowTarget{File: e.MediaFile}, setTranscode(domain.StepFailed, e.Reason))
	})
	onPipeline(func(e events.JobCancelled) []pipelineChange {
		return change(rowTarget{File: e.MediaFile}, func(f *domain.PipelineFacets) { f.Steps.Transcode = domain.StepRecord{} })
	})
}

// withRelease names the release a step worked on.
func withRelease(step domain.StepRecord, release string) domain.StepRecord {
	step.Release = release
	return step
}

func activityNonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
