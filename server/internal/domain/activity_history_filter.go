package domain

import "slices"

// SeverityAtLeast is the severities from minSeverity up, or nil for every severity.
func SeverityAtLeast(minSeverity Severity) []Severity {
	severities := minSeverity.Values()
	if least := slices.Index(severities, minSeverity); least > 0 {
		return severities[least:]
	}
	return nil
}

// NeedsYouSeverity is the least severity a NEEDS_YOU history row has.
const NeedsYouSeverity = SeverityError
