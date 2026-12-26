package utils

// RootCause follows the last wrapped error down, so "acquisition: service unavailable: Get …: dial tcp …:
// connection refused" becomes "connection refused".
func RootCause(err error) error {
	for {
		var next error
		switch wrapped := err.(type) {
		case interface{ Unwrap() error }:
			next = wrapped.Unwrap()
		case interface{ Unwrap() []error }:
			if all := wrapped.Unwrap(); len(all) > 0 {
				next = all[len(all)-1]
			}
		}
		if next == nil {
			return err
		}
		err = next
	}
}

func NonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
