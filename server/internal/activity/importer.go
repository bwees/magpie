package activity

import (
	"context"
	"errors"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
)

const migratedSuffix = " (Sonarr/Radarr)"

// importedKinds is how each kind of history row reads: the event type it stands for, its severity and text.
var importedKinds = map[api.ImportKind]struct {
	eventType string
	severity  api.Severity
	text      string
}{
	api.ImportGrabbed:        {eventType: acquisitionapi.TypeReleaseGrabbed, severity: api.SeverityInfo, text: "Grabbed"},
	api.ImportImported:       {eventType: libraryapi.TypeFileImported, severity: api.SeverityInfo, text: "Imported"},
	api.ImportDownloadFailed: {eventType: acquisitionapi.TypeDownloadFailed, severity: api.SeverityError, text: "Download failed"},
	api.ImportFileDeleted:    {eventType: libraryapi.TypeFileDeleted, severity: api.SeverityInfo, text: "File deleted"},
}

// ImportTimeline implements api.Importer. It writes Sonarr/Radarr history onto timelines and the global history with
// the rows' own timestamps, and touches neither the pipeline, attention items nor notifications. A row is stored
// under its source key, so importing it again changes nothing. Rows of unknown kinds and of removed titles are left out.
func (s *Service) ImportTimeline(ctx context.Context, in []api.ImportTimelineEvent) error {
	names := map[domain.TitleID]string{}
	for _, row := range in {
		if _, seen := names[row.Title]; seen {
			continue
		}
		title, err := s.catalog.Title(ctx, row.Title)
		if err != nil && !errors.Is(err, catalogapi.ErrNotFound) {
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
			removed, err := s.repo.removed(ctx, row.Title)
			if err != nil {
				return err
			}
			if removed {
				continue
			}
			title := row.Title
			entry := api.TimelineEntry{
				EventID: string(row.Source), Type: kind.eventType, Severity: kind.severity, Title: &title,
				TitleName: names[row.Title], Episodes: row.Episodes, Text: kind.text + migratedSuffix,
				Detail: importedDetail(row), At: row.At,
			}
			if err := s.repo.addTimeline(ctx, title, entry); err != nil {
				return err
			}
			if err := s.repo.addHistory(ctx, entry); err != nil {
				return err
			}
			touched[title] = true
		}
		for title := range touched {
			if err := s.announce(ctx, api.ProjectionTimeline, &title); err != nil {
				return err
			}
		}
		if len(touched) == 0 {
			return nil
		}
		return s.announce(ctx, api.ProjectionHistory, nil)
	})
}

// importedDetail is the release name, followed by the reason a failed or deleted row has.
func importedDetail(row api.ImportTimelineEvent) string {
	switch {
	case row.Reason == "":
		return row.ReleaseName
	case row.ReleaseName == "":
		return row.Reason
	}
	return row.ReleaseName + missingSeparator + row.Reason
}
