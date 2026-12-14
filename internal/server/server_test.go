package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/IamDebashis/maclean/internal/remove"
	"github.com/IamDebashis/maclean/internal/scan"
)

type listing struct {
	Parent  entry   `json:"parent"`
	Entries []entry `json:"entries"`
	Total   int     `json:"total"`
}

type client struct {
	t *testing.T
	h http.Handler
}

func (c client) do(method, target string, body, out any) int {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			c.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:1234"+target, &buf)
	req.Header.Set(TokenHeader, "secret")
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			c.t.Fatalf("%s %s: %v in %s", method, target, err, rec.Body)
		}
	}
	return rec.Code
}

func (c client) scan(path string) scanStatus {
	c.t.Helper()
	if code := c.do("POST", "/api/scan", map[string]string{"path": path}, nil); code != http.StatusAccepted {
		c.t.Fatalf("starting the scan: status %d", code)
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		var st scanStatus
		c.do("GET", "/api/scan", nil, &st)
		if st.State != stateScanning {
			return st
		}
	}
	c.t.Fatal("the scan did not finish")
	return scanStatus{}
}

func setup(t *testing.T) (client, string) {
	t.Helper()
	root, err := scan.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, size := range map[string]int{"a/big": 400_000, "a/mid": 200_000, "b/mid2": 100_000, "tiny": 10} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return client{t, New(Config{
		Token:   "secret",
		Assets:  fstest.MapFS{"index.html": {Data: []byte("hello")}},
		Remover: remove.New("/Users/nobody-here"),
	})}, root
}

func names(entries []entry) []string {
	out := []string{}
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

func expectNames(t *testing.T, got []entry, want ...string) {
	t.Helper()
	g, _ := json.Marshal(names(got))
	w, _ := json.Marshal(want)
	if string(g) != string(w) {
		t.Errorf("got %s, want %s", g, w)
	}
}

func TestAccessControl(t *testing.T) {
	c, _ := setup(t)
	for _, tc := range []struct {
		url, token string
		want       int
	}{
		{"http://127.0.0.1:1/api/scan", "secret", http.StatusOK},
		{"http://localhost:1/api/scan", "secret", http.StatusOK},
		{"http://127.0.0.1:1/api/scan", "", http.StatusUnauthorized},
		{"http://127.0.0.1:1/api/scan", "wrong", http.StatusUnauthorized},
		{"http://evil.example/api/scan", "secret", http.StatusForbidden},
		{"http://127.0.0.1:1/", "", http.StatusOK},
	} {
		req := httptest.NewRequest("GET", tc.url, nil)
		req.Header.Set(TokenHeader, tc.token)
		rec := httptest.NewRecorder()
		c.h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("GET %s with token %q: %d, want %d", tc.url, tc.token, rec.Code, tc.want)
		}
	}
}

func TestEntries(t *testing.T) {
	c, root := setup(t)
	if code := c.do("GET", "/api/entries", nil, nil); code != http.StatusConflict {
		t.Errorf("before a scan: status %d", code)
	}
	if st := c.scan(root); st.State != stateReady || st.Files != 4 {
		t.Fatalf("scan: %+v", st)
	}
	var l listing
	c.do("GET", "/api/entries", nil, &l)
	expectNames(t, l.Entries, "a", "b", "tiny")
	if l.Parent.Protected == "" {
		t.Error("the scanned folder itself can be selected")
	}
	c.do("GET", "/api/entries?sort=name&order=desc", nil, &l)
	expectNames(t, l.Entries, "tiny", "b", "a")
	c.do("GET", "/api/entries?view=files&limit=2", nil, &l)
	expectNames(t, l.Entries, "big", "mid")
	if l.Total != 4 {
		t.Errorf("Total = %d, want 4", l.Total)
	}
	c.do("GET", "/api/entries?view=files&q=MID", nil, &l)
	expectNames(t, l.Entries, "mid", "mid2")
	if code := c.do("GET", "/api/entries?path=/etc", nil, nil); code != http.StatusNotFound {
		t.Errorf("outside the scan: status %d", code)
	}
}

func TestDelete(t *testing.T) {
	c, root := setup(t)
	before := c.scan(root)

	// One bad path means nothing is deleted.
	for _, bad := range []string{"/etc/hosts", root, root + "/../x"} {
		body := map[string]any{"mode": "permanent", "paths": []string{root + "/tiny", bad}}
		if code := c.do("POST", "/api/delete", body, nil); code != http.StatusBadRequest {
			t.Errorf("deleting %s: status %d", bad, code)
		}
	}
	if code := c.do("POST", "/api/delete", map[string]any{"paths": []string{root + "/tiny"}}, nil); code != http.StatusBadRequest {
		t.Errorf("without a mode: status %d", code)
	}
	if _, err := os.Stat(root + "/tiny"); err != nil {
		t.Fatal("a rejected request deleted a file")
	}

	var res struct {
		Results []deleteResult `json:"results"`
		Scan    scanStatus     `json:"scan"`
	}
	body := map[string]any{"mode": "permanent", "paths": []string{root + "/a/big", root + "/a", root + "/tiny"}}
	if code := c.do("POST", "/api/delete", body, &res); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if len(res.Results) != 2 {
		t.Fatalf("results = %+v, want the nested path folded into its folder", res.Results)
	}
	freed := int64(0)
	for _, r := range res.Results {
		if r.Error != "" {
			t.Errorf("%s: %s", r.Path, r.Error)
		}
		freed += r.Size
	}
	if res.Scan.Files != 1 || res.Scan.Bytes != before.Bytes-freed {
		t.Errorf("totals after deleting: %+v", res.Scan)
	}
	var l listing
	c.do("GET", "/api/entries", nil, &l)
	expectNames(t, l.Entries, "b")
	if _, err := os.Stat(root + "/a"); !os.IsNotExist(err) {
		t.Error("a still exists")
	}
}

func TestScanErrors(t *testing.T) {
	c, root := setup(t)
	for _, path := range []string{"", root + "/missing", root + "/tiny"} {
		if code := c.do("POST", "/api/scan", map[string]string{"path": path}, nil); code != http.StatusBadRequest {
			t.Errorf("scanning %q: status %d", path, code)
		}
	}
}
