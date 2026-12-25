package services

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"magpie/internal/domain"
	"magpie/internal/events"
)

// subject is what an event is about. Events that carry only a media file, download or search ID
// are resolved to their title through activity_refs.
type subject struct {
	Title     *domain.TitleID
	Episodes  []domain.EpisodeID
	MediaFile *domain.MediaFileID
	Download  *domain.DownloadID
	Search    *domain.SearchID
}

// description is how one event reads on a timeline and in the history.
type description struct {
	subject
	// Topic groups events about no title, e.g. one agent or one service; TopicName names it.
	Topic, TopicName string
	Severity         domain.Severity
	Text             string
	Detail           string
}

const (
	languageSeparator = ", "
	missingSeparator  = " · "
	wordSeparator     = " "
	enumSeparator     = "_"
)

var Describers = map[string]func(domain.Message) description{}

// on registers how events of one type are described.
func on[T domain.Message](fn func(T) description) {
	var zero T
	Describers[zero.Type()] = func(m domain.Message) description { return fn(m.(T)) }
}

// Describe renders m. An event without a describer keeps its raw type as text.
func Describe(m domain.Message) description {
	d := description{Text: m.Type()}
	if render, ok := Describers[m.Type()]; ok {
		d = render(m)
	}
	if d.Severity == "" {
		d.Severity = domain.SeverityInfo
	}
	return d
}

func titled(title domain.TitleID, episodes ...domain.EpisodeID) subject {
	return subject{Title: &title, Episodes: episodes}
}

func ofFile(file domain.MediaFileID) subject {
	return subject{MediaFile: &file}
}

// humanize turns an UPPER_SNAKE enum value into lower-case words.
func humanize[T ~string](value T) string {
	return strings.ToLower(strings.ReplaceAll(string(value), enumSeparator, wordSeparator))
}

func capitalize(s string) string {
	first, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(first)) + s[size:]
}

