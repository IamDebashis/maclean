// Package remove deletes files, with rules against deleting what macOS or the
// user's account cannot work without.
package remove

import (
	"path/filepath"
	"strings"
)

// Guard decides which paths may never be deleted. Paths have to be canonical.
type Guard struct {
	Home string
}

// Nothing in these folders may be deleted.
var systemTrees = []string{"/System", "/bin", "/sbin", "/usr", "/dev", "/private/etc", "/private/var/db"}

// Exceptions to systemTrees, which users do write to.
var userTrees = []string{"/usr/local"}

// The direct children of these folders may not be deleted, but whatever is
// inside those children may.
var keepChildren = []string{"/", "/Users", "/Library", "/Volumes", "/private", "/private/var", "/usr/local"}

var homeFolders = []string{
	".Trash", ".ssh", "Applications", "Desktop", "Documents", "Downloads",
	"Library", "Movies", "Music", "Pictures", "Public",
}

// Protected returns why a path may not be deleted, or "" if it may.
func (g Guard) Protected(path string) string {
	const system = "Part of macOS"
	if within(path, g.Home) && path != g.Home {
		return g.protectedInHome(path)
	}
	if within(g.Home, path) {
		return "Contains your home folder"
	}
	for _, dir := range systemTrees {
		if within(path, dir) && !withinAny(path, userTrees) {
			return system
		}
		if within(dir, path) {
			return system
		}
	}
	for _, dir := range userTrees {
		if path == dir {
			return system
		}
	}
	parent := filepath.Dir(path)
	for _, dir := range keepChildren {
		if path == dir || parent == dir {
			return system
		}
	}
	return ""
}

func (g Guard) protectedInHome(path string) string {
	library := filepath.Join(g.Home, "Library")
	if within(path, filepath.Join(library, "Keychains")) {
		return "Holds your passwords"
	}
	if filepath.Dir(path) == library {
		return "Standard Library folder. You can delete what is inside it"
	}
	for _, name := range homeFolders {
		if path == filepath.Join(g.Home, name) {
			return "Standard home folder. You can delete what is inside it"
		}
	}
	return ""
}

// within reports whether path is dir or somewhere below it.
func within(path, dir string) bool {
	return path == dir || dir == "/" || strings.HasPrefix(path, dir+"/")
}

func withinAny(path string, dirs []string) bool {
	for _, dir := range dirs {
		if within(path, dir) {
			return true
		}
	}
	return false
}
