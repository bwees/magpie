package transcode

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// Lifetime is the context of Transcode's background work and agent transfers. It ends when the server
// stops, before the HTTP server waits for open requests, so a long upload can't hold up shutdown.
type Lifetime struct {
	ctx      context.Context
	cancel   context.CancelFunc
	followed sync.Once

	mu      sync.Mutex
	running tracked // work started with Go
	serving tracked // connections held open with Serve
}

// tracked is a set of done channels, one per piece of work still running.
type tracked map[chan struct{}]struct{}

func NewLifetime() *Lifetime {
	ctx, cancel := context.WithCancel(context.Background())
	return &Lifetime{ctx: ctx, cancel: cancel, running: tracked{}, serving: tracked{}}
}

// follow ends the lifetime as soon as the HTTP server of the request begins to stop. gusset calls OnStop
// only after the last request, and a WebSocket is not a request that the server ends.
func (l *Lifetime) follow(request context.Context) {
	if server, ok := request.Value(http.ServerContextKey).(*http.Server); ok {
		l.followed.Do(func() { server.RegisterOnShutdown(l.cancel) })
	}
}

// Go runs fn in the background with the lifetime's context. Once the lifetime has ended, fn doesn't run.
func (l *Lifetime) Go(fn func(ctx context.Context)) {
	done, ok := l.track(l.running)
	if !ok {
		return
	}
	go func() {
		defer l.finish(l.running, done)
		fn(l.ctx)
	}()
}

// Serve runs serve on the caller's goroutine with a context that also ends when the lifetime does. It is
// for a connection that stays open until its peer leaves: Stop waits for serve to return, but Wait
// doesn't. Once the lifetime has ended, serve doesn't run and Serve returns false.
func (l *Lifetime) Serve(parent context.Context, serve func(ctx context.Context)) bool {
	l.follow(parent)
	done, ok := l.track(l.serving)
	if !ok {
		return false
	}
	defer l.finish(l.serving, done)
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	defer context.AfterFunc(l.ctx, cancel)()
	serve(ctx)
	return true
}

func (l *Lifetime) track(set tracked) (chan struct{}, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ctx.Err() != nil {
		return nil, false
	}
	done := make(chan struct{})
	set[done] = struct{}{}
	return done, true
}

func (l *Lifetime) finish(set tracked, done chan struct{}) {
	l.mu.Lock()
	delete(set, done)
	l.mu.Unlock()
	close(done)
}

// Bind returns the request's context, which also ends when the lifetime does. It lifts the server's
// read and write timeouts, which would cut a whole-file transfer short; the transfer handlers cut one
// that stops moving for TransferIdleTimeout instead. Ending the lifetime breaks off
// a read or write the request is stuck in, since a stalled agent never lets it check the context again.
func (l *Lifetime) Bind(w http.ResponseWriter, r *http.Request) (context.Context, context.CancelFunc) {
	l.follow(r.Context())
	bound, cancel := context.WithCancel(r.Context())
	control := http.NewResponseController(w)
	_ = control.SetReadDeadline(time.Time{})
	_ = control.SetWriteDeadline(time.Time{})
	interrupted := make(chan struct{})
	stop := context.AfterFunc(l.ctx, func() {
		defer close(interrupted)
		cancel()
		now := time.Now()
		_ = control.SetReadDeadline(now)
		_ = control.SetWriteDeadline(now)
	})
	return bound, func() {
		if !stop() {
			<-interrupted
		}
		cancel()
	}
}

// Stop ends the lifetime and waits for the connections held with Serve and the work started with Go.
func (l *Lifetime) Stop() {
	l.mu.Lock()
	l.cancel()
	l.mu.Unlock()
	l.waitFor(l.serving)
	l.waitFor(l.running)
}

func (l *Lifetime) OnStop(context.Context) error {
	l.Stop()
	return nil
}

// Wait waits until no work started with Go is running, without ending the lifetime. Tests use it to
// settle.
func (l *Lifetime) Wait() {
	l.waitFor(l.running)
}

func (l *Lifetime) waitFor(set tracked) {
	for {
		done, ok := l.anyIn(set)
		if !ok {
			return
		}
		<-done
	}
}

func (l *Lifetime) anyIn(set tracked) (chan struct{}, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for done := range set {
		return done, true
	}
	return nil, false
}

// Wake asks the scheduler for a pass now instead of at its next tick.
type Wake struct {
	ch chan struct{}
}

func NewWake() *Wake {
	return &Wake{ch: make(chan struct{}, 1)}
}

// Kick never blocks; kicks that arrive while one is pending merge into it.
func (w *Wake) Kick() {
	select {
	case w.ch <- struct{}{}:
	default:
	}
}

func (w *Wake) C() <-chan struct{} { return w.ch }
