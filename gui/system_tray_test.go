package gui

import "testing"

func TestAppSystemTrayOnClickAtQueuedToMainWindow(t *testing.T) {
	mp := &mockAppPlatform{}
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})
	w.SetNativePlatform(mp)
	app := NewApp()
	app.Register(1, w)

	var got TrayClickEvent
	h, err := app.SetSystemTray(SystemTrayCfg{
		Tooltip: "Tray",
		OnClickAt: func(ev TrayClickEvent) {
			got = ev
		},
	})
	if err != nil {
		t.Fatalf("SetSystemTray: %v", err)
	}
	cfg := mp.trayCfgs[h.id]
	if cfg.OnClickAt == nil {
		t.Fatal("expected wrapped OnClickAt on platform cfg")
	}

	// Firing from a backend thread queues onto the main window.
	want := TrayClickEvent{X: 1200, Y: 1040, HasPos: true, Button: MouseLeft}
	cfg.OnClickAt(want)
	if got.HasPos {
		t.Fatal("expected OnClickAt to be queued, not run synchronously before flush")
	}
	w.flushCommands()
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	// UpdateSystemTray must also wrap replacement OnAction and OnClickAt.
	var updated TrayClickEvent
	var updatedAction string
	app.UpdateSystemTray(h, SystemTrayCfg{
		Tooltip: "Tray2",
		OnAction: func(id string) {
			updatedAction = id
		},
		OnClickAt: func(ev TrayClickEvent) {
			updated = ev
		},
	})
	want2 := TrayClickEvent{X: 640, Y: 20, HasPos: true, Button: MouseMiddle}
	mp.trayCfgs[h.id].OnClickAt(want2)
	mp.trayCfgs[h.id].OnAction("open")
	if updatedAction != "" {
		t.Fatal("expected updated OnAction to be queued, not run synchronously before flush")
	}
	w.flushCommands()
	if updated != want2 {
		t.Fatalf("updated got %+v, want %+v", updated, want2)
	}
	if updatedAction != "open" {
		t.Fatalf("updatedAction = %q, want %q", updatedAction, "open")
	}
}
