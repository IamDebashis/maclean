package scan

import (
	"os"
	"path/filepath"
	"strings"
)

// Canonical returns the one true spelling of an existing path: absolute,
// without symlinks, and with the upper and lower case used on disk. The
// deletion guard compares paths as strings, so "/users/me/library" must not
// slip past a rule for "/Users/me/Library".
func Canonical(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, path[1:])
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return "", err
	}
	// /System/Volumes/Data/Users and /Users are the same folder.
	if rest, ok := strings.CutPrefix(strings.ToLower(path), strings.ToLower(dataVolume)+"/"); ok {
		short := "/" + path[len(path)-len(rest):]
		if sameFile(short, path) {
			path = short
		}
	}
	if path == "/" {
		return path, nil
	}
	out := "/"
	for part := range strings.SplitSeq(path[1:], "/") {
		out = filepath.Join(out, nameOnDisk(out, part))
	}
	return out, nil
}

func nameOnDisk(dir, name string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return name
	}
	for _, e := range entries {
		if e.Name() == name {
			return name
		}
	}
	for _, e := range entries {
		// Firmlinks and hard links can share an inode under different names, so
		// the names have to be spelled alike as well.
		if strings.EqualFold(e.Name(), name) && sameFile(filepath.Join(dir, e.Name()), filepath.Join(dir, name)) {
			return e.Name()
		}
	}
	return name
}

func sameFile(a, b string) bool {
	ai, errA := os.Lstat(a)
	bi, errB := os.Lstat(b)
	return errA == nil && errB == nil && os.SameFile(ai, bi)
}
