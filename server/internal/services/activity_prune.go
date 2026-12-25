package services

import (
	"magpie/internal/owner"
	"magpie/internal/settings"
)

const (
	defaultHistoryRetentionDays      = 90
	defaultNotificationRetentionDays = 90
)

var (
	historyRetentionDays      = settings.NewKey(owner.Activity, "historyRetentionDays", defaultHistoryRetentionDays)
	notificationRetentionDays = settings.NewKey(owner.Activity, "notificationRetentionDays", defaultNotificationRetentionDays)
)