func languages(langs []domain.Language) string {
	words := make([]string, 0, len(langs))
	for _, lang := range langs {
		words = append(words, string(lang))
	}
	return strings.Join(words, languageSeparator)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

var originText = map[domain.Origin]string{
	domain.OriginRequest:     "Added from a request",
	domain.OriginManual:      "Added",
	domain.OriginLibraryScan: "Found in a library scan",
	domain.OriginMigration:   "Imported from Sonarr/Radarr",
}

var triggerText = map[domain.SearchTrigger]string{
	domain.TriggerRSS:         "RSS",
	domain.TriggerAuto:        "Automatic",
	domain.TriggerUserAuto:    "Search button",
	domain.TriggerInteractive: "Interactive",
	domain.TriggerRegrab:      "Re-grab",
}

var issueActionText = map[string]string{
	events.IssueActionRegrab:         "Blocklist & re-grab requested",
	events.IssueActionRerunSubtitles: "Subtitle re-run requested",
}

var serviceText = map[domain.ExternalService]string{
	domain.ServiceTMDB:          "TMDB",
	domain.ServiceQBittorrent:   "qBittorrent",
	domain.ServiceProwlarr:      "Prowlarr",
	domain.ServiceJellyfin:      "Jellyfin",
	domain.ServiceOpenSubtitles: "OpenSubtitles",
}

func serviceName(s domain.ExternalService) string {
	if name, ok := serviceText[s]; ok {
		return name
	}
	return string(s)
}

var jobKindText = map[domain.JobKind]string{
	domain.JobKindTranscode: "Transcode",
	domain.JobKindWhisper:   "Whisper",
}

func init() {
	on(func(e events.UserCreated) description {
		return description{Text: "User created", Detail: humanize(e.Source)}
	})
	on(func(e events.ServiceHealthChanged) description {
		if e.Healthy {
			return description{Topic: serviceTopic(e.Service), TopicName: serviceName(e.Service), Text: "Reachable again"}
		}
		return description{Topic: serviceTopic(e.Service), TopicName: serviceName(e.Service), Severity: domain.SeverityError, Text: "Unreachable", Detail: e.Error}
	})

	on(func(e events.TitleAdded) description {
		return description{subject: titled(e.Title, e.Monitored...), Text: originText[e.Origin]}
	})
	on(func(e events.TitleAddFailed) description {
		return description{Severity: domain.SeverityError, Text: fmt.Sprintf("Couldn't add TMDB %d", e.Tmdb), Detail: humanize(e.Reason)}
	})
	on(func(e events.MonitoringChanged) description {
		d := description{subject: titled(e.Title, append(e.Added, e.Removed...)...)}
		switch {
		case e.Movie != nil && *e.Movie:
			d.Text = "Monitored"
		case e.Movie != nil:
			d.Text = "Unmonitored"
		case len(e.Added) > 0:
			d.Text = "Monitoring " + plural(len(e.Added), "more episode", "more episodes")
		default:
			d.Text = "Stopped monitoring " + plural(len(e.Removed), "episode", "episodes")
		}
		return d
	})
	on(func(e events.ProfileChanged) description {
		return description{subject: titled(e.Title), Text: "Quality profile changed"}
	})
	on(func(e events.ScanFolderMatched) description {
		return description{subject: titled(e.Title), Text: "Matched a library folder", Detail: e.Folder}
	})
	on(func(e events.LanguagesChanged) description {
		if e.Title == nil {
			return description{Text: "Wanted languages changed"}
		}
		langs := make([]domain.Language, 0, len(e.Languages))
		for _, l := range e.Languages {
			langs = append(langs, l.Language)
		}
		return description{subject: titled(*e.Title), Text: "Wanted languages changed", Detail: languages(langs)}
	})
	on(func(e events.EpisodesAnnounced) description {
		ids := make([]domain.EpisodeID, 0, len(e.Episodes))
		for _, ref := range e.Episodes {
			ids = append(ids, ref.Episode)
		}
		return description{subject: titled(e.Title, ids...), Text: plural(len(ids), "new episode announced", "new episodes announced")}
	})
	on(func(e events.WantedReleased) description {
		if len(e.Episodes) == 0 {
			return description{subject: titled(e.Title), Text: "Released"}
		}
		return description{subject: titled(e.Title, e.Episodes...), Text: plural(len(e.Episodes), "episode released", "episodes released")}
	})
	on(func(e events.EpisodesUnreleased) description {
		return description{subject: titled(e.Title, e.Episodes...), Text: plural(len(e.Episodes), "episode's air date moved later", "episodes' air dates moved later")}
	})
	on(func(e events.EpisodeGroupChanged) description {
		return description{subject: titled(e.Title), Text: "Episode order changed"}
	})
	on(func(e events.TitleRemoved) description {
		return description{subject: titled(e.Title), Text: "Removed"}
	})

	on(func(e events.RequestCreated) description {
		return description{Topic: requestTopic(e.Request), Text: "New " + humanize(e.Kind) + " request"}
	})
	on(func(e events.RequestApproved) description {
		return description{Topic: requestTopic(e.Request), Text: "Request approved"}
	})
	on(func(e events.RequestDeclined) description {
		return description{Topic: requestTopic(e.Request), Text: "Request declined", Detail: e.Reason}
	})
	on(func(e events.RequestCancelled) description {
		return description{Topic: requestTopic(e.Request), Text: "Request cancelled"}
	})
	on(func(e events.RequestAvailable) description {
		return description{subject: titled(e.Title), Text: "Request available"}
	})
	on(func(e events.LastOwnerRemoved) description {
		return description{subject: titled(e.Title), Text: "Removed from its last library"}
	})
	on(func(e events.IssueReported) description {
		d := description{subject: titled(e.Title), Text: capitalize(humanize(e.Kind) + " issue reported")}
		if e.Episode != nil {
			d.Episodes = []domain.EpisodeID{*e.Episode}
		}
		return d
	})
	on(func(events.IssueCommented) description {
		return description{Text: "Issue comment"}
	})
	on(func(e events.IssueActionRequested) description {
		d := description{subject: titled(e.Title), Text: issueActionText[e.Action]}
		if e.Episode != nil {
			d.Episodes = []domain.EpisodeID{*e.Episode}
		}
		return d
	})
	on(func(events.IssueResolved) description {
		return description{Text: "Issue resolved"}
	})

	on(func(e events.SearchStarted) description {
		d := description{subject: titled(e.Title, e.Episodes...), Text: "Search started", Detail: triggerText[e.Trigger]}
		d.Search = &e.Search
		return d
	})
	on(func(e events.SearchCompleted) description {
		d := description{subject: titled(e.Title), Detail: fmt.Sprintf("%d of %d releases accepted", e.Accepted, e.Total)}
		d.Search = &e.Search
		switch e.Outcome {
		case events.OutcomeNothingAccepted:
			d.Severity = domain.SeverityWarn
			d.Text = domain.DetailNoAcceptedRelease
		case events.OutcomeNoReleases:
			d.Text = domain.DetailNoReleases
		case events.OutcomePendingDelay:
			d.Text = domain.DetailWaitingForBetterRelease
		default:
			d.Text = "Search finished"
		}
		return d
	})
	on(func(e events.ReleaseGrabbed) description {
		d := description{subject: titled(e.Title, e.Episodes...), Text: "Grabbed from " + e.Indexer, Detail: e.Release}
		if e.Quality.Name != "" {
			d.Text = "Grabbed " + e.Quality.Name + " from " + e.Indexer
		}
		d.Download = &e.Download
		return d
	})
	on(func(e events.ReleaseRejected) description {
		detail := e.Release
		if e.BlockedFile != nil {
			detail += "\n" + *e.BlockedFile
		}
		return description{subject: titled(e.Title), Severity: domain.SeverityWarn, Text: RejectedNote(e.Reason), Detail: detail}
	})
	on(func(e events.DownloadCompleted) description {
		d := description{subject: titled(e.Title, e.Episodes...), Text: "Download finished", Detail: e.ReleaseName}
		d.Download = &e.Download
		return d
	})
	on(func(e events.DownloadFailed) description {
		d := description{subject: titled(e.Title), Severity: domain.SeverityWarn, Text: "Download failed, looking for another release", Detail: e.Reason}
		d.Download = &e.Download
		return d
	})
	on(func(e events.CutoffMet) description {
		return description{subject: titled(e.Title, e.Episodes...), Text: "Cutoff met", Detail: e.Quality.Name}
	})
	on(func(events.ProfileDeleted) description {
		return description{Text: "Quality profile deleted", Detail: "Its titles moved to the default profile"}
	})

	on(func(e events.FileImported) description {
		d := description{subject: titled(e.Title, subtitleEpisodeIDs(e.Episodes)...), Text: "Imported", Detail: e.ReleaseName}
		if e.Replaces != nil {
			d.Text = "Upgraded"
		}
		if e.Quality.Name != "" {
			d.Text += " " + e.Quality.Name
		}
		if d.Detail == "" {
			d.Detail = e.Path
		}
		d.MediaFile = &e.MediaFile
		return d
	})
	on(func(e events.ImportFailed) description {
		return description{subject: subject{Download: &e.Download}, Severity: domain.SeverityError, Text: "Import failed", Detail: e.Reason}
	})
	on(func(e events.ImportRemoved) description {
		return description{subject: titled(e.Title), Text: "Import removed and blocklisted", Detail: e.ReleaseName}
	})
	on(func(e events.FileTranscoded) description {
		d := description{subject: ofFile(e.MediaFile), Text: "Transcoded"}
		if saved := savedPercentOf(e.OldSize, e.NewSize); saved != nil {
			d.Text = fmt.Sprintf("Transcoded, saved %d%%", *saved)
		}
		return d
	})
	on(func(e events.TranscodeSwapRejected) description {
		return description{subject: ofFile(e.MediaFile), Severity: domain.SeverityWarn, Text: "Transcode discarded", Detail: cmp.Or(e.Detail, humanize(e.Reason))}
	})
	on(func(e events.FileDeleted) description {
		d := description{subject: titled(e.Title, subtitleEpisodeIDs(e.Episodes)...), Text: "File deleted", Detail: e.Path}
		switch e.Reason {
		case events.DeleteUpgraded:
			d.Text = "Old file replaced"
		case events.DeleteRootFolderRemoved:
			d.Text = "File no longer tracked"
		}
		return d
	})
	on(func(e events.FileRenamed) description {
		return description{subject: titled(e.Title, subtitleEpisodeIDs(e.Episodes)...), Text: "Renamed to " + filepath.Base(e.NewPath), Detail: e.OldPath}
	})
	on(func(e events.ItemAvailable) description {
		return description{subject: titled(e.Title, e.Episodes...), Text: "Available"}
	})
	on(func(e events.FolderFound) description {
		return description{Text: "Found a library folder", Detail: e.Path}
	})

	on(func(e events.SubtitleAdded) description {
		return description{subject: ofFile(e.MediaFile), Text: "Subtitle added: " + string(e.Language), Detail: humanize(e.Source)}
	})
	on(func(e events.SubtitleMissing) description {
		return description{subject: ofFile(e.MediaFile), Text: "No subtitle found: " + string(e.Language), Detail: humanize(e.Reason)}
	})
	on(func(e events.CoverageSettled) description {
		d := description{subject: titled(e.Title), Text: "Subtitles settled", Detail: subsSummary(e.Satisfied, e.Missing)}
		d.MediaFile = &e.MediaFile
		return d
	})

	on(func(e events.JobQueued) description {
		d := description{subject: titled(e.Title), Text: jobKindText[e.Kind] + " queued"}
		d.MediaFile = &e.MediaFile
		return d
	})
	on(func(e events.JobStarted) description {
		return description{subject: ofFile(e.MediaFile), Text: jobKindText[e.Kind] + " started", Detail: fmt.Sprintf("Attempt %d", e.Attempt)}
	})
	on(func(e events.TranscodeVerified) description {
		return description{subject: ofFile(e.MediaFile), Text: "Transcode verified"}
	})
	on(func(e events.TranscodeSkipped) description {
		return description{subject: ofFile(e.MediaFile), Text: "Original kept", Detail: skipDetail(e)}
	})
	on(func(e events.JobFailed) description {
		d := description{subject: ofFile(e.MediaFile), Severity: domain.SeverityWarn, Text: jobKindText[e.Kind] + " failed, retrying", Detail: e.Reason}
		if e.Final {
			d.Severity = domain.SeverityError
			d.Text = jobKindText[e.Kind] + " failed"
		}
		return d
	})
	on(func(e events.JobCancelled) description {
		return description{subject: ofFile(e.MediaFile), Text: "Transcode cancelled", Detail: e.Reason}
	})
	on(func(e events.WhisperCompleted) description {
		return description{subject: ofFile(e.MediaFile), Text: "Whisper subtitle ready: " + string(e.Language)}
	})
	on(func(e events.AgentOnline) description {
		return description{Topic: agentTopic(e.Agent), TopicName: e.Hostname, Text: "Agent online"}
	})
	on(func(e events.AgentOffline) description {
		return description{Topic: agentTopic(e.Agent), Severity: domain.SeverityWarn, Text: "Agent offline"}
	})
	on(func(e events.DownloadRemoved) description {
		d := description{subject: titled(e.Title), Text: "Download removed from qBittorrent"}
		d.Download = &e.Download
		return d
	})
}

// Topic prefixes group the history of one agent, service or request.
const (
	topicAgent   = "AGENT:"
	topicService = "SERVICE:"
	topicRequest = "REQUEST:"
)

func agentTopic(agent domain.AgentID) string { return topicAgent + string(agent) }

func serviceTopic(service domain.ExternalService) string { return topicService + string(service) }

func requestTopic(request domain.RequestID) string { return topicRequest + string(request) }

func RejectedNote(reason domain.RejectionReason) string {
	return "Rejected: " + humanize(reason)
}

func skipDetail(e events.TranscodeSkipped) string {
	if e.Detail != "" {
		return e.Detail
	}
	return humanize(e.Reason)
}

func subsSummary(satisfied, missing []domain.Language) string {
	summary := languages(satisfied)
	if len(missing) > 0 {
		if summary != "" {
			summary += missingSeparator
		}
		summary += languages(missing) + " missing"
	}
	return summary
}
