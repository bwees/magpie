package domain

import (
	"slices"
	"strings"
)

// LikePattern matches text anywhere in a column, with LIKE's wildcards escaped.
func LikePattern(text string) string {
	escaped := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.ToLower(text))
	return "%" + escaped + "%"
}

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
