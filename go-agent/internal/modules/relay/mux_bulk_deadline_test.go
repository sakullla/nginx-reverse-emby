package relay

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

func TestMuxBulkDeadlineTracksWriteProgress(t *testing.T) {
	settings := ConfigureTimeouts(TimeoutConfig{FrameTimeout: 30 * time.Millisecond, IdleTimeout: 200 * time.Millisecond})
	defer settings()
	for _, queued := range []bool{false, true} {
		client, peer := net.Pipe()
		tunnel := &tlsTCPTunnel{rawConn: client, writer: client}
		done := make(chan struct{})
		go func() {
			defer close(done)
			buf := make([]byte, 8<<10)
			for {
				if _, err := peer.Read(buf); err != nil {
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}()
		// Seed an ordinary open-frame deadline. Three progressing frames take
		// over 200 ms together, and each takes longer than the control limit.
		err := tunnel.writeFrame(t.Context(), muxFrame{Type: muxFrameTypeOpen, Payload: []byte{1}})
		if err == nil {
			frame := muxFrame{Type: muxFrameTypeData, Payload: make([]byte, tlsTCPBulkFrameSize)}
			if queued {
				batch := []*tlsTCPWriteRequest{{frame: frame}, {frame: frame}, {frame: frame}}
				err = tunnel.writeRequestBatch(batch)
			} else {
				for range 3 {
					if err = tunnel.writeFrame(t.Context(), frame); err != nil {
						break
					}
				}
			}
		}
		_ = client.Close()
		_ = peer.Close()
		<-done
		if err != nil {
			t.Errorf("queued=%v: active bulk transfer truncated: %v", queued, err)
		}
	}
}

func TestMuxControlAndStalledDataStillExpire(t *testing.T) {
	const controlBudget = 30 * time.Millisecond
	const idleBudget = 160 * time.Millisecond
	restore := ConfigureTimeouts(TimeoutConfig{FrameTimeout: controlBudget, IdleTimeout: idleBudget})
	defer restore()
	for _, tc := range []struct {
		name   string
		kind   muxFrameType
		caller bool
		budget time.Duration
	}{
		{"control", muxFrameTypeOpen, false, controlBudget},
		{"stalled data", muxFrameTypeData, false, idleBudget},
		{"caller deadline", muxFrameTypeData, true, controlBudget},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, peer := net.Pipe()
			defer client.Close()
			defer peer.Close()
			ctx := t.Context()
			if tc.caller {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, controlBudget)
				defer cancel()
			}
			tunnel := &tlsTCPTunnel{rawConn: client, writer: client}
			// First complete a data frame, leaving the longer data budget set.
			if !tc.caller {
				go func() { _, _ = io.CopyN(io.Discard, peer, muxFrameHeaderSize+1) }()
				if err := tunnel.writeFrame(ctx, muxFrame{Type: muxFrameTypeData, Payload: []byte{1}}); err != nil {
					t.Fatal(err)
				}
			}
			start := time.Now()
			err := tunnel.writeFrame(ctx, muxFrame{Type: tc.kind, Payload: []byte{1}})
			elapsed := time.Since(start)
			if !errors.Is(err, os.ErrDeadlineExceeded) && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal(err)
			}
			if elapsed < tc.budget/2 || (tc.budget == controlBudget && elapsed >= idleBudget) {
				t.Fatalf("%s expired after %s, want %s", tc.name, elapsed, tc.budget)
			}
		})
	}
}
