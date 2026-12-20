package main

import (
	"embed"
	"encoding/json"
	"flag"
	"log"
	"net/http"
)

//go:embed index.html
var indexHTML []byte

// The sample payloads are served to the HTML page so its toolbar can
// replay exactly what the curl commands in the README send.
//
//go:embed sample-*.json
var samplesFS embed.FS

const maxBody = 1 << 20 // 1 MiB

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	store := NewStore()
	log.Printf("alert receiver listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, newMux(store)))
}

func newMux(store *Store) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /webhook", func(w http.ResponseWriter, r *http.Request) {
		var p Payload
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
		if err := dec.Decode(&p); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"errors": []string{"body: invalid JSON: " + err.Error()}})
			return
		}
		changes, errs := validate(p)
		if len(errs) > 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"errors": errs})
			return
		}
		store.Apply(changes)
		writeJSON(w, http.StatusOK, map[string]any{"accepted": len(changes)})
	})

	mux.HandleFunc("GET /alerts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, store.List(r.URL.Query().Get("severity")))
	})

	mux.HandleFunc("GET /summary", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, store.Summary())
	})

	mux.Handle("GET /samples/", http.StripPrefix("/samples/", http.FileServerFS(samplesFS)))

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})

	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}
