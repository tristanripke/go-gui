package gui

import "testing"

func TestMouseHandlersStopWhenCallbackRebuildsLayout(t *testing.T) {
	t.Run("mouseDown stops sibling walk and skips same-shape OnClick", func(t *testing.T) {
		w := NewTestWindow(t, WindowCfg{Width: 400, Height: 100})
		var firstDown, firstClick, secondDown, secondClick int
		w.SetView(func(_ *Window) View {
			return Stack(ContainerCfg{
				Sizing:     FillFill,
				Padding:    NoPadding,
				SizeBorder: NoBorder,
				Content: []View{
					Column(ContainerCfg{
						ID:         "under",
						Sizing:     FillFill,
						Padding:    NoPadding,
						SizeBorder: NoBorder,
						OnMouseDown: func(_ EventCtx) {
							secondDown++
						},
						OnClick: func(_ EventCtx) {
							secondClick++
						},
					}),
					Column(ContainerCfg{
						ID:         "top",
						Sizing:     FillFill,
						Padding:    NoPadding,
						SizeBorder: NoBorder,
						OnMouseDown: func(ctx EventCtx) {
							firstDown++
							// Rebuild layout synchronously without consuming
							// the event; viewPass advances and pools recycle.
							ctx.Window.InvalidateLayout()
							ctx.Window.FrameFn()
						},
						OnClick: func(_ EventCtx) {
							firstClick++
						},
					}),
				},
			})
		})
		w.FrameFn()

		w.EventFn(&Event{
			Type:        EventMouseDown,
			MouseX:      50,
			MouseY:      50,
			MouseButton: MouseLeft,
		})

		if firstDown != 1 {
			t.Fatalf("top OnMouseDown = %d, want 1", firstDown)
		}
		if firstClick != 0 {
			t.Fatalf("top OnClick ran after viewPass advanced: got %d, want 0", firstClick)
		}
		if secondDown != 0 || secondClick != 0 {
			t.Fatalf("sibling ran on recycled layout: down=%d click=%d, want 0/0", secondDown, secondClick)
		}
	})

	t.Run("mouseMove stops sibling walk after viewPass advances", func(t *testing.T) {
		w := NewTestWindow(t, WindowCfg{Width: 400, Height: 100})
		var topMove, underMove int
		w.SetView(func(_ *Window) View {
			return Stack(ContainerCfg{
				Sizing:     FillFill,
				Padding:    NoPadding,
				SizeBorder: NoBorder,
				Content: []View{
					Column(ContainerCfg{
						ID:         "under",
						Sizing:     FillFill,
						Padding:    NoPadding,
						SizeBorder: NoBorder,
						OnMouseMove: func(_ EventCtx) {
							underMove++
						},
					}),
					Column(ContainerCfg{
						ID:         "top",
						Sizing:     FillFill,
						Padding:    NoPadding,
						SizeBorder: NoBorder,
						OnMouseMove: func(ctx EventCtx) {
							topMove++
							ctx.Window.InvalidateLayout()
							ctx.Window.FrameFn()
						},
					}),
				},
			})
		})
		w.FrameFn()

		w.EventFn(&Event{Type: EventMouseMove, MouseX: 50, MouseY: 50})

		if topMove != 1 || underMove != 0 {
			t.Fatalf("mouseMove counts: top=%d under=%d, want 1/0", topMove, underMove)
		}
	})

	t.Run("mouseUp stops sibling walk after viewPass advances", func(t *testing.T) {
		w := NewTestWindow(t, WindowCfg{Width: 400, Height: 100})
		var topUp, underUp int
		w.SetView(func(_ *Window) View {
			return Stack(ContainerCfg{
				Sizing:     FillFill,
				Padding:    NoPadding,
				SizeBorder: NoBorder,
				Content: []View{
					Column(ContainerCfg{
						ID:         "under",
						Sizing:     FillFill,
						Padding:    NoPadding,
						SizeBorder: NoBorder,
						OnMouseUp: func(_ EventCtx) {
							underUp++
						},
					}),
					Column(ContainerCfg{
						ID:         "top",
						Sizing:     FillFill,
						Padding:    NoPadding,
						SizeBorder: NoBorder,
						OnMouseUp: func(ctx EventCtx) {
							topUp++
							ctx.Window.InvalidateLayout()
							ctx.Window.FrameFn()
						},
					}),
				},
			})
		})
		w.FrameFn()

		w.EventFn(&Event{
			Type:        EventMouseUp,
			MouseX:      50,
			MouseY:      50,
			MouseButton: MouseLeft,
		})

		if topUp != 1 || underUp != 0 {
			t.Fatalf("mouseUp counts: top=%d under=%d, want 1/0", topUp, underUp)
		}
	})
}

func TestMouseCancelClearsPressDispatching(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 200, Height: 100})
	var ownerAfterCancel uint16
	w.SetView(func(_ *Window) View {
		return Column(ContainerCfg{
			ID:         "target",
			Sizing:     FillFill,
			Padding:    NoPadding,
			SizeBorder: NoBorder,
			OnMouseDown: func(ctx EventCtx) {
				if ctx.Window.viewState.pressDispatching == 0 {
					t.Error("expected pressDispatching != 0 during OnMouseDown")
				}
				ctx.Window.MouseCancel()
				if ctx.Window.viewState.pressDispatching != 0 {
					t.Errorf("pressDispatching after MouseCancel = %d, want 0",
						ctx.Window.viewState.pressDispatching)
				}
				ctx.Window.MouseLock(MouseLockCfg{
					MouseMove: func(_ EventCtx) {},
				})
				ownerAfterCancel = ctx.Window.viewState.mouseLockOwner
				ctx.Window.MouseUnlock()
			},
		})
	})
	w.FrameFn()

	w.EventFn(&Event{
		Type:        EventMouseDown,
		MouseX:      50,
		MouseY:      50,
		MouseButton: MouseLeft,
	})

	if ownerAfterCancel != 0 {
		t.Fatalf("mouseLockOwner after MouseCancel = %d, want 0 (no stale owner)", ownerAfterCancel)
	}
}
