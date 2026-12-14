// Package scan measures how much disk space a directory tree uses.
package scan

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

// Kind is the type of a filesystem entry.
type Kind uint8

const (
	KindFile Kind = iota
	KindDir
	KindSymlink
	KindOther
)

func (k Kind) String() string {
	switch k {
	case KindFile:
		return "file"
	case KindDir:
		return "dir"
	case KindSymlink:
		return "symlink"
	default:
		return "other"
	}
}

// Node is one file or directory in a scanned tree.
type Node struct {
	Name     string
	Parent   *Node
	Children []*Node
	Size     int64 // Bytes allocated on disk, including all descendants.
	Files    int64 // Number of non-directory entries in the subtree.
	ModTime  int64 // Unix seconds.
	Kind     Kind
	Denied   bool // The directory could not be read, so Size is incomplete.
	Cloud    bool // The content lives in iCloud and is not downloaded.
}

// Tree is the result of scanning Root.
type Tree struct {
	Root string
	Top  *Node
}

// ErrNotFound is returned for paths that are not part of the tree.
var ErrNotFound = errors.New("not part of the scanned folder")

// Find returns the node for an absolute path inside the tree.
func (t *Tree) Find(path string) (*Node, error) {
	rel, err := filepath.Rel(t.Root, path)
	if err != nil || !filepath.IsAbs(path) || rel == ".." || strings.HasPrefix(rel, "../") {
		return nil, ErrNotFound
	}
	n := t.Top
	if rel == "." {
		return n, nil
	}
	for name := range strings.SplitSeq(rel, "/") {
		i := slices.IndexFunc(n.Children, func(c *Node) bool { return c.Name == name })
		if i < 0 {
			return nil, ErrNotFound
		}
		n = n.Children[i]
	}
	return n, nil
}

// Path returns the absolute path of a node in the tree.
func (t *Tree) Path(n *Node) string {
	var parts []string
	for ; n.Parent != nil; n = n.Parent {
		parts = append(parts, n.Name)
	}
	parts = append(parts, t.Root)
	slices.Reverse(parts)
	return filepath.Join(parts...)
}

// Remove detaches a node and subtracts it from all of its ancestors.
func (t *Tree) Remove(n *Node) {
	p := n.Parent
	if p == nil {
		return
	}
	p.Children = slices.DeleteFunc(p.Children, func(c *Node) bool { return c == n })
	addToAncestors(n, -n.Size, -n.Files)
	n.Parent = nil
}

// Replace swaps the measurements of a node for those of a fresh scan of it.
func (t *Tree) Replace(old, fresh *Node) {
	addToAncestors(old, fresh.Size-old.Size, fresh.Files-old.Files)
	parent := old.Parent
	*old = *fresh
	old.Parent = parent
	for _, c := range old.Children {
		c.Parent = old
	}
}

func addToAncestors(n *Node, size, files int64) {
	for p := n.Parent; p != nil; p = p.Parent {
		p.Size += size
		p.Files += files
	}
}

// WalkFiles calls fn for every non-directory below n.
func WalkFiles(n *Node, fn func(*Node)) {
	for _, c := range n.Children {
		if c.Kind == KindDir {
			WalkFiles(c, fn)
		} else {
			fn(c)
		}
	}
}
