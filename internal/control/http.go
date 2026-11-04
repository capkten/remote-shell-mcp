package control

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

func (s *Service) Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/control/log/") {
		b, e := s.Log(strings.TrimPrefix(r.URL.Path, "/control/log/"))
		if e != nil {
			http.Error(w, e.Error(), 404)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="shell.log"`)
		w.Write(b)
		return
	}
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return
	}
	var a struct {
		Op   string          `json:"op"`
		Args json.RawMessage `json:"args"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128*1024)
	if e := json.NewDecoder(r.Body).Decode(&a); e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	v, e := s.Call(ctx, a.Op, a.Args)
	w.Header().Set("Content-Type", "application/json")
	if e != nil {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]string{"error": e.Error()})
		return
	}
	json.NewEncoder(w).Encode(v)
}
