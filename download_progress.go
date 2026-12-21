package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// A normal POST returns a single JSON result. The queue asks for NDJSON so
// a slow download can report progress through Relay's streaming proxy.
type downloadProgress struct {
	w         http.ResponseWriter
	ctx       context.Context
	cancel    context.CancelFunc
	requested bool
	done      atomic.Int64
	stop      chan struct{}
	stopped   chan struct{}
}

func newDownloadProgress(w http.ResponseWriter, r *http.Request) (*downloadProgress, *http.Request) {
	ctx, cancel := context.WithCancel(r.Context())
	requested := false
	for _, s := range strings.Split(r.Header.Get("Accept"), ",") {
		if strings.TrimSpace(s) == "application/x-ndjson" {
			requested = true
		}
	}
	return &downloadProgress{w: w, ctx: ctx, cancel: cancel, requested: requested}, r.WithContext(ctx)
}

func (p *downloadProgress) emit(v any) error {
	if err := json.NewEncoder(p.w).Encode(v); err != nil {
		return err
	}
	return http.NewResponseController(p.w).Flush()
}
func (p *downloadProgress) begin(total int64) {
	if !p.requested {
		return
	}
	p.w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	p.w.Header().Set("Cache-Control", "no-store")
	p.w.Header().Set("X-Accel-Buffering", "no")
	p.stop = make(chan struct{})
	p.stopped = make(chan struct{})
	update := func(n int64) error {
		return p.emit(map[string]any{"type": "progress", "done": n, "total": max(int64(0), total)})
	}
	if err := update(0); err != nil {
		p.cancel()
		close(p.stopped)
		return
	}
	go func() {
		defer close(p.stopped)
		tick := time.NewTicker(350 * time.Millisecond)
		defer tick.Stop()
		var lastBytes int64
		lastSent := time.Now()
		for {
			select {
			case <-p.stop:
				return
			case <-p.ctx.Done():
				return
			case now := <-tick.C:
				n := p.done.Load()
				if n == lastBytes && now.Sub(lastSent) < 5*time.Second {
					continue
				}
				if err := update(n); err != nil {
					p.cancel()
					return
				}
				lastSent, lastBytes = now, n
			}
		}
	}()
}

func (p *downloadProgress) Write(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	p.done.Add(int64(len(b)))
	return len(b), nil
}
func (p *downloadProgress) stopUpdates() {
	if p.stop != nil {
		close(p.stop)
		<-p.stopped
		p.stop = nil
	}
}
func (p *downloadProgress) close() { p.stopUpdates(); p.cancel() }
func (p *downloadProgress) fail(status int, message string) {
	if p.stop == nil {
		storageFail(p.w, status, message)
		return
	}
	p.stopUpdates()
	_ = p.emit(map[string]any{"type": "error", "status": status, "error": message})
}
func (p *downloadProgress) complete(path string, size int64) {
	if p.stop == nil {
		storageJSON(p.w, 201, map[string]any{"path": path, "size": size})
		return
	}
	p.stopUpdates()
	_ = p.emit(map[string]any{"type": "complete", "path": path, "size": size})
}
