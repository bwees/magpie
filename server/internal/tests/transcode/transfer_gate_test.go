package transcode_test

import (
	"testing"

	"magpie/internal/apptest"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/providers"
)

func holder(direction providers.TransferDirection) providers.TransferHolder {
	return providers.TransferHolder{Job: domain.NewID[domain.JobID](), Direction: direction}
}

func newGate(t *testing.T) (*providers.TransferGate, *apptest.App) {
	t.Helper()
	app := apptest.New(t, providers.NewTransferGate, apptest.Value(fakes.NewTMDB()))
	return app.Get[*providers.TransferGate](), app
}

// Seed 20: with the cap full, a waiting download gets the freed slot before a prefetch that asked first.
func TestFreedSlotGoesToTheWaitingDownloadBeforeAPrefetch(t *testing.T) {
	gate, app := newGate(t)
	const capacity = 2
	first, second := holder(providers.DirectionOutput), holder(providers.DirectionOutput)
	for _, h := range []providers.TransferHolder{first, second} {
		if !gate.Acquire(h, providers.RankUpload, capacity) {
			t.Fatal("upload refused under the cap")
		}
	}
	prefetch, download := holder(providers.DirectionSource), holder(providers.DirectionSource)
	if gate.Acquire(prefetch, providers.RankPrefetch, capacity) || gate.Acquire(download, providers.RankDownload, capacity) {
		t.Fatal("a third transfer got a slot over the cap")
	}

	gate.Release(first)
	app.Advance(providers.RetryAfter)

	if gate.Acquire(prefetch, providers.RankPrefetch, capacity) {
		t.Fatal("the prefetch took the slot a download is waiting for")
	}
	if !gate.Acquire(download, providers.RankDownload, capacity) {
		t.Fatal("the waiting download didn't get the freed slot")
	}
}

func TestUploadsGoAheadOfDownloadsThatWaitedLonger(t *testing.T) {
	gate, _ := newGate(t)
	busy, download, upload := holder(providers.DirectionSource), holder(providers.DirectionSource), holder(providers.DirectionOutput)
	gate.Acquire(busy, providers.RankDownload, 1)
	gate.Acquire(download, providers.RankDownload, 1)
	gate.Acquire(upload, providers.RankUpload, 1)

	gate.Release(busy)

	if gate.Acquire(download, providers.RankDownload, 1) || !gate.Acquire(upload, providers.RankUpload, 1) {
		t.Fatal("want the upload to skip ahead of the waiting download")
	}
}

func TestAWaiterThatStopsAskingLosesItsPlace(t *testing.T) {
	gate, app := newGate(t)
	busy, gone, prefetch := holder(providers.DirectionSource), holder(providers.DirectionOutput), holder(providers.DirectionSource)
	gate.Acquire(busy, providers.RankDownload, 1)
	gate.Acquire(gone, providers.RankUpload, 1)

	gate.Release(busy)
	app.Advance(4 * providers.RetryAfter)

	if !gate.Acquire(prefetch, providers.RankPrefetch, 1) {
		t.Fatal("a slot stayed reserved for an upload that gave up")
	}
}

func TestReleaseJobFreesADirectReadSlot(t *testing.T) {
	gate, _ := newGate(t)
	direct := holder(providers.DirectionSource)
	gate.Acquire(direct, providers.RankDownload, 1)
	if !gate.Acquire(direct, providers.RankDownload, 1) {
		t.Fatal("asking again while holding the slot was refused")
	}

	gate.ReleaseJob(direct.Job)

	if !gate.Acquire(holder(providers.DirectionSource), providers.RankDownload, 1) {
		t.Fatal("the job's slot wasn't freed")
	}
}
