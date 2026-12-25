package acquisition_test

import (
	"slices"
	"testing"

	"magpie/internal/domain"
)

const reportedHash = "3a929e0159bfe761ca2f4b0b3b8dfe0de806c9d9"

func rejectionReasons(r domain.ReleaseDecision) []domain.RejectionReason {
	reasons := make([]domain.RejectionReason, 0, len(r.Rejections))
	for _, rejection := range r.Rejections {
		reasons = append(reasons, rejection.Reason)
	}
	return reasons
}

// Seed acquisition #17.
func TestATranscodedFileIsNotUpgradedButARegrabReplacesIt(t *testing.T) {
	f := newSearchFixture(t)
	f.useScoredProfile(t, cutoffAt2160p)
	f.libraryFile(low1080p, true, reportedHash)

	found := f.searched(t, release(high2160p))
	if reasons := rejectionReasons(found.Releases[0]); !slices.Contains(reasons, domain.RejectUpgradeNotAllowed) {
		t.Fatalf("better release over a transcoded file: %v, want UPGRADE_NOT_ALLOWED", reasons)
	}

	f.regrab(t)

	entries := f.blocklist(t)
	if len(entries) != 1 || entries[0].InfoHash != reportedHash || entries[0].Reason != domain.BlocklistIssue || entries[0].ExpiresAt != nil {
		t.Fatalf("blocklist = %+v, want the file's hash blocked for good as ISSUE", entries)
	}
	tasks := f.searchTasks()
	if len(tasks) != 1 || tasks[0].Trigger != domain.TriggerRegrab || tasks[0].Title != f.title.ID {
		t.Fatalf("searches = %+v, want one REGRAB search", tasks)
	}
	f.settle(t)
	if grabs := f.grabbed(); len(grabs) != 1 || grabs[0].Release != high2160p || grabs[0].Trigger != domain.TriggerRegrab {
		t.Errorf("grabs = %+v, want the REGRAB search to grab %s", grabs, high2160p)
	}
}

func TestARegrabOfAFileWithoutAHashBlocksItsReleaseAtItsIndexer(t *testing.T) {
	f := newSearchFixture(t)
	f.useScoredProfile(t, cutoffAt2160p)
	id := f.completedDownload(t, low1080p)
	file := f.libraryFile(low1080p, false, "")
	file.Download = &id
	f.library.Put(file, "")

	f.regrab(t)
	f.regrab(t)

	issues := slices.DeleteFunc(f.blocklist(t), func(e domain.BlocklistEntry) bool { return e.Reason != domain.BlocklistIssue })
	if len(issues) != 1 || issues[0].ReleaseName != low1080p || issues[0].Indexer != "Fast" || issues[0].InfoHash != "" {
		t.Errorf("ISSUE entries = %+v, want one by release name at Fast", issues)
	}
}

func TestARegrabBlocksTheReleaseAtAnIndexerThatReportsNoHash(t *testing.T) {
	f := newSearchFixture(t)
	id := f.completedDownload(t, acceptedName)
	file := f.libraryFile(acceptedName, false, magnetHash(acceptedName))
	file.Download = &id
	f.library.Put(file, "")

	f.regrab(t)
	snapshot := f.regrabbed(t)

	entries := slices.DeleteFunc(f.blocklist(t), func(e domain.BlocklistEntry) bool { return e.Reason != domain.BlocklistIssue })
	if len(entries) != 1 || entries[0].InfoHash != magnetHash(acceptedName) || entries[0].Indexer != "Fast" {
		t.Fatalf("ISSUE entries = %+v, want the hash and the source indexer", entries)
	}
	found := slices.IndexFunc(snapshot.Releases, func(r domain.ReleaseDecision) bool { return r.Name == acceptedName })
	if found < 0 {
		t.Fatalf("releases = %+v, want %s offered again", snapshot.Releases, acceptedName)
	}
	if reasons := rejectionReasons(snapshot.Releases[found]); !slices.Contains(reasons, domain.RejectBlocklisted) {
		t.Errorf("%s rejected for %v, want BLOCKLISTED", acceptedName, reasons)
	}
}

// Seed acquisition #41.
func TestARegrabRunsOncePerIssue(t *testing.T) {
	f := newSearchFixture(t)
	f.searched(t, release(acceptedName))
	f.libraryFile(low1080p, false, reportedHash)
	issue := domain.NewID[domain.IssueID]()

	f.regrabIssue(t, issue)
	f.regrabbed(t)
	f.regrabIssue(t, issue)

	if entries := f.blocklist(t); len(entries) != 1 {
		t.Errorf("blocklist = %+v, want one ISSUE entry", entries)
	}
	if tasks := f.searchTasks(); len(tasks) != 1 {
		t.Errorf("searches after the repeat = %+v, want only the first", tasks)
	}
}

// Seed acquisition #42.
func TestARegrabDoesNotWaitForADownloadTheAdminRemoved(t *testing.T) {
	f := newSearchFixture(t)
	waiting := f.completedDownload(t, acceptedName)
	f.app.Deliver(t, manualImport(waiting))

	f.regrabIssue(t, domain.NewID[domain.IssueID](), waiting)
	snapshot := f.regrabbed(t)

	if len(snapshot.Releases) == 0 {
		t.Fatal("the REGRAB search found nothing")
	}
	for _, r := range snapshot.Releases {
		if slices.Contains(rejectionReasons(r), domain.RejectAlreadyQueued) {
			t.Errorf("%s rejected ALREADY_QUEUED, want the removed download not to hold the items", r.Name)
		}
	}
}

// Seed acquisition #42, without RemovedDownloads.
func TestARegrabStillWaitsForADownloadNobodyRemoved(t *testing.T) {
	f := newSearchFixture(t)
	waiting := f.completedDownload(t, acceptedName)
	f.app.Deliver(t, manualImport(waiting))

	f.regrab(t)
	snapshot := f.regrabbed(t)

	if len(snapshot.Releases) == 0 {
		t.Fatal("the REGRAB search found nothing")
	}
	for _, r := range snapshot.Releases {
		if !slices.Contains(rejectionReasons(r), domain.RejectAlreadyQueued) {
			t.Errorf("%s rejected for %v, want ALREADY_QUEUED", r.Name, rejectionReasons(r))
		}
	}
}

func TestARegrabOfAScannedFileOnlySearches(t *testing.T) {
	f := newSearchFixture(t)
	f.libraryFile("", false, "")

	f.regrab(t)

	if entries := f.blocklist(t); len(entries) != 0 {
		t.Errorf("blocklist = %+v, want nothing to block", entries)
	}
	if tasks := f.searchTasks(); len(tasks) != 1 || tasks[0].Trigger != domain.TriggerRegrab {
		t.Errorf("searches = %+v, want one REGRAB search", tasks)
	}
}
