package fwd

import (
	"context"
	"net"
	"sync"
	"time"
)

// Serve accepts on l and forwards every connection to target until ctx ends. Then it stops
// accepting, lets the open connections finish for at most drain, closes what is left and
// returns nil. A listener that fails while ctx is alive is returned as the error.
func Serve(ctx context.Context, l net.Listener, target string, drain time.Duration) error {
	stop := context.AfterFunc(ctx, func() { l.Close() })
	defer stop()
	conns := &connSet{open: map[net.Conn]bool{}}
	var running sync.WaitGroup
	var failed error
	for {
		in, err := l.Accept()
		if err != nil {
			if ctx.Err() == nil {
				failed = err
			}
			break
		}
		running.Add(1)
		go func() {
			defer running.Done()
			forward(in, target, conns)
		}()
	}
	l.Close()
	done := make(chan struct{})
	go func() {
		running.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(drain):
		conns.closeAll()
		<-done
	}
	return failed
}
