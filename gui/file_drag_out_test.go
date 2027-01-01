package gui

import (
	"errors"
	"path/filepath"
	"testing"
)

type stubFileDragPlatform struct {
	noopNativePlatform
	gotPaths []string
	err      error
}

func (s *stubFileDragPlatform) StartFileDrag(paths []string) error {
	s.gotPaths = append([]string(nil), paths...)
	return s.err
}

func TestStartFileDragValidationAndDispatch(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 200, Height: 200})

	if err := w.StartFileDrag(nil); err == nil {
		t.Fatal("expected error for empty paths")
	}
	if err := w.StartFileDrag([]string{"", "bad\x00path"}); err == nil {
		t.Fatal("expected error for invalid/NUL paths")
	}
	if err := w.StartFileDrag([]string{"README.md"}); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("nil platform err = %v, want ErrUnsupported", err)
	}

	plat := &stubFileDragPlatform{}
	w.SetNativePlatform(plat)

	if err := w.StartFileDrag([]string{"", "foo/bar.txt", "bad\x00name"}); err != nil {
		t.Fatalf("StartFileDrag: %v", err)
	}
	if len(plat.gotPaths) != 1 {
		t.Fatalf("got %d paths, want 1", len(plat.gotPaths))
	}
	if !filepath.IsAbs(plat.gotPaths[0]) {
		t.Fatalf("expected absolute path, got %q", plat.gotPaths[0])
	}

	var nilWin *Window
	if err := nilWin.StartFileDrag([]string{"README.md"}); err == nil {
		t.Fatal("expected error for nil window")
	}
	w.destroyed.Store(true)
	if err := w.StartFileDrag([]string{"README.md"}); err == nil {
		t.Fatal("expected error for destroyed window")
	}
}

func TestCleanFileDragPathsPreservesSpaces(t *testing.T) {
	dir := t.TempDir()
	leadAbs := filepath.Join(dir, " leading.txt")
	trailAbs := filepath.Join(dir, "trailing.txt ")
	bothAbs := filepath.Join(dir, " both spaces ")
	relLead := " rel-leading.txt"
	relTrail := "rel-trailing.txt "
	wantRelLead, err := filepath.Abs(relLead)
	if err != nil {
		t.Fatalf("filepath.Abs(%q): %v", relLead, err)
	}
	wantRelTrail, err := filepath.Abs(relTrail)
	if err != nil {
		t.Fatalf("filepath.Abs(%q): %v", relTrail, err)
	}

	got, err := cleanFileDragPaths([]string{"", leadAbs, "bad\x00path", trailAbs, bothAbs, relLead, relTrail})
	if err != nil {
		t.Fatalf("cleanFileDragPaths: %v", err)
	}
	want := []string{leadAbs, trailAbs, bothAbs, filepath.Clean(wantRelLead), filepath.Clean(wantRelTrail)}
	if len(got) != len(want) {
		t.Fatalf("got %d paths (%q), want %d (%q)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("path[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
