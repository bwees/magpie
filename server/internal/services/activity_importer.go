package services

import (
	"context"
	"errors"

	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset/apperr"
)

const migratedSuffix = " (Sonarr/Radarr)"

// importedKinds is how each kind of history row reads: the event type it stands for, its severity and text.
var importedKinds = map[domain.ImportKind]struct {
	eventType string
	severity  domain.Severity
	text      string
}{
	domain.ImportGrabbed:        {eventType: events.TypeReleaseGrabbed, severity: domain.SeverityInfo, text: "Grabbed"},
	domain.ImportImported:       {eventType: events.TypeFileImported, severity: domain.SeverityInfo, text: "Imported"},
	domain.ImportDownloadFailed: {eventType: events.TypeDownloadFailed, severity: domain.SeverityError, text: "Download failed"},
	domain.ImportFileDeleted:    {eventType: events.TypeFileDeleted, severity: domain.SeverityInfo, text: "File deleted"},
}

// ImportTimeline: it writes Sonarr/Radarr history onto timelines and the global history with
// the rows' own timestamps, and touches neither the pipeline, attention items nor notifications. A row is stored
// under its source key, so importing it again changes nothing. Rows of unknown kinds and of removed titles are left out.
func (s *ActivityService) ImportTimeline(ctx context.Context, in []domain.ImportTimelineEvent) error {
	names := map[domain.TitleID]string{}
	for _, row := range in {
		if _, seen := names[row.Title]; seen {
			continue
		}
		title, err := s.catalog.Title(ctx, row.Title)
		if err != nil && !errors.Is(err, apperr.ErrNotFound) {
			return err
		}
		names[row.Title] = title.Name
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		touched := map[domain.TitleID]bool{}
		for _, row := range in {
			kind, ok := importedKinds[row.Kind]
			if !ok {
				continue
			}
			removed, err := s.activity.Removed(ctx, row.Title)
			if err != nil {
				return err
			}
			if removed {
				continue
			}
			title := row.Title
			entry := domain.TimelineEntry{
				EventID: string(row.Source), Type: kind.eventType, Severity: kind.severity, Title: &title,
				TitleName: names[row.Title], Episodes: row.Episodes, Text: kind.text + migratedSuffix,
				Detail: importedDetail(row), At: row.At,
			}
			if err := s.activity.AddTimeline(ctx, title, entry); err != nil {
				return err
			}
			if err := s.activity.AddHistory(ctx, entry); err != nil {
				return err
			}
			touched[title] = true
		}
		for title := range touched {
			if err := s.announce(ctx, events.ProjectionTimeline, &title); err != nil {
				return err
			}
		}
		if len(touched) == 0 {
			return nil
		}
		return s.announce(ctx, events.ProjectionHistory, nil)
	})
}

// importedDetail is the release name, followed by the reason a failed or deleted row has.
func importedDetail(row domain.ImportTimelineEvent) string {
	switch {
	case row.Reason == "":
		return row.ReleaseName
	case row.ReleaseName == "":
		return row.Reason
	}
	return row.ReleaseName + missingSeparator + row.Reason
}
