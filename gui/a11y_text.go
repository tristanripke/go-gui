package gui

import "strings"

// a11yTextPlatform is optionally implemented by native backends (such as
// Windows UI Automation) that support direct text value and selection updates.
type a11yTextPlatform interface {
	A11yInitText(setText func(index int, text string), setSel func(index, start, end int))
}

func inputA11YValue(cfg InputCfg, txt string, placeholderActive bool) string {
	if cfg.IsPassword || placeholderActive {
		return ""
	}
	return txt
}

func inputA11YSetter(hcfg *inputHandlerCfg, disabled bool) func(string, EventCtx) {
	if hcfg == nil || hcfg.ReadOnly || disabled || hcfg.OnTextChanged == nil {
		return nil
	}
	return func(next string, ctx EventCtx) {
		a11yApplyInputText(hcfg, next, ctx)
	}
}

func a11yStripLineBreaks(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, s)
}

func a11yApplyInputText(hcfg *inputHandlerCfg, next string, ctx EventCtx) {
	if ctx.Window == nil || ctx.Layout == nil || ctx.Layout.Shape == nil {
		return
	}
	if hcfg.ReadOnly || hcfg.OnTextChanged == nil || ctx.Layout.Shape.Disabled {
		return
	}
	oldText := inputTextFromLayout(ctx.Layout)
	id := ctx.Layout.Shape.idKey()

	if hcfg.Mode != InputMultiline {
		next = a11yStripLineBreaks(next)
	}

	caret := len(next)
	if mask := hcfg.CompiledMask; mask != nil {
		if next != "" {
			res := inputMaskInsert("", 0, 0, 0, next, mask)
			if !res.Changed && !res.accepted {
				playSoundCue(hcfg.cues.reject, ctx.Window)
				return
			}
			if !inputResultFits(oldText, res.Text, hcfg.budget()) {
				playSoundCue(hcfg.cues.reject, ctx.Window)
				return
			}
			next = res.Text
			caret = maskByteCaret(res)
		}
	} else if !inputResultFits(oldText, next, hcfg.budget()) {
		playSoundCue(hcfg.cues.reject, ctx.Window)
		return
	}

	if hcfg.preTextChange != nil {
		adjusted, ok := hcfg.preTextChange(oldText, next)
		if !ok {
			playSoundCue(hcfg.cues.reject, ctx.Window)
			return
		}
		if adjusted != next {
			next = capCallbackText(oldText, adjusted, hcfg.budget())
			caret = len(next)
		}
	}

	if next == oldText {
		return
	}

	if id != "" {
		is := inputStateOrDefault(id, ctx.Window)
		inputStoreState(id, ctx.Window, editCommit(is, oldText, next, caret, inputOpNone))
	}
	if ctx.Layout.Shape.a11Y != nil {
		if txt := inputTextShapeFromLayout(ctx.Layout); txt == nil || !txt.TC.textIsPassword {
			ctx.Layout.Shape.a11Y.Value = next
		}
	}
	resetBlinkCursorVisible(ctx.Window)
	hcfg.fireTextChanged(ctx.Layout, next, ctx.Window)
	if id != "" {
		inputScrollCursorIntoView(ctx.EffID(hcfg.scrollID), next, ctx.Layout, ctx.Window)
	}
	ctx.Window.markLayoutRefresh(refreshA11y)
}

func a11yLayoutText(l *Layout) string {
	if txt := inputTextShapeFromLayout(l); txt != nil {
		if txt.TC.textIsPassword || txt.TC.textIsPlaceholder {
			return ""
		}
		return txt.TC.Text
	}
	if l != nil && l.Shape != nil && l.Shape.a11Y != nil {
		return l.Shape.a11Y.Value
	}
	return ""
}

func a11ySetTextCallback(w *Window, index int, text string) {
	if index < 0 || index >= len(w.a11y.nodes) {
		return
	}
	l := a11yFindLayout(&w.layout, index)
	if l == nil || l.Shape == nil || l.Shape.Disabled {
		return
	}
	if l.Shape.A11YState.Has(AccessStateReadOnly) {
		return
	}
	if l.Shape.a11Y == nil || l.Shape.a11Y.SetValue == nil {
		return
	}
	l.Shape.a11Y.SetValue(text, EventCtx{Layout: l, Window: w})
}

func a11ySetSelectionCallback(w *Window, index, start, end int) {
	if index < 0 || index >= len(w.a11y.nodes) {
		return
	}
	l := a11yFindLayout(&w.layout, index)
	if l == nil || l.Shape == nil || l.Shape.Disabled {
		return
	}
	if l.Shape.A11YRole != AccessRoleTextField && l.Shape.A11YRole != AccessRoleTextArea {
		return
	}
	id := l.Shape.idKey()
	if id == "" {
		return
	}
	if start < 0 {
		start = 0
	}
	if end < 0 {
		end = 0
	}
	text := a11yLayoutText(l)
	startByte := runeToByteIndex(text, start)
	endByte := runeToByteIndex(text, end)
	if l.Shape.canTakeFocus() {
		w.viewState.pointerInput = false
		w.SetFocus(id)
	}
	is := inputStateOrDefault(id, w)
	is.CursorPos = endByte
	is.cursorOffset = -1
	if startByte == endByte {
		is.selectBeg = 0
		is.selectEnd = 0
	} else {
		is.selectBeg = uint32(startByte)
		is.selectEnd = uint32(endByte)
	}
	is.lastEditOp = inputOpNone
	inputStoreState(id, w, is)
	w.markLayoutRefresh(refreshA11y)
}

func a11yInputSelection(w *Window, s *Shape, value string) (int, int) {
	if w == nil || (s.A11YRole != AccessRoleTextField && s.A11YRole != AccessRoleTextArea) {
		return 0, 0
	}
	id := s.idKey()
	if id == "" || value == "" {
		return 0, 0
	}
	is := StateReadOr(w, nsInput, id, inputState{}).in(value)
	if is.selectBeg != is.selectEnd {
		return byteToRuneIndex(value, int(is.selectBeg)), byteToRuneIndex(value, int(is.selectEnd))
	}
	if is.CursorPos > 0 {
		c := byteToRuneIndex(value, is.CursorPos)
		return c, c
	}
	return 0, 0
}
