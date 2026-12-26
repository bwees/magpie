package domain

import (
	"errors"

	"github.com/bwees/gusset/apperr"
)

// Invalid is kind with every problem in its text, or nil without a problem.
func Invalid(kind *apperr.Error, problems []error) error {
	if len(problems) == 0 {
		return nil
	}
	return kind.With("%s", errors.Join(problems...))
}
