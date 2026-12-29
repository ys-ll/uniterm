package packetcap

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

var (
	// emitBatchInterval controls how often captured packets are flushed to the
	// frontend event bus. Coalescing into periodic batches keeps Wails/WebView
	// IPC calls bounded (~20/sec) even under heavy traffic so the UI never
	// freezes.
	emitBatchInterval = 50 * time.Millisecond
	// emitBatchMax caps the number of packets queued in a single batch window so
	// an extreme burst cannot saturate the frontend event queue.
	emitBatchMax = 200
)

// Start begins a capture with the given config and returns a capture id. The
// emitted *:packets events carry this id so the frontend can attribute them.
//
// The engine opens a raw/BPF socket on the platform layer, then runs a capture
// loop that parses each frame, applies the active filters, and emits batched
// packet events. The loop runs until Stop(id) is called or a fatal stream error
// occurs — it does NOT terminate itself at MaxPackets. The caller (frontend)
// decides when a capture is done and caps its own display buffer, so a "max
// packets" self-limit would make long captures stop unpredictably (as soon as a
// fast network reaches the cap). A final "stopped" event is always emitted.
func (m *Manager) Start(cfg CaptureConfig) (string, error) {
	if cfg.Remote {
		if cfg.SSHConfig == nil || cfg.SSHConfig.Host == "" {
			return "", fmt.Errorf("no remote host resolved for capture")
		}
		if cfg.RemoteConnID == "" {
			return "", fmt.Errorf("no remote connection selected")
		}
	} else if cfg.InterfaceIP == "" {
		return "", fmt.Errorf("no interface IP selected")
	}
	f := ParseFilter(cfg.Filter)

	ctx, cancel := context.WithCancel(context.Background())
	id := newCaptureID()
	sess := &captureSession{cancel: cancel}
	m.mu.Lock()
	m.captures[id] = sess
	m.mu.Unlock()

	go m.captureLoop(ctx, sess, id, cfg, f)
	return id, nil
}

func (m *Manager) captureLoop(ctx context.Context, sess *captureSession, id string, cfg CaptureConfig, f *Filter) {
	stopReason := "manual"

	var (
		batchMu sync.Mutex
		batch   []*Packet
	)
	flushBatch := func() {
		batchMu.Lock()
		if len(batch) == 0 {
			batchMu.Unlock()
			return
		}
		out := batch
		batch = nil
		batchMu.Unlock()
		m.emit(EventPackets, map[string]any{"captureId": id, "packets": out})
	}

	// The platform capture is a callback stream: onPacket is invoked for each
	// parsed packet. Keeping filter/batch/count here leaves the platform layer
	// (raw socket / elevated worker / remote SSH) uniform across OSes.
	onPacket := func(pkt *Packet) {
		if ctx.Err() != nil || pkt == nil {
			return
		}
		if !f.Active(pkt) {
			return
		}
		sess.count.Add(1)
		batchMu.Lock()
		if len(batch) < emitBatchMax {
			batch = append(batch, pkt)
		}
		batchMu.Unlock()
	}

	errCh := make(chan error, 1)
	go func() {
		// Remote capture runs tcpdump over SSH and feeds frames into the same
		// onPacket pipeline (parse/filter/emit); local capture opens a raw socket.
		if cfg.Remote {
			errCh <- remoteCapture(ctx, cfg, onPacket)
			return
		}
		errCh <- platformCapturePackets(ctx, cfg, onPacket)
	}()

	ticker := time.NewTicker(emitBatchInterval)
	defer ticker.Stop()

	var streamErr error
loop:
	for {
		select {
		case <-ticker.C:
			if ctx.Err() == nil {
				flushBatch()
			}
		case <-ctx.Done():
			// user stopped
			log.Printf("pktcap captureLoop id=%q: ctx done (stop)", id)
			break loop
		case streamErr = <-errCh:
			log.Printf("pktcap captureLoop id=%q: stream returned err=%v", id, streamErr)
			break loop
		}
	}

	if ctx.Err() == nil {
		// Natural or error-driven end: deliver any packets captured right before
		// the stream closed.
		flushBatch()
	}

	if streamErr != nil && streamErr != context.Canceled && streamErr != errStopped {
		stopReason = "error"
		m.emit(EventError, map[string]any{
			"captureId": id,
			"message":   streamErr.Error(),
		})
	}
	total := sess.count.Load()
	log.Printf("pktcap captureLoop id=%q: emitting stopped reason=%q count=%d streamErr=%v", id, stopReason, total, streamErr)
	m.emit(EventStopped, map[string]any{
		"captureId": id,
		"reason":    stopReason,
		"count":     total,
	})
	// Deregister so a later Stop(id) is a no-op.
	m.Stop(id)
}

func newCaptureID() string {
	return fmt.Sprintf("cap-%d", time.Now().UnixNano())
}
