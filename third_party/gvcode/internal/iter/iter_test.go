package iter

import (
	"testing"
	"time"
)

func TestPullStopUnblocksProducer(t *testing.T) {
	started := make(chan struct{})
	next, stop := Pull(func(yield func(int) bool) {
		close(started)
		for i := 0; ; i++ {
			if !yield(i) {
				return
			}
		}
	})
	<-started

	stopped := make(chan struct{})
	go func() {
		stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("stop did not unblock the producer")
	}

	if _, ok := next(); ok {
		t.Fatal("next returned a value after stop completed")
	}
}
