package atem

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"strconv"
)

//go:embed web/emulator.html
var emulatorHTML []byte

// NewEmulatorHandler serves the emulator's web page and its API:
//
//	GET  /                   live program/preview page with switcher buttons
//	GET  /api/state          JSON EmulatorState
//	POST /api/preview/{n}    press a preview button
//	POST /api/program/{n}    press a program button
//	POST /api/cut            press CUT
//	POST /api/auto           press AUTO
func NewEmulatorHandler(e *Emulator) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(emulatorHTML)
	})
	state := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(e.Snapshot())
	}
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) { state(w) })
	input := func(press func(int)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			n, err := strconv.Atoi(r.PathValue("n"))
			if err != nil {
				http.Error(w, "bad input number", http.StatusBadRequest)
				return
			}
			press(n)
			state(w)
		}
	}
	mux.HandleFunc("POST /api/preview/{n}", input(e.PressPreview))
	mux.HandleFunc("POST /api/program/{n}", input(e.PressProgram))
	mux.HandleFunc("POST /api/cut", func(w http.ResponseWriter, _ *http.Request) { e.PressCut(); state(w) })
	mux.HandleFunc("POST /api/auto", func(w http.ResponseWriter, _ *http.Request) { e.PressAuto(); state(w) })
	return mux
}
