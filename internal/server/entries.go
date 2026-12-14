package server

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/IamDebashis/maclean/internal/scan"
)

const (
	defaultLimit = 200
	maxLimit     = 10000
)

type entry struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Size      int64  `json:"size"`
	Files     int64  `json:"files"`
	Modified  int64  `json:"modified"`
	Denied    bool   `json:"denied"`
	Cloud     bool   `json:"cloud"`
	Protected string `json:"protected"` // Why it cannot be deleted, if so.
}

func (s *Server) entry(n *scan.Node) entry {
	path := s.tree.Path(n)
	protected := s.cfg.Remover.Guard.Protected(path)
	if n == s.tree.Top && protected == "" {
		protected = "The scanned folder itself"
	}
	name := n.Name
	if n == s.tree.Top {
		name = path
	}
	return entry{
		Path: path, Name: name, Kind: n.Kind.String(), Size: n.Size, Files: n.Files,
		Modified: n.ModTime, Denied: n.Denied, Cloud: n.Cloud, Protected: protected,
	}
}

// handleEntries lists the direct children of a folder (view=folder), or every
// file at any depth below it (view=files).
func (s *Server) handleEntries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	compare, ok := comparators[cmp.Or(q.Get("sort"), "size")]
	if !ok {
		writeError(w, http.StatusBadRequest, "unknown sort")
		return
	}
	if q.Get("order") != "asc" {
		ascending := compare
		compare = func(a, b *scan.Node) int { return ascending(b, a) }
	}
	limit := defaultLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = min(n, maxLimit)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.tree == nil {
		writeError(w, http.StatusConflict, "nothing has been scanned yet")
		return
	}
	parent, err := s.tree.Find(cmp.Or(q.Get("path"), s.tree.Root))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	top := topK{k: limit, compare: compare}
	filter := strings.ToLower(q.Get("q"))
	add := func(n *scan.Node) {
		if filter == "" || strings.Contains(strings.ToLower(n.Name), filter) {
			top.add(n)
		}
	}
	if q.Get("view") == "files" {
		scan.WalkFiles(parent, add)
	} else {
		for _, c := range parent.Children {
			add(c)
		}
	}

	entries := []entry{}
	for _, n := range top.result() {
		entries = append(entries, s.entry(n))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"parent":  s.entry(parent),
		"entries": entries,
		"total":   top.seen,
	})
}

var comparators = map[string]func(a, b *scan.Node) int{
	"size":     func(a, b *scan.Node) int { return cmp.Compare(a.Size, b.Size) },
	"files":    func(a, b *scan.Node) int { return cmp.Compare(a.Files, b.Files) },
	"modified": func(a, b *scan.Node) int { return cmp.Compare(a.ModTime, b.ModTime) },
	"name": func(a, b *scan.Node) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	},
}

// topK keeps the first k nodes in sort order, so that listing millions of
// files does not need to sort or hold all of them.
type topK struct {
	k       int
	compare func(a, b *scan.Node) int
	seen    int
	nodes   []*scan.Node
}

func (t *topK) add(n *scan.Node) {
	t.seen++
	t.nodes = append(t.nodes, n)
	if len(t.nodes) >= 2*t.k+1024 {
		t.trim()
	}
}

func (t *topK) trim() {
	slices.SortStableFunc(t.nodes, func(a, b *scan.Node) int {
		return cmp.Or(t.compare(a, b), strings.Compare(a.Name, b.Name))
	})
	t.nodes = t.nodes[:min(len(t.nodes), t.k)]
}

func (t *topK) result() []*scan.Node {
	t.trim()
	return t.nodes
}
