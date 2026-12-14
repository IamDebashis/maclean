package remove

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Mode is how items are deleted.
type Mode string

const (
	ModeTrash     Mode = "trash"
	ModePermanent Mode = "permanent"
)

// trashBatch keeps the command line well below the system's length limit.
const trashBatch = 100

// Remover deletes files and folders.
type Remover struct {
	Guard Guard
	// TrashCommand moves the paths in its arguments to the Trash. It ships
	// with macOS 15 and later.
	TrashCommand string
}

// New returns a Remover for the current user's home folder.
func New(home string) *Remover {
	return &Remover{Guard: Guard{Home: home}, TrashCommand: "/usr/bin/trash"}
}

// Remove deletes the given canonical paths and returns one error per path, nil
// where the path is gone. A failure does not stop the others.
func (r *Remover) Remove(mode Mode, paths []string) []error {
	errs := make([]error, len(paths))
	var ready []int
	for i, path := range paths {
		if errs[i] = r.check(mode, path); errs[i] == nil {
			ready = append(ready, i)
		}
	}
	if mode == ModePermanent {
		for _, i := range ready {
			errs[i] = readable(removeAll(paths[i]), paths[i])
		}
		return errs
	}
	for batch := range slices.Chunk(ready, trashBatch) {
		r.trash(paths, errs, batch)
	}
	return errs
}

// removeAll deletes a path, including read-only folders inside it such as the
// ones in the Go module cache, which os.RemoveAll alone cannot empty.
func removeAll(path string) error {
	err := os.RemoveAll(path)
	if !errors.Is(err, fs.ErrPermission) {
		return err
	}
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			if info, err := d.Info(); err == nil && info.Mode().Perm()&0o700 != 0o700 {
				_ = os.Chmod(p, info.Mode().Perm()|0o700)
			}
		}
		return nil
	})
	return os.RemoveAll(path)
}

// readable turns "unlinkat /long/path/x: operation not permitted" into a
// message that names the item inside root that blocked the deletion.
func readable(err error, root string) error {
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) {
		return err
	}
	reason := pathErr.Err
	if errors.Is(reason, fs.ErrPermission) {
		reason = errors.New("no permission, or locked in Finder")
	}
	if rel, relErr := filepath.Rel(root, pathErr.Path); relErr == nil && rel != "." {
		return fmt.Errorf("%s: %w", rel, reason)
	}
	return reason
}

func (r *Remover) check(mode Mode, path string) error {
	if reason := r.Guard.Protected(path); reason != "" {
		return fmt.Errorf("protected: %s", reason)
	}
	// The scan never follows symlinks. If a parent has become one since, the
	// path now leads somewhere the user has not seen.
	parent := filepath.Dir(path)
	if real, err := filepath.EvalSymlinks(parent); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // Already gone, which is what was asked for.
		}
		return err
	} else if real != parent {
		return errors.New("the folder was moved since the scan. Scan again")
	}
	if mode == ModeTrash && within(path, filepath.Join(r.Guard.Home, ".Trash")) {
		return errors.New("already in the Trash. Delete it permanently instead")
	}
	return nil
}

func (r *Remover) trash(paths []string, errs []error, batch []int) {
	var args []string
	var sent []int
	for _, i := range batch {
		if exists(paths[i]) {
			args = append(args, paths[i])
			sent = append(sent, i)
		}
	}
	if len(args) == 0 {
		return
	}
	// The exit code covers the whole batch, so look at the disk to learn which
	// items were moved.
	out, err := exec.Command(r.TrashCommand, args...).CombinedOutput()
	for _, i := range sent {
		if !exists(paths[i]) {
			continue
		}
		switch reason := trashReason(string(out), paths[i]); {
		case reason != "":
			errs[i] = errors.New(reason)
		case err != nil:
			errs[i] = fmt.Errorf("could not move to the Trash: %w", err)
		default:
			errs[i] = errors.New("could not move to the Trash")
		}
	}
}

var nsErrorText = regexp.MustCompile(`Code=-?\d+ "([^"]+)"`)

// trashReason finds the readable part of the NSError logged for a path.
func trashReason(out, path string) string {
	for line := range strings.Lines(out) {
		if strings.Contains(line, " move "+path+" to ") {
			if m := nsErrorText.FindStringSubmatch(line); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}
