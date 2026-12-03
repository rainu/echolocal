package talk

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

type lifecycleTrace struct {
	mu     sync.Mutex
	values []bool
}

func (l *lifecycleTrace) add(v bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.values = append(l.values, v)
}
func (l *lifecycleTrace) check(t *testing.T, want ...bool) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if !reflect.DeepEqual(l.values, want) {
		t.Fatalf("lifecycle = %v, want %v", l.values, want)
	}
}
func observedController() (*Controller, *lifecycleTrace) {
	c := New()
	l := &lifecycleTrace{}
	c.ActiveChanged = func(v bool) { _ = c.State(); l.add(v) }
	return c, l
}

func TestLifecycleReadinessAndCompletedTeardown(t *testing.T) {
	c, l := observedController()
	entered, ready, closing, released := make(
		chan struct{},
	), make(
		chan struct{},
	), make(
		chan struct{},
	), make(
		chan struct{},
	)
	b := &backend{open: func(ctx context.Context) error { close(entered); <-ready; return nil },
		close: func() error { close(closing); <-released; return nil }}
	done := make(chan error, 1)
	go func() { done <- c.Start(context.Background(), b, time.Hour) }()
	<-entered
	l.check(t) // Requested/connecting is not active.
	if !errors.Is(c.Start(context.Background(), &backend{}, time.Hour), ErrBusy) {
		t.Fatal("duplicate accepted")
	}
	close(ready)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	l.check(t, true)
	c.Activity(Thinking)
	c.Activity(Speaking)
	c.Mute()
	c.SetMuted(false)
	l.check(t, true)
	stopped := make(chan struct{})
	go func() { c.Stop(); close(stopped) }()
	<-closing
	l.check(t, true) // End only after actual resources are released.
	close(released)
	<-stopped
	c.Stop()
	c.Fail()
	l.check(t, true, false)
}

func TestLifecycleFailedOrCancelledSetupHasNoTransitions(t *testing.T) {
	for _, kind := range []string{"failure", "cancel", "late-success"} {
		t.Run(kind, func(t *testing.T) {
			c, l := observedController()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			b := &backend{open: func(ctx context.Context) error {
				if kind == "failure" {
					return errors.New("setup failed")
				}
				cancel()
				if kind == "late-success" {
					return nil
				}
				return ctx.Err()
			}}
			if c.Start(ctx, b, time.Hour) == nil {
				t.Fatal("setup succeeded")
			}
			await(t, func() bool { return !c.Busy() })
			c.Stop()
			l.check(t)
		})
	}
}

func TestLifecycleEveryTerminalPathIsExactlyOnce(t *testing.T) {
	for _, kind := range []string{"hangup", "end-phrase", "timeout", "cancel", "transport-failure", "close-failure"} {
		t.Run(kind, func(t *testing.T) {
			c, l := observedController()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			b := &backend{}
			if kind == "close-failure" {
				b.close = func() error { return errors.New("close failed") }
			}
			timeout := time.Hour
			if kind == "timeout" {
				timeout = 10 * time.Millisecond
			}
			if err := c.Start(ctx, b, timeout); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "cancel", "end-phrase":
				cancel() // Recovery.Ended is bound to activation cancellation.
			case "transport-failure":
				c.Fail()
			case "timeout":
			default:
				c.Stop()
			}
			await(t, func() bool { return !c.Busy() })
			// Busy is released before notification; serialize through Stop's once.
			c.Stop()
			await(t, func() bool { l.mu.Lock(); defer l.mu.Unlock(); return len(l.values) == 2 })
			c.Fail()
			l.check(t, true, false)
		})
	}
}

