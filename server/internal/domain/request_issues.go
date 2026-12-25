package domain

import (
	"github.com/bwees/gusset/apperr"
)

var (
	ErrCannotReport   = apperr.Forbidden("reporting issues is turned off for you")
	ErrNotReporter    = apperr.Forbidden("only the reporter or an admin can do this")
	ErrInvalidIssue   = apperr.New(apperr.KindInvalid, "", "the issue is not valid")
	ErrIssueNotFound  = apperr.New(apperr.KindNotFound, "issue_not_found", "no such issue")
	ErrIssueStatus    = apperr.New(apperr.KindConflict, "issue_status", "not allowed in this issue status")
	ErrHiddenReporter = apperr.Forbidden("you can only see your own issues")
	// ErrImportWaiting rejects a REGRAB while a download for the issue's items waits for the user to map its
	// import. The admin either maps it or asks again to remove it first.
	ErrImportWaiting = apperr.New(apperr.KindConflict, "import_waiting", "a download is waiting for its files to be mapped")
)

// CommentID is a ULID. Comments never leave Requests, so the ID isn't in the shared kernel.
type CommentID string
