package activity

import (
	"magpie/internal/platform/owner"
	"magpie/internal/platform/settings"
)

const (
	defaultHistoryRetentionDays      = 90
	defaultNotificationRetentionDays = 90
)

var (
	historyRetentionDays      = settings.NewKey(owner.Activity, "historyRetentionDays", defaultHistoryRetentionDays)
	notificationRetentionDays = settings.NewKey(owner.Activity, "notificationRetentionDays", defaultNotificationRetentionDays)
)
