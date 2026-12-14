package server

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strings"

	"github.com/IamDebashis/maclean/internal/remove"
	"github.com/IamDebashis/maclean/internal/scan"
)

type deleteResult struct {
	Path  string `json:"path"`
	Size  int64  `json:"size"` // Bytes removed, also when only part of it was.
	Error string `json:"error"`
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode  remove.Mode `json:"mode"`
		Paths []string    `json:"paths"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Mode != remove.ModeTrash && req.Mode != remove.ModePermanent {
		writeError(w, http.StatusBadRequest, "mode must be trash or permanent")
		return
	}
	paths := outermost(req.Paths)
	if len(paths) == 0 {
		writeError(w, http.StatusBadRequest, "nothing selected")
		return
	}

	// Validate everything first, so a bad request deletes nothing.
	s.mu.Lock()
	if s.tree == nil || s.deleting {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, "wait for the running scan or deletion to finish")
		return
	}
	tree := s.tree
	nodes := make([]*scan.Node, len(paths))
	for i, path := range paths {
		n, err := tree.Find(path)
		if err == nil && n == tree.Top {
			err = errors.New("the scanned folder itself cannot be deleted")
		}
		if err != nil {
			s.mu.Unlock()
			writeError(w, http.StatusBadRequest, path+": "+err.Error())
			return
		}
		nodes[i] = n
		paths[i] = tree.Path(n)
	}
	// While this is set no scan or other deletion starts, so the tree stays
	// the same without holding the lock during slow disk work.
	s.deleting = true
	s.mu.Unlock()

	errs := s.cfg.Remover.Remove(req.Mode, paths)

	// A folder that failed may have been deleted in part, so measure it again.
	fresh := make([]*scan.Node, len(paths))
	gone := make([]bool, len(paths))
	for i, err := range errs {
		if err == nil {
			gone[i] = true
			continue
		}
		n, scanErr := scan.Rescan(context.Background(), paths[i])
		fresh[i] = n
		gone[i] = errors.Is(scanErr, fs.ErrNotExist)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleting = false
	results := make([]deleteResult, len(paths))
	for i, n := range nodes {
		res := deleteResult{Path: paths[i]}
		switch {
		case gone[i]:
			res.Size = n.Size
			tree.Remove(n)
		case fresh[i] != nil:
			res.Size = max(0, n.Size-fresh[i].Size)
			tree.Replace(n, fresh[i])
		}
		if errs[i] != nil && !gone[i] {
			res.Error = errs[i].Error()
		}
		results[i] = res
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results, "scan": s.status()})
}

// outermost drops duplicates and paths inside other selected folders.
func outermost(paths []string) []string {
	selected := make(map[string]bool, len(paths))
	for _, p := range paths {
		selected[p] = true
	}
	var out []string
	for p := range selected {
		if !hasSelectedParent(p, selected) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

func hasSelectedParent(path string, selected map[string]bool) bool {
	for i := strings.LastIndexByte(path, '/'); i > 0; i = strings.LastIndexByte(path[:i], '/') {
		if selected[path[:i]] {
			return true
		}
	}
	return false
}
