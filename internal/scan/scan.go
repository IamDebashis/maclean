package scan

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
)

// sfDataless marks files and folders whose content is only in iCloud. Reading
// such a folder would make macOS download it.
const sfDataless = 0x40000000

const dataVolume = "/System/Volumes/Data"

// Progress is updated while a scan runs and may be read at any time.
type Progress struct {
	Files  atomic.Int64
	Bytes  atomic.Int64
	Denied atomic.Int64 // Directories that could not be read.
}

type inode struct {
	dev int32
	ino uint64
}

type scanner struct {
	ctx      context.Context
	progress *Progress
	devices  map[int32]bool
	slots    chan struct{}

	mu    sync.Mutex
	links map[inode]bool // Hard-linked files that were already counted.
}

// Scan measures everything below root, which must be a canonical directory
// path (see Canonical). It does not follow symlinks or enter other volumes.
func Scan(ctx context.Context, root string, p *Progress) (*Tree, error) {
	top, err := scanNode(ctx, root, p)
	if err != nil {
		return nil, err
	}
	if top.Kind != KindDir {
		return nil, fmt.Errorf("%s is not a folder", root)
	}
	if top.Denied {
		return nil, fmt.Errorf("%s could not be read: %w", root, fs.ErrPermission)
	}
	return &Tree{Root: root, Top: top}, nil
}

// Rescan measures a single path again, after part of it was deleted.
func Rescan(ctx context.Context, path string) (*Node, error) {
	return scanNode(ctx, path, new(Progress))
}

func scanNode(ctx context.Context, path string, p *Progress) (*Node, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	s := &scanner{
		ctx:      ctx,
		progress: p,
		devices:  map[int32]bool{info.Sys().(*syscall.Stat_t).Dev: true},
		// Directory reads are I/O bound, so run more of them than CPUs.
		slots: make(chan struct{}, 4*runtime.NumCPU()),
		links: map[inode]bool{},
	}
	if path == "/" {
		// The startup disk is split into a read-only system volume and a data
		// volume that is stitched into it, e.g. at /Users.
		if data, err := os.Lstat(dataVolume); err == nil {
			s.devices[data.Sys().(*syscall.Stat_t).Dev] = true
		}
	}
	n := s.node(info)
	if n.Kind == KindDir {
		s.dir(n, path)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return n, nil
}

// node builds the node for one entry, without its children.
func (s *scanner) node(info fs.FileInfo) *Node {
	st := info.Sys().(*syscall.Stat_t)
	n := &Node{
		Name:    info.Name(),
		Size:    st.Blocks * 512,
		ModTime: info.ModTime().Unix(),
		Cloud:   st.Flags&sfDataless != 0,
	}
	switch mode := info.Mode(); {
	case mode.IsDir():
		n.Kind = KindDir
	case mode.IsRegular():
		n.Kind = KindFile
	case mode&fs.ModeSymlink != 0:
		n.Kind = KindSymlink
	default:
		n.Kind = KindOther
	}
	if n.Kind != KindDir {
		n.Files = 1
		if st.Nlink > 1 && !s.firstLink(inode{st.Dev, st.Ino}) {
			n.Size = 0
		}
		s.progress.Files.Add(1)
	}
	s.progress.Bytes.Add(n.Size)
	return n
}

func (s *scanner) firstLink(id inode) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.links[id] {
		return false
	}
	s.links[id] = true
	return true
}

// dir reads the children of n and adds their totals to it.
func (s *scanner) dir(n *Node, path string) {
	if n.Cloud || s.ctx.Err() != nil {
		return
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		n.Denied = true
		s.progress.Denied.Add(1)
		// ReadDir returns what it read before the error, so carry on.
	}
	n.Children = make([]*Node, 0, len(entries))
	var wg sync.WaitGroup
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue // Deleted since the directory was read.
		}
		childPath := filepath.Join(path, e.Name())
		if info.IsDir() && s.skip(childPath, info) {
			continue
		}
		c := s.node(info)
		c.Parent = n
		n.Children = append(n.Children, c)
		if c.Kind != KindDir {
			continue
		}
		select {
		case s.slots <- struct{}{}:
			wg.Go(func() {
				defer func() { <-s.slots }()
				s.dir(c, childPath)
			})
		default:
			s.dir(c, childPath)
		}
	}
	wg.Wait()
	for _, c := range n.Children {
		n.Size += c.Size
		n.Files += c.Files
	}
}

// skip reports whether a directory is on another volume. /System/Volumes is
// skipped too, because the data volume in it is already reachable from /.
func (s *scanner) skip(path string, info fs.FileInfo) bool {
	return path == "/System/Volumes" || !s.devices[info.Sys().(*syscall.Stat_t).Dev]
}
