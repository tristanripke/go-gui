package gui

import (
	"errors"
	"path/filepath"
	"strings"
)

// nativeFileDrag is the optional platform hook for initiating an
// OS-level file drag-out session carrying local filesystem paths to
// external applications (Explorer, Finder, Linux file managers).
type nativeFileDrag interface {
	StartFileDrag(paths []string) error
}

// StartFileDrag begins an OS-level drag-and-drop operation carrying
// local file paths out of the window into external applications. Call
// while handling a mouse-press or drag gesture.
//
// Each path is cleaned and resolved to an absolute path; empty entries
// and strings containing NUL bytes are dropped. Returns an error when
// no valid paths remain or when the active backend does not support OS
// file drag-out (errors.ErrUnsupported).
// exportaudit:keep — documented app API for OS file drag-out
func (w *Window) StartFileDrag(paths []string) error {
	if w == nil || w.destroyed.Load() {
		return errors.New("gui: StartFileDrag requires an active window")
	}
	cleaned, err := cleanFileDragPaths(paths)
	if err != nil {
		return err
	}
	np := w.NativePlatformBackend()
	if np == nil {
		return errors.ErrUnsupported
	}
	fd, ok := np.(nativeFileDrag)
	if !ok {
		return errors.ErrUnsupported
	}
	return fd.StartFileDrag(cleaned)
}

func cleanFileDragPaths(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, errors.New("gui: StartFileDrag requires at least one path")
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if p == "" || strings.ContainsRune(p, 0) {
			continue
		}
		if !filepath.IsAbs(p) {
			abs, err := filepath.Abs(p)
			if err != nil {
				continue
			}
			p = abs
		}
		out = append(out, filepath.Clean(p))
	}
	if len(out) == 0 {
		return nil, errors.New("gui: StartFileDrag received no valid file paths")
	}
	return out, nil
}
