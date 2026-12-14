package encode

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestAProgramKilledByASignalCrashed(t *testing.T) {
	_, _, err := ExecRunner{}.Run(context.Background(), Command{Name: "sh", Args: []string{"-c", "kill -SEGV $$"}})

	if !errors.Is(err, ErrCrashed) {
		t.Fatalf("err = %v, want ErrCrashed", err)
	}
}

func TestACancelledProgramDidntCrash(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, _, err := ExecRunner{}.Run(ctx, Command{Name: "sleep", Args: []string{"10"}})

	if err == nil || errors.Is(err, ErrCrashed) {
		t.Fatalf("err = %v, want a cancellation, not ErrCrashed", err)
	}
}
