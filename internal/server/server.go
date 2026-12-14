// Package server exposes scanning and deleting over a local HTTP API and
// serves the frontend.
package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/IamDebashis/maclean/internal/remove"
	"github.com/IamDebashis/maclean/internal/scan"
)

// TokenHeader carries the per-launch secret. Any website can send requests to
// localhost, so the API must not trust a request just because it is local.
const TokenHeader = "X-Maclean-Token"

// Config holds what a Server needs.
type Config struct {
	Home      string // Canonical path of the user's home folder.
	StartPath string // Folder to suggest for the first scan.
	AutoScan  bool   // Whether the frontend should scan StartPath right away.
	Token     string
	Assets    fs.FS
	Remover   *remove.Remover
}

// Server is the HTTP handler of the app. It holds one scan at a time.
type Server struct {
	cfg Config
	mux *http.ServeMux

	mu       sync.RWMutex // Guards everything below, and the nodes in tree.
	state    string
	root     string
	tree     *scan.Tree
	scanErr  string
	progress *scan.Progress
	started  time.Time
	elapsed  time.Duration
	cancel   context.CancelFunc
	deleting bool
}

// The states of a Server.
const (
	stateIdle     = "idle"
	stateScanning = "scanning"
	stateReady    = "ready"
	stateFailed   = "failed"
)

// New returns a Server that has not scanned anything yet.
func New(cfg Config) *Server {
	s := &Server{cfg: cfg, mux: http.NewServeMux(), state: stateIdle, progress: new(scan.Progress)}
	s.mux.HandleFunc("GET /api/info", s.handleInfo)
	s.mux.HandleFunc("GET /api/scan", s.handleScanStatus)
	s.mux.HandleFunc("POST /api/scan", s.handleScanStart)
	s.mux.HandleFunc("DELETE /api/scan", s.handleScanCancel)
	s.mux.HandleFunc("GET /api/entries", s.handleEntries)
	s.mux.HandleFunc("POST /api/delete", s.handleDelete)
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "no such endpoint")
	})
	s.mux.Handle("/", s.assets())
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A DNS name that resolves to 127.0.0.1 would put another site in this
	// origin, so only answer to the loopback names.
	if !isLoopbackHost(r.Host) {
		writeError(w, http.StatusForbidden, "unexpected host")
		return
	}
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		h.Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(TokenHeader)), []byte(s.cfg.Token)) != 1 {
			writeError(w, http.StatusUnauthorized, "this page is from an earlier run. Open the link that maclean printed in your terminal")
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

func isLoopbackHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	return host == "localhost" || host == "127.0.0.1"
}

func (s *Server) assets() http.Handler {
	if _, err := fs.Stat(s.cfg.Assets, "index.html"); err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "This binary was built without the frontend. Run: make build", http.StatusServiceUnavailable)
		})
	}
	return http.FileServerFS(s.cfg.Assets)
}

type place struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func (s *Server) handleInfo(w http.ResponseWriter, _ *http.Request) {
	places := []place{}
	for _, p := range []place{
		{"Home", s.cfg.Home},
		{"Downloads", filepath.Join(s.cfg.Home, "Downloads")},
		{"App caches", filepath.Join(s.cfg.Home, "Library/Caches")},
		{"Applications", "/Applications"},
		{"Whole disk", "/"},
	} {
		if info, err := os.Stat(p.Path); err == nil && info.IsDir() {
			places = append(places, p)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"home":      s.cfg.Home,
		"startPath": s.cfg.StartPath,
		"autoScan":  s.cfg.AutoScan,
		"places":    places,
	})
}

type scanStatus struct {
	State     string `json:"state"`
	Root      string `json:"root"`
	Files     int64  `json:"files"`
	Bytes     int64  `json:"bytes"`
	Denied    int64  `json:"denied"`
	ElapsedMs int64  `json:"elapsedMs"`
	Error     string `json:"error"`
}

func (s *Server) handleScanStatus(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	writeJSON(w, http.StatusOK, s.status())
}

// status requires s.mu.
func (s *Server) status() scanStatus {
	st := scanStatus{
		State:     s.state,
		Root:      s.root,
		Files:     s.progress.Files.Load(),
		Bytes:     s.progress.Bytes.Load(),
		Denied:    s.progress.Denied.Load(),
		ElapsedMs: s.elapsed.Milliseconds(),
		Error:     s.scanErr,
	}
	switch s.state {
	case stateScanning:
		st.ElapsedMs = time.Since(s.started).Milliseconds()
	case stateReady: // Deletions change the totals.
		st.Files, st.Bytes = s.tree.Top.Files, s.tree.Top.Size
	}
	return st
}

func (s *Server) handleScanStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Path == "" {
		writeError(w, http.StatusBadRequest, "enter a folder to scan")
		return
	}
	root, err := scan.Canonical(req.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, describe(err, req.Path))
		return
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		writeError(w, http.StatusBadRequest, req.Path+" is not a folder")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deleting {
		writeError(w, http.StatusConflict, "wait for the deletion to finish")
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	progress := new(scan.Progress)
	s.state, s.root, s.tree, s.scanErr = stateScanning, root, nil, ""
	s.progress, s.started, s.cancel = progress, time.Now(), cancel
	go s.runScan(ctx, root, progress)
	writeJSON(w, http.StatusAccepted, s.status())
}

func (s *Server) runScan(ctx context.Context, root string, progress *scan.Progress) {
	tree, err := scan.Scan(ctx, root, progress)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.progress != progress || ctx.Err() != nil {
		return // Canceled or replaced by a newer scan.
	}
	s.cancel()
	s.cancel = nil
	s.elapsed = time.Since(s.started)
	if err != nil {
		s.state, s.scanErr = stateFailed, describe(err, root)
		return
	}
	s.state, s.tree = stateReady, tree
}

func (s *Server) handleScanCancel(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == stateScanning {
		s.cancel()
		s.cancel = nil
		s.state, s.root, s.progress = stateIdle, "", new(scan.Progress)
	}
	writeJSON(w, http.StatusOK, s.status())
}

func describe(err error, path string) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return path + " does not exist"
	case errors.Is(err, fs.ErrPermission):
		return path + " could not be read. Give your terminal Full Disk Access in System Settings > Privacy & Security"
	default:
		return err.Error()
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // Fails only if the client went away.
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
