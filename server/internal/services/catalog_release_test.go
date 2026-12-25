package services

import (
	"testing"
	"time"

	"magpie/internal/clients"
	"magpie/internal/domain"
)

const (
	regionUS = "US"
	regionGB = "GB"
)

var ruleNow = time.Date(2026, 10, 11, 12, 0, 0, 0, time.UTC)

func daysAgo(days int) time.Time {
	return ruleNow.AddDate(0, 0, -days)
}

func released(dates []clients.TmdbReleaseDate, region string, now time.Time) bool {
	point := releasePoint(resolveReleaseDates(dates, region))
	return point != nil && !now.Before(*point)
}

func TestReleasedRule(t *testing.T) {
	cases := []struct {
		name  string
		dates []clients.TmdbReleaseDate
		want  bool
	}{
		{"digital in the region yesterday", []clients.TmdbReleaseDate{{Region: regionUS, Type: clients.TmdbReleaseDigital, Date: daysAgo(1)}}, true},
		{"physical in the region yesterday", []clients.TmdbReleaseDate{{Region: regionUS, Type: clients.TmdbReleasePhysical, Date: daysAgo(1)}}, true},
		{"digital in the region tomorrow", []clients.TmdbReleaseDate{{Region: regionUS, Type: clients.TmdbReleaseDigital, Date: daysAgo(-1)}}, false},
		{
			"the region's future digital date wins over another region's past one",
			[]clients.TmdbReleaseDate{{Region: regionUS, Type: clients.TmdbReleaseDigital, Date: daysAgo(-10)}, {Region: regionGB, Type: clients.TmdbReleaseDigital, Date: daysAgo(5)}},
			false,
		},
		{"only another region has a digital date", []clients.TmdbReleaseDate{{Region: regionGB, Type: clients.TmdbReleaseDigital, Date: daysAgo(1)}}, true},
		{"theatrical 89 days ago", []clients.TmdbReleaseDate{{Region: regionUS, Type: clients.TmdbReleaseTheatrical, Date: daysAgo(89)}}, false},
		{"theatrical 90 days ago", []clients.TmdbReleaseDate{{Region: regionUS, Type: clients.TmdbReleaseTheatrical, Date: daysAgo(90)}}, true},
		{"limited theatrical counts as theatrical", []clients.TmdbReleaseDate{{Region: regionGB, Type: clients.TmdbReleaseTheatricalLimited, Date: daysAgo(120)}}, true},
		{
			"a future digital date overrides an old theatrical date",
			[]clients.TmdbReleaseDate{{Region: regionUS, Type: clients.TmdbReleaseTheatrical, Date: daysAgo(200)}, {Region: regionUS, Type: clients.TmdbReleaseDigital, Date: daysAgo(-3)}},
			false,
		},
		{"a premiere alone is not a release", []clients.TmdbReleaseDate{{Region: regionUS, Type: clients.TmdbReleasePremiere, Date: daysAgo(400)}}, false},
		{"no dates at all", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := released(tc.dates, regionUS, ruleNow); got != tc.want {
				t.Errorf("released = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResolveReleaseDatesPrefersTheRegionPerKind(t *testing.T) {
	dates := []clients.TmdbReleaseDate{
		{Region: regionGB, Type: clients.TmdbReleaseTheatrical, Date: daysAgo(40)},
		{Region: regionUS, Type: clients.TmdbReleaseTheatrical, Date: daysAgo(30)},
		{Region: regionUS, Type: clients.TmdbReleaseTheatrical, Date: daysAgo(20)},
		{Region: regionGB, Type: clients.TmdbReleaseDigital, Date: daysAgo(10)},
		{Region: regionGB, Type: clients.TmdbReleasePhysical, Date: daysAgo(5)},
	}
	got := resolveReleaseDates(dates, regionUS)
	want := domain.ReleaseDates{Theatrical: Ptr(daysAgo(30)), Digital: Ptr(daysAgo(10)), Physical: Ptr(daysAgo(5))}
	if !sameTime(got.Theatrical, want.Theatrical) || !sameTime(got.Digital, want.Digital) || !sameTime(got.Physical, want.Physical) {
		t.Errorf("dates = %+v, want %+v", got, want)
	}
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}
