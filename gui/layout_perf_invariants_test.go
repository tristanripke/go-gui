package gui

import (
	"sync"
	"testing"
	"time"
)

type flagTestAnim struct {
	id      string
	stopped bool
}

func (a *flagTestAnim) ID() string                                             { return a.id }
func (a *flagTestAnim) RefreshKind() AnimationRefreshKind                      { return AnimationRefreshLayout }
func (a *flagTestAnim) IsStopped() bool                                        { return a.stopped }
func (a *flagTestAnim) SetStart(time.Time)                                     {}
func (a *flagTestAnim) Update(_ *Window, _ float32, _ *AnimationCommands) bool { return false }

func TestLayoutRotationSwapNilShape(t *testing.T) {
	// A nil Shape must not panic layoutRotationSwapDepth.
	root := &Layout{
		Children: []Layout{{Shape: &Shape{Wrap: true}}},
	}
	if flags := layoutRotationSwapFlags(root, nil); flags != 0 {
		t.Errorf("flags on nil-Shape root = %v, want 0", flags)
	}
}

func TestActiveLocaleTextDirConcurrent(t *testing.T) {
	saved := CurrentLocale()
	t.Cleanup(func() { SetLocale(saved) })

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range 200 {
			l := saved
			if i%2 == 0 {
				l.TextDir = TextDirRTL
			} else {
				l.TextDir = TextDirLTR
			}
			SetLocale(l)
		}
	}()
	go func() {
		defer wg.Done()
		for range 400 {
			d := activeTextDir()
			if d != TextDirLTR && d != TextDirRTL {
				t.Errorf("unexpected activeTextDir = %v", d)
				return
			}
		}
	}()
	wg.Wait()
}

func TestTransitionAtomicFlags(t *testing.T) {
	w := NewTestWindow(t, WindowCfg{Width: 400, Height: 300})

	if w.hasLayoutTransition.Load() || w.hasHeroTransition.Load() {
		t.Fatal("transition flags should start false")
	}

	lt := &flagTestAnim{id: layoutTransitionID}
	ht := &flagTestAnim{id: heroTransitionID}

	w.animMu.Lock()
	w.animationAddLocked(lt)
	w.animationAddLocked(ht)
	w.animMu.Unlock()

	if !w.hasLayoutTransition.Load() || !w.hasHeroTransition.Load() {
		t.Fatalf("flags after add = (%v, %v), want (true, true)",
			w.hasLayoutTransition.Load(), w.hasHeroTransition.Load())
	}

	w.AnimationRemove(layoutTransitionID)
	if w.hasLayoutTransition.Load() {
		t.Error("hasLayoutTransition should be false after AnimationRemove")
	}
	if !w.hasHeroTransition.Load() {
		t.Error("hasHeroTransition should still be true")
	}

	// Stopping via animationTick must also clear the atomic flag.
	ht.stopped = true
	var stopped []string
	var cmds []queuedCommand
	ac := AnimationCommands{inner: &cmds}
	w.animationTick(&ac, &stopped, 0.016)
	if w.hasHeroTransition.Load() {
		t.Error("hasHeroTransition should be false after animationTick removes stopped animation")
	}
}

func TestTreeFlagsMatchFeatures(t *testing.T) {
	empty := &Layout{Shape: &Shape{Axis: axisTopToBottom}}
	if got := layoutParentsFlags(empty, nil); got != 0 {
		t.Errorf("empty arrangeTreeFlags = %v, want 0", got)
	}
	if got := layoutRotationSwapFlags(empty, nil); got != 0 {
		t.Errorf("empty layoutTreeFlags = %v, want 0", got)
	}

	rich := &Layout{
		Shape: &Shape{Axis: axisTopToBottom},
		Children: []Layout{
			{Shape: &Shape{Float: true, focusOwner: "owner"}},
			{Shape: &Shape{events: &eventHandlers{OnHover: func(EventCtx) {}, OnMouseLeave: func(EventCtx) {}}}},
			{Shape: &Shape{Wrap: true, Overflow: true, shapeType: shapeText}},
			{Shape: &Shape{Scrollable: true, Disabled: true, events: &eventHandlers{AmendLayout: func(EventCtx) {}}}},
		},
	}

	gotArrange := layoutParentsFlags(rich, nil)
	wantArrange := arrangeHasFloat | arrangeHasFocusOwner | arrangeHasHover | arrangeHasMouseLeave
	if gotArrange != wantArrange {
		t.Errorf("arrangeTreeFlags = %v, want %v", gotArrange, wantArrange)
	}

	gotLayout := layoutRotationSwapFlags(rich, nil)
	wantLayout := treeHasWrap | treeHasOverflow | treeHasTextOrRTF | treeHasScrollable | treeHasDisabled | treeHasAmend
	if gotLayout != wantLayout {
		t.Errorf("layoutTreeFlags = %v, want %v", gotLayout, wantLayout)
	}
}
