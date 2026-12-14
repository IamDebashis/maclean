package scan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tempRoot(t *testing.T) string {
	t.Helper()
	root, err := Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func mustScan(t *testing.T, root string) *Tree {
	t.Helper()
	tree, err := Scan(context.Background(), root, new(Progress))
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func mustFind(t *testing.T, tree *Tree, path string) *Node {
	t.Helper()
	n, err := tree.Find(path)
	if err != nil {
		t.Fatalf("Find(%s): %v", path, err)
	}
	return n
}

func TestScanTotals(t *testing.T) {
	root := tempRoot(t)
	write(t, filepath.Join(root, "a/b/big"), 1<<20)
	write(t, filepath.Join(root, "a/small"), 10)
	if err := os.Link(filepath.Join(root, "a/b/big"), filepath.Join(root, "hardlink")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "a"), filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}

	tree := mustScan(t, root)
	if tree.Top.Files != 4 {
		t.Errorf("Files = %d, want 4", tree.Top.Files)
	}
	if got := tree.Top.Size; got < 1<<20 || got >= 2<<20 {
		t.Errorf("Size = %d, want the hard-linked 1 MiB counted once", got)
	}
	if n := mustFind(t, tree, filepath.Join(root, "loop")); n.Kind != KindSymlink || len(n.Children) != 0 {
		t.Errorf("symlink was followed: %+v", n)
	}
	big := filepath.Join(root, "a/b/big")
	if got := tree.Path(mustFind(t, tree, big)); got != big {
		t.Errorf("Path = %s, want %s", got, big)
	}
}

func TestScanUnreadable(t *testing.T) {
	root := tempRoot(t)
	locked := filepath.Join(root, "locked")
	if err := os.Mkdir(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	p := new(Progress)
	tree, err := Scan(context.Background(), root, p)
	if err != nil {
		t.Fatal(err)
	}
	if !mustFind(t, tree, locked).Denied || p.Denied.Load() != 1 {
		t.Error("the unreadable folder was not reported")
	}
	if _, err := Scan(context.Background(), locked, new(Progress)); !errors.Is(err, os.ErrPermission) {
		t.Errorf("err = %v, want a permission error", err)
	}
}

func TestScanCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, tempRoot(t), new(Progress)); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestRemoveAndReplace(t *testing.T) {
	root := tempRoot(t)
	write(t, filepath.Join(root, "a/b/one"), 100_000)
	write(t, filepath.Join(root, "a/b/two"), 200_000)
	write(t, filepath.Join(root, "keep"), 50_000)
	tree := mustScan(t, root)

	if err := os.Remove(filepath.Join(root, "a/b/one")); err != nil {
		t.Fatal(err)
	}
	fresh, err := Rescan(context.Background(), filepath.Join(root, "a/b"))
	if err != nil {
		t.Fatal(err)
	}
	tree.Replace(mustFind(t, tree, filepath.Join(root, "a/b")), fresh)
	if want := mustScan(t, root).Top; tree.Top.Size != want.Size || tree.Top.Files != want.Files {
		t.Errorf("after Replace: %d bytes in %d files, want %d in %d", tree.Top.Size, tree.Top.Files, want.Size, want.Files)
	}
	two := filepath.Join(root, "a/b/two")
	if got := tree.Path(mustFind(t, tree, two)); got != two {
		t.Errorf("Path after Replace = %s, want %s", got, two)
	}

	tree.Remove(mustFind(t, tree, filepath.Join(root, "a")))
	if tree.Top.Files != 1 || tree.Top.Size != tree.Top.Children[0].Size {
		t.Errorf("after Remove: %+v", tree.Top)
	}
}

func TestFindStaysInside(t *testing.T) {
	tree := mustScan(t, tempRoot(t))
	for _, path := range []string{"/", "relative", tree.Root + "/..", tree.Root + "x", filepath.Dir(tree.Root)} {
		if _, err := tree.Find(path); err == nil {
			t.Errorf("Find(%q) succeeded", path)
		}
	}
}

func TestCanonical(t *testing.T) {
	root := tempRoot(t)
	dir := filepath.Join(root, "MixedCase", "Inner")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	spellings := []string{dir, dir + "/", link, filepath.Join(root, "MixedCase/../MixedCase/Inner")}
	if _, err := os.Stat(strings.ToLower(dir)); err == nil { // Case-insensitive volume.
		spellings = append(spellings, filepath.Join(root, "mixedcase/INNER"))
	}
	for _, in := range spellings {
		if got, err := Canonical(in); err != nil || got != dir {
			t.Errorf("Canonical(%s) = %s, %v, want %s", in, got, err, dir)
		}
	}
	if got, err := Canonical("/System/Volumes/Data/Users"); err != nil || got != "/Users" {
		t.Errorf("Canonical(data volume) = %s, %v, want /Users", got, err)
	}
}
