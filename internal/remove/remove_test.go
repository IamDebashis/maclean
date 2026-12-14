package remove

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestProtected(t *testing.T) {
	g := Guard{Home: "/Users/me"}
	protected := []string{
		"/", "/System", "/System/Library/x", "/usr", "/usr/bin/ls", "/usr/local", "/usr/local/bin",
		"/private", "/private/etc/hosts", "/private/var", "/private/tmp", "/Applications", "/Library",
		"/Library/Fonts", "/Users", "/Users/other", "/Volumes/Disk", "/opt",
		"/Users/me", "/Users/me/Documents", "/Users/me/Library", "/Users/me/Library/Caches",
		"/Users/me/Library/Keychains/login.keychain-db", "/Users/me/.Trash",
	}
	for _, path := range protected {
		if g.Protected(path) == "" {
			t.Errorf("%s is not protected", path)
		}
	}
	allowed := []string{
		"/Applications/Old.app", "/Library/Caches/x", "/usr/local/bin/tool", "/private/tmp/x",
		"/Volumes/Disk/x", "/opt/homebrew", "/Users/me/Documents/x", "/Users/me/Downloads/Library",
		"/Users/me/Library/Caches/x", "/Users/me/code", "/Users/me/.Trash/x",
	}
	for _, path := range allowed {
		if reason := g.Protected(path); reason != "" {
			t.Errorf("%s is protected: %s", path, reason)
		}
	}
}

func setup(t *testing.T) (*Remover, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// A stand-in for /usr/bin/trash, so tests leave the real Trash alone. It
	// moves items to $root/trashed and fails on names containing "stuck".
	script := `#!/bin/sh
for f in "$@"; do
  case "$f" in
    *stuck*) echo "x trash[1:2] # Error attempting to move $f to the trash folder, Error Domain=NSCocoaErrorDomain Code=513 \"You have no permission.\" UserInfo={}" >&2; code=5 ;;
    *) mv "$f" "` + root + `/trashed/" ;;
  esac
done
exit $code
`
	if err := os.Mkdir(filepath.Join(root, "trashed"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := filepath.Join(root, "trash.sh")
	if err := os.WriteFile(cmd, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r := New("/Users/nobody-here")
	r.TrashCommand = cmd
	return r, root
}

func write(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTrashReportsEachItem(t *testing.T) {
	r, root := setup(t)
	a, stuck, b := write(t, root+"/a b"), write(t, root+"/stuck"), write(t, root+"/b")
	errs := r.Remove(ModeTrash, []string{a, stuck, root + "/missing", "/usr/bin/ls", b})
	for _, i := range []int{0, 2, 4} {
		if errs[i] != nil {
			t.Errorf("errs[%d] = %v", i, errs[i])
		}
	}
	if errs[1] == nil || errs[1].Error() != "You have no permission." {
		t.Errorf("errs[1] = %v", errs[1])
	}
	if errs[3] == nil || !strings.HasPrefix(errs[3].Error(), "protected") {
		t.Errorf("errs[3] = %v", errs[3])
	}
	if exists(a) || exists(b) || !exists(stuck) || !exists(root+"/trashed/a b") {
		t.Error("the wrong items were moved")
	}
}

func TestPermanentDeletesReadOnlyFolders(t *testing.T) {
	r, root := setup(t)
	write(t, root+"/mod/pkg/file")
	if err := os.Chmod(root+"/mod/pkg", 0o555); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove(ModePermanent, []string{root + "/mod"})[0]; err != nil || exists(root+"/mod") {
		t.Errorf("err = %v", err)
	}
}

func TestPermanentNamesTheBlocker(t *testing.T) {
	r, root := setup(t)
	locked := write(t, root+"/dir/locked")
	if err := syscall.Chflags(locked, 2); err != nil { // UF_IMMUTABLE
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Chflags(locked, 0) })
	err := r.Remove(ModePermanent, []string{root + "/dir"})[0]
	if err == nil || err.Error() != "locked: no permission, or locked in Finder" {
		t.Errorf("err = %v", err)
	}
}

func TestPermanentDoesNotFollowSymlinks(t *testing.T) {
	r, root := setup(t)
	target := write(t, root+"/target/file")
	if err := os.MkdirAll(root+"/dir", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root+"/target", root+"/dir/link"); err != nil {
		t.Fatal(err)
	}
	// Through a symlinked parent: refused.
	if err := r.Remove(ModePermanent, []string{root + "/dir/link/file"})[0]; err == nil {
		t.Error("deleted through a symlinked folder")
	}
	// The folder holding the link: deleted, but not what the link points to.
	if err := r.Remove(ModePermanent, []string{root + "/dir"})[0]; err != nil {
		t.Error(err)
	}
	if !exists(target) {
		t.Error("the target of the symlink was deleted")
	}
}
