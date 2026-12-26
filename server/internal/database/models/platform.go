package models

import (
	"time"

	"github.com/skudra-go/ant"
)

type SettingRow struct {
	Key       string
	Value     string
	UpdatedAt time.Time
}

func (SettingRow) Configure(b *ant.ModelBuilder[SettingRow]) {
	b.Table("platform_settings")
	b.Key(&Settings.Key)
	b.NoTimestamps()
	b.Check("platform_settings_value_check", "json_valid(value)")
}
