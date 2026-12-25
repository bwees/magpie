package providers

import (
	"context"
	"testing"
)

// stopRounds gives a Go that races Stop many chances to land after Stop's wait has begun.
const stopRounds = 200

func TestWorkHandedOverAfterStopNeverRuns(t *testing.T) {
	lifetime := NewLifetime()
	lifetime.Stop()

	ran := make(chan struct{})
	lifetime.Go(func(context.Context) { close(ran) })
	lifetime.Wait()

	select {
	case <-ran:
		t.Fatal("work handed over after Stop ran")
	default:
	}
}

// An agent request finishing as the server stops hands work to Go while Stop waits for earlier work.
func TestWorkHandedOverWhileStoppingNeverOutlivesStop(t *testing.T) {
	for range stopRounds {
		lifetime := NewLifetime()
		lifetime.Go(func(ctx context.Context) { <-ctx.Done() })
		stopped := make(chan struct{})
		handedOver := make(chan struct{})
		go func() {
			defer close(handedOver)
			<-lifetime.ctx.Done()
			lifetime.Go(func(context.Context) {
				select {
				case <-stopped:
					t.Error("work ran after Stop returned")
				default:
				}
			})
		}()

		lifetime.Stop()
		close(stopped)
		<-handedOver
		lifetime.Wait()
	}
}
