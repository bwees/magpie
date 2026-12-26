package flows_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/services"
)

const (
	issuesPath       = "/api/requests/issues"
	blocklistPath    = "/api/acquisition/blocklist"
	attentionPath    = "/api/activity/attention"
	issueTmdb        = domain.TmdbID(6006)
	issueName        = "Issue Flow"
	reportedRelease  = "Issue.Flow.2024.1080p.WEB-DL.DDP5.1.H.264-BAD"
	regrabRelease    = "Issue.Flow.2024.1080p.WEB-DL.DDP5.1.H.264-GRP"
	issueDescription = "Green blocks all through"
)

func (s *stack) attentionFor(ref string) []dtos.AttentionItemResponse {
	s.t.Helper()
	items := s.admin.Get[[]dtos.AttentionItemResponse](attentionPath, nil)
	return slices.DeleteFunc(items, func(a dtos.AttentionItemResponse) bool { return a.Ref != ref })
}

// Flow 6: a downloaded movie was transcoded, then a user reports green blocks. The admin's REGRAB
// blocklists the reported release, searches and grabs another even though the file is transcoded, the
// import replaces the file, and the issue resolves and leaves Needs you.
func TestIssueRegrabReplacesATranscodedFileAndResolves(t *testing.T) {
	s := newStack(t)
	agent := connectAgent(s.harness, domain.CapEncHEVC10)
	s.movieOnTMDB(issueTmdb, issueName, movieYear)
	// The indexer's answer stays cached, so the REGRAB's search sees the same two releases; the reported
	// one has more seeders and was grabbed first.
	reportedItem, replacement := s.release(reportedRelease, topSeeders), s.release(regrabRelease, releaseSeeders)
	s.answer(reportedItem, replacement)
	s.request(s.admin, issueTmdb)
	title := s.titleAdded(issueTmdb)
	reported := s.download(reportedItem, h264Movie())
	done := s.runTranscode(agent, reported)
	s.settles("the transcoded file", func() []string { return s.swappedProblems(done) })
	s.drain(agent)

	issue := s.send[dtos.IssueResponse](s.admin, http.StatusCreated, http.MethodPost, issuesPath, dtos.ReportIssueRequest{TitleID: title, Kind: domain.IssueKindVideo, Text: issueDescription})
	s.eventually("the issue shows in Needs you", func() bool {
		return slices.ContainsFunc(s.attentionFor(string(issue.ID)), func(a dtos.AttentionItemResponse) bool {
			return a.Kind == domain.AttentionIssueOpen
		})
	})

	pending := s.send[dtos.IssueResponse](s.admin, http.StatusOK, http.MethodPost, issuesPath+"/"+string(issue.ID)+"/actions", dtos.IssueActionRequest{Action: events.IssueActionRegrab})
	if pending.Status != domain.IssueStatusActionPending {
		t.Fatalf("issue = %+v, want ACTION_PENDING", pending)
	}
	if grab := s.grabbed(replacement); grab.Trigger != domain.TriggerRegrab {
		t.Fatalf("grab = %+v, want the REGRAB's", grab)
	}
	upgraded := s.download(replacement, h264Movie())

	resolved := func() []string {
		var problems []string
		entries := s.admin.Get[[]dtos.BlocklistEntryResponse](blocklistPath, nil)
		if !slices.ContainsFunc(entries, func(e dtos.BlocklistEntryResponse) bool {
			return e.ReleaseName == reportedRelease && e.Reason == domain.BlocklistIssue && e.ExpiresAt == nil
		}) {
			problems = append(problems, fmt.Sprintf("blocklist = %+v, want the reported release for the issue", entries))
		}
		started := s.published(func(e events.SearchStarted) bool {
			return e.Trigger == domain.TriggerRegrab && e.Title == title
		})
		if len(started) != 1 {
			problems = append(problems, fmt.Sprintf("REGRAB searches = %+v, want one", started))
		}
		if upgraded.Replaces == nil || *upgraded.Replaces != reported.MediaFile {
			problems = append(problems, fmt.Sprintf("FileImported.Replaces = %v, want the transcoded file", upgraded.Replaces))
		}
		deleted := s.published(func(e events.FileDeleted) bool { return e.MediaFile == reported.MediaFile })
		if len(deleted) != 1 || deleted[0].Reason != events.DeleteUpgraded {
			problems = append(problems, fmt.Sprintf("FileDeleted = %+v, want the transcoded file UPGRADED", deleted))
		}
		files := s.admin.Get[[]dtos.MediaFileResponse](libraryFilesPath+titleQuery+string(title), nil)
		if len(files) != 1 || files[0].ID != upgraded.MediaFile || files[0].Transcoded {
			problems = append(problems, fmt.Sprintf("library files = %+v, want only the replacement", files))
		}
		thread := s.admin.Get[dtos.IssueThreadResponse](issuesPath+"/"+string(issue.ID), nil)
		if thread.Issue.Status != domain.IssueStatusResolved || thread.Issue.ResolvedBy != events.IssueResolvedByAction {
			problems = append(problems, fmt.Sprintf("issue = %+v, want RESOLVED by the action", thread.Issue))
		}
		byAction := s.published(func(e events.IssueResolved) bool { return e.Issue == issue.ID })
		if len(byAction) != 1 || byAction[0].By != events.IssueResolvedByAction {
			problems = append(problems, fmt.Sprintf("IssueResolved = %+v, want one by ACTION", byAction))
		}
		if open := s.attentionFor(string(issue.ID)); len(open) != 0 {
			problems = append(problems, fmt.Sprintf("attention = %+v, want the issue cleared", open))
		}
		return problems
	}
	s.settles("the regrabbed issue", resolved)

	s.repeat[services.ImportDownload]()
	s.repeat[services.CheckDownload]()
	s.settles("the regrabbed issue after its jobs ran again", resolved)
}
