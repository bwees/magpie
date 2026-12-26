package domain

import (
	"github.com/bwees/gusset/apperr"
)

var (
	ErrAttentionNotFound = apperr.New(apperr.KindNotFound, "attention_not_found", "no such attention item")
	// ErrNotDismissible is returned for a request or an issue: they stay until someone decides.
	ErrNotDismissible = apperr.New(apperr.KindConflict, "attention_not_dismissible", "requests and issues stay until someone decides")
	// ErrNotMutable is returned for an item without a title, or a request or an issue.
	ErrNotMutable = apperr.New(apperr.KindConflict, "attention_not_mutable", "only a title's problems can be muted")
)

type SnoozeLength string

const (
	SnoozeDay  SnoozeLength = "DAY"
	SnoozeWeek SnoozeLength = "WEEK"
)

func (SnoozeLength) Values() []SnoozeLength { return []SnoozeLength{SnoozeDay, SnoozeWeek} }
