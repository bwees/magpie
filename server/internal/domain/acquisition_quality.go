package domain

import (
	"github.com/bwees/gusset/apperr"
)

var (
	ErrInvalidProfile  = apperr.New(apperr.KindInvalid, "invalid_profile", "the quality profile is not valid")
	ErrProfileNotFound = apperr.New(apperr.KindNotFound, "profile_not_found", "no such quality profile")
	ErrNameTaken       = apperr.New(apperr.KindConflict, "name_taken", "the name is already in use")
	ErrDefaultProfile  = apperr.New(apperr.KindConflict, "default_profile", "pick another default profile before deleting this one")
	ErrInvalidSettings = apperr.New(apperr.KindInvalid, "invalid_settings", "the settings are not valid")
)