func TestLifecycleRecoveryKeepsLogicalTalkUntilFinalEnd(t *testing.T) {
	for _, kind := range []string{"normal-end", "terminal-failure", "exhausted", "cancel-backoff", "failed-initial-open"} {
		t.Run(kind, func(t *testing.T) {
			c, l := observedController()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			made := make(chan *recoveryFake, 8)
			r := &Recovery{delays: []time.Duration{time.Millisecond}, Ended: cancel, Failed: cancel,
				State: func(s State) { c.Activity(s) }}
			r.Factory = func(ctx context.Context, retry bool, fail, end func()) (RecoveryBackend, error) {
				b := &recoveryFake{retryable: kind != "terminal-failure", fail: fail, end: end}
				if kind == "failed-initial-open" || retry && kind == "exhausted" {
					b.open = func(context.Context) error { return errors.New("unavailable") }
				}
				made <- b
				return b, nil
			}
			err := c.Start(ctx, r, time.Hour)
			if kind == "failed-initial-open" {
				if err == nil {
					t.Fatal("setup succeeded")
				}
				await(t, func() bool { return !c.Busy() })
				l.check(t)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			b := <-made
			l.check(t, true)
			if kind == "normal-end" {
				b.end()
			} else {
				b.fail()
				if kind == "cancel-backoff" {
					cancel()
				} else if kind != "terminal-failure" && kind != "exhausted" {
					t.Fatal("unhandled")
				}
			}
			await(t, func() bool { return !c.Busy() })
			await(t, func() bool { l.mu.Lock(); defer l.mu.Unlock(); return len(l.values) == 2 })
			l.check(t, true, false)
		})
	}
	// Successful replacement is not a new logical Talk.
	c, l := observedController()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	made := make(chan *recoveryFake, 2)
	r := &Recovery{
		delays: []time.Duration{time.Millisecond},
		Ended:  cancel,
		Failed: cancel,
		State:  func(s State) { c.Activity(s) },
	}
	r.Factory = func(_ context.Context, _ bool, fail, end func()) (RecoveryBackend, error) {
		b := &recoveryFake{retryable: true, fail: fail, end: end}
		made <- b
		return b, nil
	}
	if err := c.Start(ctx, r, time.Hour); err != nil {
		t.Fatal(err)
	}
	first := <-made
	first.fail()
	awaitRecovery(t, r, "connected", 1)
	second := <-made
	first.end()
	first.fail()
	l.check(t, true)
	second.end()
	await(t, func() bool { return !c.Busy() })
	await(t, func() bool { l.mu.Lock(); defer l.mu.Unlock(); return len(l.values) == 2 })
	l.check(t, true, false)
}

func TestLifecycleLaterActivationsRemainOrdered(t *testing.T) {
	c, l := observedController()
	for i := 0; i < 20; i++ {
		if err := c.Start(context.Background(), &backend{}, time.Hour); err != nil {
			t.Fatal(err)
		}
		c.Stop()
	}
	want := []bool{}
	for i := 0; i < 20; i++ {
		want = append(want, true, false)
	}
	l.check(t, want...)
}

func TestLifecycleCloseDuringOpenFencesLateReadiness(t *testing.T) {
	c, l := observedController()
	opening, ready, closing, released := make(
		chan struct{},
	), make(
		chan struct{},
	), make(
		chan struct{},
	), make(
		chan struct{},
	)
	b := &backend{open: func(context.Context) error { close(opening); <-ready; return nil },
		close: func() error { close(closing); <-released; return nil }}
	started := make(chan error, 1)
	go func() { started <- c.Start(context.Background(), b, time.Hour) }()
	<-opening
	stopped := make(chan struct{})
	go func() { c.Stop(); close(stopped) }()
	<-closing
	close(ready)
	if err := <-started; err == nil {
		t.Fatal("retiring setup announced readiness")
	}
	l.check(t)
	close(released)
	<-stopped
	l.check(t)
}

func TestLifecycleConcurrentStartCannotOvertakeEndNotification(t *testing.T) {
	c := New()
	entered, release := make(chan struct{}), make(chan struct{})
	l := &lifecycleTrace{}
	c.ActiveChanged = func(active bool) {
		if !active {
			close(entered)
			<-release
		}
		l.add(active)
	}
	if err := c.Start(context.Background(), &backend{}, time.Hour); err != nil {
		t.Fatal(err)
	}
	stopped := make(chan struct{})
	go func() { c.Stop(); close(stopped) }()
	<-entered
	// The new backend may open after old resources are released, but its ready
	// notification must not overtake the old activation's end.
	started := make(chan error, 1)
	go func() { started <- c.Start(context.Background(), &backend{}, time.Hour) }()
	l.check(t, true)
	close(release)
	<-stopped
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	l.check(t, true, false, true)
	c.ActiveChanged = l.add // No concurrent invocation remains.
	c.Stop()
	l.check(t, true, false, true, false)
}
