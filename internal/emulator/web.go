package emulator

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

//go:embed web/index.html
var indexHTML []byte

// NewHandler serves the web UI and its API:
//
//	GET /            live log + state page
//	GET /api/state   JSON camera snapshot
//	GET /api/events  Server-Sent Events: "log" (Event) and "state" (Snapshot)
func NewHandler(cam *Camera, log *EventLog) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(cam.Snapshot())
	})
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		write := func(kind string, v any) error {
			b, err := json.Marshal(v)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, b)
			return err
		}

		backlog, events, cancel := log.Subscribe()
		defer cancel()
		for _, e := range backlog {
			write("log", e)
		}
		snap := cam.Snapshot()
		write("state", snap)
		lastVersion := snap.Version
		flusher.Flush()

		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		keepalive := time.NewTicker(15 * time.Second)
		defer keepalive.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case e := <-events:
				if write("log", e) != nil {
					return
				}
			case <-tick.C:
				if v := cam.Version(); v != lastVersion {
					snap := cam.Snapshot()
					lastVersion = snap.Version
					if write("state", snap) != nil {
						return
					}
				} else {
					continue
				}
			case <-keepalive.C:
				if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
					return
				}
			}
			flusher.Flush()
		}
	})
	return mux
}
