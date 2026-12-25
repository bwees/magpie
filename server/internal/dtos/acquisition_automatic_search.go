package dtos

// SchedulesResponse is Acquisition's part of Settings → General → Schedules.
type SchedulesResponse struct {
	RSSIntervalMinutes int `json:"rssIntervalMinutes"`
	MissingSweepDays   int `json:"missingSweepDays"`
	CutoffSweepDays    int `json:"cutoffSweepDays"`
	// PendingCheckMinutes is fixed.
	PendingCheckMinutes int `json:"pendingCheckMinutes"`
}

type SchedulesRequest struct {
	RSSIntervalMinutes int `json:"rssIntervalMinutes"`
	MissingSweepDays   int `json:"missingSweepDays"`
	CutoffSweepDays    int `json:"cutoffSweepDays"`
}

// SearchOptionsResponse is Settings → Downloads "Search when a title is added".
type SearchOptionsResponse struct {
	SearchOnAdd bool `json:"searchOnAdd"`
}

type SearchOptionsRequest struct {
	SearchOnAdd bool `json:"searchOnAdd"`
}
