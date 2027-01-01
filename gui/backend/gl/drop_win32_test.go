//go:build windows && !js

package gl

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestHandleDropFilesZeroHDrop(t *testing.T) {
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 400, Height: 300})
	b := &Backend{}
	b.plat.w = w
	// Must not panic or emit events when hdrop is 0.
	b.handleDropFiles(0)
	if b.plat.evt.Type != 0 {
		t.Fatalf("expected no event emitted, got %+v", b.plat.evt)
	}
}

func TestEmitFileDropDispatchesToOnFileDrop(t *testing.T) {
	var gotPath string
	var gotX, gotY float32
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 400, Height: 300})
	w.TestRender(func(_ *gui.Window) gui.View {
		return gui.Column(gui.ContainerCfg{
			ID:     "drop-zone",
			Sizing: gui.FillFill,
			OnFileDrop: func(ctx gui.EventCtx) {
				gotPath = ctx.Event.FilePath
				gotX = ctx.Event.MouseX
				gotY = ctx.Event.MouseY
			},
		})
	})
	b := &Backend{}
	b.plat.w = w

	b.emitFileDrop("", 10, 20)
	if gotPath != "" {
		t.Fatalf("expected empty path to be ignored, got %q", gotPath)
	}

	b.emitFileDrop(`C:\tmp\note.md`, 42.5, 18.25)
	if gotPath != `C:\tmp\note.md` || gotX != 42.5 || gotY != 18.25 {
		t.Fatalf("got (%q, %v, %v), want (%q, 42.5, 18.25)",
			gotPath, gotX, gotY, `C:\tmp\note.md`)
	}
}

func TestEarlyDropFilesBeforeAttachIsHandled(t *testing.T) {
	b := &Backend{}
	res, handled := b.routeMessage(wmDropFiles, 0, 0)
	if !handled || res != 0 {
		t.Fatalf("routeMessage(wmDropFiles) before attach = (%d, %v), want (0, true)", res, handled)
	}
}
