package app

import (
	"testing"

	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/core/dialog"
	"github.com/gogpu/ui/core/dropdown"
	"github.com/gogpu/ui/core/slider"
	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/gesture"
	"github.com/gogpu/ui/overlay"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"
)

// Issue #301: widgets inside dialog.Content (dropdown, textfield, button,
// slider, ...) must be interactive while the dialog overlay is open: pointer,
// wheel, hover and keyboard events reach the content, its focusables join the
// tab order, and background widgets stop receiving input behind the modal
// barrier.

const (
	dialogTestWinW = 800
	dialogTestWinH = 600
)

// dialogTestRoot is a minimal window root that hosts absolutely positioned
// widgets (e.g. a background button) and dispatches events to them.
type dialogTestRoot struct {
	widget.WidgetBase
	children []widget.Widget
}

func newDialogTestRoot() *dialogTestRoot {
	r := &dialogTestRoot{}
	r.SetVisible(true)
	r.SetEnabled(true)
	r.SetBounds(geometry.NewRect(0, 0, dialogTestWinW, dialogTestWinH))
	r.SetScreenOrigin(geometry.Pt(0, 0))
	return r
}

func (r *dialogTestRoot) add(kid widget.Widget) {
	r.children = append(r.children, kid)
}

func (r *dialogTestRoot) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	return c.Constrain(geometry.Sz(dialogTestWinW, dialogTestWinH))
}

func (r *dialogTestRoot) Draw(ctx widget.Context, canvas widget.Canvas) {
	for _, kid := range r.children {
		widget.StampScreenOrigin(kid, canvas)
		kid.Draw(ctx, canvas)
	}
}

func (r *dialogTestRoot) Event(ctx widget.Context, e event.Event) bool {
	for i := len(r.children) - 1; i >= 0; i-- {
		kid := r.children[i]
		if me, ok := e.(*event.MouseEvent); ok {
			if b, ok2 := kid.(interface{ Bounds() geometry.Rect }); ok2 && !b.Bounds().Contains(me.Position) {
				continue
			}
		}
		if we, ok := e.(*event.WheelEvent); ok {
			if b, ok2 := kid.(interface{ Bounds() geometry.Rect }); ok2 && !b.Bounds().Contains(we.Position) {
				continue
			}
		}
		if kid.Event(ctx, e) {
			return true
		}
	}
	return false
}

func (r *dialogTestRoot) Children() []widget.Widget {
	return r.children
}

func newDialogTestWindow(t *testing.T, setupRoot func(*dialogTestRoot)) *Window {
	t.Helper()
	uiApp := New()
	win := uiApp.Window()
	win.HandleResize(dialogTestWinW, dialogTestWinH)
	root := newDialogTestRoot()
	if setupRoot != nil {
		setupRoot(root)
	}
	win.SetRoot(root)
	win.Frame()
	return win
}

// showTestDialog opens a dialog with the content and actions, runs the layout
// pass and draws once so overlay content gets bounds and stamped ScreenOrigin.
func showTestDialog(win *Window, d *dialog.Widget) {
	d.Show(win.Context())
	win.Frame()
	win.DrawTo(&uitest.MockCanvas{})
}

func newTestDialog(content widget.Widget, actions ...dialog.Action) *dialog.Widget {
	opts := []dialog.Option{dialog.Title("Test Dialog")}
	if content != nil {
		opts = append(opts, dialog.Content(content))
	}
	if len(actions) > 0 {
		opts = append(opts, dialog.Actions(actions...))
	}
	return dialog.New(opts...)
}

func rectCenterOf(r geometry.Rect) geometry.Point {
	return geometry.Pt(r.Min.X+r.Width()/2, r.Min.Y+r.Height()/2)
}

func screenBoundsOf(t *testing.T, w widget.Widget) geometry.Rect {
	t.Helper()
	sb, ok := w.(interface{ ScreenBounds() geometry.Rect })
	if !ok {
		t.Fatalf("%T does not expose ScreenBounds", w)
	}
	return sb.ScreenBounds()
}

func pointerDownAt(win *Window, pos geometry.Point) {
	win.HandlePointerEvent(&gesture.PointerEvent{
		Base:           event.NewBase(event.TypeMouse, event.ModNone),
		EventType:      gesture.PointerDown,
		PointerID:      1,
		PointerType:    gesture.PointerTypeMouse,
		Position:       pos,
		GlobalPosition: pos,
		Button:         event.ButtonLeft,
		Buttons:        event.ButtonStateLeft,
	})
}

func pointerMoveAt(win *Window, pos geometry.Point, buttons event.ButtonState) {
	win.HandlePointerEvent(&gesture.PointerEvent{
		Base:           event.NewBase(event.TypeMouse, event.ModNone),
		EventType:      gesture.PointerMove,
		PointerID:      1,
		PointerType:    gesture.PointerTypeMouse,
		Position:       pos,
		GlobalPosition: pos,
		Button:         event.ButtonNone,
		Buttons:        buttons,
	})
}

func pointerUpAt(win *Window, pos geometry.Point) {
	win.HandlePointerEvent(&gesture.PointerEvent{
		Base:           event.NewBase(event.TypeMouse, event.ModNone),
		EventType:      gesture.PointerUp,
		PointerID:      1,
		PointerType:    gesture.PointerTypeMouse,
		Position:       pos,
		GlobalPosition: pos,
		Button:         event.ButtonLeft,
	})
}

func keyPressAt(win *Window, key event.Key, mods event.Modifiers) {
	win.HandleEvent(event.NewKeyEvent(event.KeyPress, key, 0, mods))
}

func keyReleaseAt(win *Window, key event.Key, mods event.Modifiers) {
	win.HandleEvent(event.NewKeyEvent(event.KeyRelease, key, 0, mods))
}

func typeRuneAt(win *Window, r rune) {
	win.HandleEvent(event.NewKeyEvent(event.KeyPress, event.KeyUnknown, r, event.ModNone))
}

// dialogContentProbe is a leaf content widget that records wheel and key
// events delivered to it.
type dialogContentProbe struct {
	widget.WidgetBase
	wheels []*event.WheelEvent
	keys   []event.Key
}

func newDialogContentProbe() *dialogContentProbe {
	p := &dialogContentProbe{}
	p.SetVisible(true)
	p.SetEnabled(true)
	return p
}

func (p *dialogContentProbe) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	return c.Constrain(geometry.Sz(220, 80))
}

func (p *dialogContentProbe) Draw(_ widget.Context, _ widget.Canvas) {}

func (p *dialogContentProbe) Event(_ widget.Context, e event.Event) bool {
	switch ev := e.(type) {
	case *event.WheelEvent:
		p.wheels = append(p.wheels, ev)
		return true
	case *event.KeyEvent:
		p.keys = append(p.keys, ev.Key)
		return true
	default:
		return false
	}
}

func (p *dialogContentProbe) Children() []widget.Widget { return nil }

// compile-time check that the probe is a widget.
var _ widget.Widget = (*dialogContentProbe)(nil)

// --- Issue repro: dropdown + textfield inside dialog.Content ---

func TestDialogContent_DropdownOpensAndSelects(t *testing.T) {
	selected := -1
	var selectedValue string
	dd := dropdown.New(
		dropdown.Items("One", "Two", "Three"),
		dropdown.OnChange(func(index int, value string) {
			selected = index
			selectedValue = value
		}),
	)
	content := primitives.VBox(dd)

	win := newDialogTestWindow(t, nil)
	d := newTestDialog(content, dialog.Action{Label: "OK", Default: true})
	showTestDialog(win, d)

	ddBounds := screenBoundsOf(t, dd)
	if ddBounds.IsEmpty() {
		t.Fatalf("dropdown inside dialog.Content has empty ScreenBounds: content was not laid out and stamped")
	}

	clickAt(win, rectCenterOf(ddBounds))
	if !dd.IsOpen() {
		t.Fatalf("clicking the dropdown inside dialog.Content did not open its menu (overlays=%d)", win.OverlayCount())
	}
	if win.OverlayCount() != 2 {
		t.Fatalf("overlay count = %d, want 2 (dialog + dropdown menu)", win.OverlayCount())
	}

	// Layout and draw again so the menu overlay picks up its screen origin.
	win.Frame()
	win.DrawTo(&uitest.MockCanvas{})

	top := win.Overlays().Top()
	cp, ok := top.(interface{ Content() widget.Widget })
	if !ok {
		t.Fatalf("top overlay %T does not expose Content()", top)
	}
	menu := cp.Content()
	menuBounder, ok := menu.(interface{ Bounds() geometry.Rect })
	if !ok {
		t.Fatalf("dropdown menu %T does not expose Bounds()", menu)
	}
	mb := menuBounder.Bounds()
	if mb.IsEmpty() {
		t.Fatalf("dropdown menu has empty bounds")
	}
	// Row 1 ("Two"): item height is 40px.
	itemPos := geometry.Pt(mb.Min.X+mb.Width()/2, mb.Min.Y+1*40+20)

	clickAt(win, itemPos)

	if selected != 1 || selectedValue != "Two" {
		t.Errorf("selection = (%d, %q), want (1, %q)", selected, selectedValue, "Two")
	}
	if dd.IsOpen() {
		t.Error("dropdown menu should close after selecting an item")
	}
	if !d.IsOpen() {
		t.Error("dialog should stay open after selecting a dropdown item")
	}
	if win.OverlayCount() != 1 {
		t.Errorf("overlay count = %d after selection, want 1 (dialog only)", win.OverlayCount())
	}
}

func TestDialogContent_TextFieldAcceptsClickAndTyping(t *testing.T) {
	tf := textfield.New(textfield.Placeholder("Name"))
	content := primitives.VBox(primitives.Text("Enter your name:"), tf)

	win := newDialogTestWindow(t, nil)
	d := newTestDialog(content, dialog.Action{Label: "Cancel"}, dialog.Action{Label: "OK", Default: true})
	showTestDialog(win, d)

	tfBounds := screenBoundsOf(t, tf)
	if tfBounds.IsEmpty() {
		t.Fatalf("textfield inside dialog.Content has empty ScreenBounds: content was not laid out and stamped")
	}

	clickAt(win, rectCenterOf(tfBounds))
	if got := win.Context().FocusedWidget(); got != tf {
		t.Fatalf("focused widget after clicking textfield = %T, want *textfield.Widget", got)
	}
	if !tf.IsFocused() {
		t.Error("textfield IsFocused() = false after click")
	}

	typeRuneAt(win, 'h')
	typeRuneAt(win, 'i')

	if got := tf.Text(); got != "hi" {
		t.Errorf("textfield text = %q, want %q", got, "hi")
	}
	if !d.IsOpen() {
		t.Error("dialog should stay open while typing in its content")
	}
}

// --- Hover, cursor, wheel ---

func TestDialogContent_HoverReachesContentWidgets(t *testing.T) {
	btn := button.New(button.TextOpt("Apply"))
	content := primitives.VBox(btn)

	win := newDialogTestWindow(t, nil)
	showTestDialog(win, newTestDialog(content, dialog.Action{Label: "OK", Default: true}))

	pos := rectCenterOf(screenBoundsOf(t, btn))
	win.HandleEvent(event.NewMouseEvent(
		event.MouseMove, event.ButtonNone, 0, pos, pos, event.ModNone,
	))

	if win.HoveredWidget() != btn {
		t.Fatalf("HoveredWidget = %T, want content button", win.HoveredWidget())
	}
	if got := win.Context().Cursor(); got != widget.CursorPointer {
		t.Errorf("cursor = %v, want CursorPointer (set by button MouseEnter)", got)
	}

	// Moving over the backdrop leaves the content button.
	backdrop := geometry.Pt(5, 5)
	win.HandleEvent(event.NewMouseEvent(
		event.MouseMove, event.ButtonNone, 0, backdrop, backdrop, event.ModNone,
	))
	if win.HoveredWidget() == btn {
		t.Error("content button stays hovered while pointer is over the backdrop")
	}
}

func TestDialogContent_WheelReachesContent(t *testing.T) {
	probe := newDialogContentProbe()
	win := newDialogTestWindow(t, nil)
	showTestDialog(win, newTestDialog(probe, dialog.Action{Label: "OK", Default: true}))

	pos := rectCenterOf(screenBoundsOf(t, probe))
	win.HandleEvent(event.NewWheelEvent(geometry.Pt(0, -1), pos, pos, event.ModNone))

	if len(probe.wheels) != 1 {
		t.Fatalf("content received %d wheel events, want 1", len(probe.wheels))
	}
	if len(probe.wheels) == 1 && probe.wheels[0].Delta.Y != -1 {
		t.Errorf("wheel delta Y = %v, want -1", probe.wheels[0].Delta.Y)
	}
}

// --- Modal barrier: background input is blocked ---

func TestDialogContent_ModalBlocksBackgroundRecognizers(t *testing.T) {
	bgClicks := 0
	bg := button.New(
		button.TextOpt("Background"),
		button.OnClick(func() { bgClicks++ }),
	)
	bg.SetBounds(geometry.NewRect(10, 10, 140, 40))
	bg.SetScreenOrigin(geometry.Pt(10, 10))

	win := newDialogTestWindow(t, func(r *dialogTestRoot) { r.add(bg) })
	d := dialog.New(
		dialog.Title("Modal"),
		dialog.Content(primitives.Text("content")),
		dialog.Actions(dialog.Action{Label: "OK", Default: true}),
		dialog.DismissibleOpt(false),
	)
	showTestDialog(win, d)

	// Click on the background button area (outside the centered dialog).
	clickAt(win, geometry.Pt(50, 30))

	if bgClicks != 0 {
		t.Errorf("background button clicked %d times while modal dialog is open, want 0", bgClicks)
	}
	if !d.IsOpen() {
		t.Error("non-dismissible dialog must stay open on backdrop click")
	}
}

// --- Click and keyboard activation of content widgets ---

func TestDialogContent_ContentButtonClickAndKeyboardActivation(t *testing.T) {
	clicks := 0
	btn := button.New(
		button.TextOpt("Apply"),
		button.OnClick(func() { clicks++ }),
	)
	content := primitives.VBox(btn)

	win := newDialogTestWindow(t, nil)
	d := newTestDialog(content, dialog.Action{Label: "OK", Default: true})
	showTestDialog(win, d)

	// Initial focus is the default dialog action; Tab moves to the content button.
	keyPressAt(win, event.KeyTab, event.ModNone)
	if got := win.Context().FocusedWidget(); got != btn {
		t.Fatalf("focused widget after Tab = %T, want content button", got)
	}

	keyPressAt(win, event.KeyEnter, event.ModNone)
	keyReleaseAt(win, event.KeyEnter, event.ModNone)
	if clicks != 1 {
		t.Fatalf("clicks after keyboard activation = %d, want 1", clicks)
	}
	if !d.IsOpen() {
		t.Error("dialog closed after activating a content button with Enter")
	}

	// Pointer click on the same button.
	clickAt(win, rectCenterOf(screenBoundsOf(t, btn)))
	if clicks != 2 {
		t.Errorf("clicks after mouse click = %d, want 2", clicks)
	}
	if !d.IsOpen() {
		t.Error("dialog closed after clicking a content button")
	}
}

// --- Focus traversal and release ---

func TestDialogContent_TabTraversesContentAndActions(t *testing.T) {
	tf := textfield.New(textfield.Placeholder("Name"))
	btn := button.New(button.TextOpt("Apply"))
	content := primitives.VBox(primitives.Text("Form"), tf, btn)

	okClicks, cancelClicks := 0, 0
	win := newDialogTestWindow(t, nil)
	d := newTestDialog(
		content,
		dialog.Action{Label: "Cancel", OnClick: func() { cancelClicks++ }},
		dialog.Action{Label: "OK", Default: true, OnClick: func() { okClicks++ }},
	)
	showTestDialog(win, d)

	// Initial focus: default action OK (ring position 3 of [tf, btn, Cancel, OK]).
	// Tab -> first content focusable (textfield).
	keyPressAt(win, event.KeyTab, event.ModNone)
	if got := win.Context().FocusedWidget(); got != tf {
		t.Fatalf("after 1st Tab focused = %T, want textfield", got)
	}
	if !tf.IsFocused() {
		t.Error("textfield IsFocused() = false after Tab")
	}

	// Tab -> content button.
	keyPressAt(win, event.KeyTab, event.ModNone)
	if got := win.Context().FocusedWidget(); got != btn {
		t.Fatalf("after 2nd Tab focused = %T, want content button", got)
	}
	if tf.IsFocused() {
		t.Error("textfield still focused after Tab moved to the button")
	}

	// Tab -> Cancel action (no content widget focused).
	keyPressAt(win, event.KeyTab, event.ModNone)
	if got := win.Context().FocusedWidget(); got != nil {
		t.Errorf("after 3rd Tab focused = %T, want nil (action focus)", got)
	}
	if btn.IsFocused() {
		t.Error("content button still focused while an action holds focus")
	}

	// Enter activates the focused action (Cancel) and closes the dialog.
	keyPressAt(win, event.KeyEnter, event.ModNone)
	if cancelClicks != 1 || okClicks != 0 {
		t.Errorf("action clicks = (cancel %d, ok %d), want (1, 0)", cancelClicks, okClicks)
	}
	if d.IsOpen() {
		t.Error("dialog did not close after activating its focused action")
	}
}

func TestDialogContent_ShiftTabTraversesBackward(t *testing.T) {
	tf := textfield.New(textfield.Placeholder("Name"))
	btn := button.New(button.TextOpt("Apply"))
	content := primitives.VBox(tf, btn)

	okClicks := 0
	win := newDialogTestWindow(t, nil)
	d := newTestDialog(
		content,
		dialog.Action{Label: "Cancel"},
		dialog.Action{Label: "OK", Default: true, OnClick: func() { okClicks++ }},
	)
	showTestDialog(win, d)

	shift := event.ModShift

	// Initial focus OK (ring 3). Shift+Tab -> Cancel (ring 2).
	keyPressAt(win, event.KeyTab, shift)
	if got := win.Context().FocusedWidget(); got != nil {
		t.Fatalf("after 1st Shift+Tab focused = %T, want nil (Cancel action)", got)
	}
	// Shift+Tab -> content button (ring 1).
	keyPressAt(win, event.KeyTab, shift)
	if got := win.Context().FocusedWidget(); got != btn {
		t.Fatalf("after 2nd Shift+Tab focused = %T, want content button", got)
	}
	// Shift+Tab -> textfield (ring 0).
	keyPressAt(win, event.KeyTab, shift)
	if got := win.Context().FocusedWidget(); got != tf {
		t.Fatalf("after 3rd Shift+Tab focused = %T, want textfield", got)
	}
	// Shift+Tab wraps to OK action (ring 3).
	keyPressAt(win, event.KeyTab, shift)
	if got := win.Context().FocusedWidget(); got != nil {
		t.Errorf("after 4th Shift+Tab focused = %T, want nil (OK action)", got)
	}

	keyPressAt(win, event.KeyEnter, event.ModNone)
	if okClicks != 1 {
		t.Errorf("OK clicks = %d, want 1", okClicks)
	}
	if d.IsOpen() {
		t.Error("dialog did not close after Enter on focused OK action")
	}
}

func TestDialogContent_FocusReleasedAndRestoredOnClose(t *testing.T) {
	trigger := button.New(button.TextOpt("Open"))
	trigger.SetBounds(geometry.NewRect(10, 10, 120, 40))
	trigger.SetScreenOrigin(geometry.Pt(10, 10))

	win := newDialogTestWindow(t, func(r *dialogTestRoot) { r.add(trigger) })
	win.Context().RequestFocus(trigger)

	tf := textfield.New(textfield.Placeholder("Name"))
	content := primitives.VBox(tf)
	d := newTestDialog(content, dialog.Action{Label: "OK", Default: true})
	showTestDialog(win, d)

	clickAt(win, rectCenterOf(screenBoundsOf(t, tf)))
	if got := win.Context().FocusedWidget(); got != tf {
		t.Fatalf("focused widget = %T, want textfield", got)
	}

	keyPressAt(win, event.KeyEscape, event.ModNone)

	if d.IsOpen() {
		t.Fatal("dialog did not close on Escape")
	}
	if tf.IsFocused() {
		t.Error("textfield is still focused after the dialog closed")
	}
	if got := win.Context().FocusedWidget(); got != trigger {
		t.Errorf("focus after close = %T, want the previously focused root button", got)
	}
}

func TestDialogContent_FocusClearedWhenNoPreviousFocus(t *testing.T) {
	tf := textfield.New(textfield.Placeholder("Name"))
	content := primitives.VBox(tf)

	win := newDialogTestWindow(t, nil)
	d := newTestDialog(content, dialog.Action{Label: "OK", Default: true})
	showTestDialog(win, d)

	clickAt(win, rectCenterOf(screenBoundsOf(t, tf)))
	if win.Context().FocusedWidget() != tf {
		t.Fatalf("precondition: textfield should be focused")
	}

	keyPressAt(win, event.KeyEscape, event.ModNone)
	if d.IsOpen() {
		t.Fatal("dialog did not close on Escape")
	}
	if got := win.Context().FocusedWidget(); got != nil {
		t.Errorf("focused widget after close = %T, want nil", got)
	}
	if tf.IsFocused() {
		t.Error("textfield is still focused after close")
	}
}

// --- Pointer capture inside dialog content ---

func TestDialogContent_SliderDragKeepsPointerCapture(t *testing.T) {
	value := state.NewSignal[float32](0)
	s := slider.New(slider.Min(0), slider.Max(100), slider.ValueSignal(value))
	content := primitives.VBox(s)

	win := newDialogTestWindow(t, nil)
	d := newTestDialog(content, dialog.Action{Label: "OK", Default: true})
	showTestDialog(win, d)

	sb := screenBoundsOf(t, s)
	if sb.IsEmpty() {
		t.Fatalf("slider inside dialog.Content has empty ScreenBounds")
	}

	start := geometry.Pt(sb.Min.X+sb.Width()*0.2, sb.Min.Y+sb.Height()/2)
	pointerDownAt(win, start)
	if win.capturedWidget != s {
		t.Fatalf("capturedWidget after slider press = %T, want slider", win.capturedWidget)
	}
	v1 := value.Get()
	if v1 <= 0 || v1 >= 100 {
		t.Fatalf("value after press at 20%% = %v, want strictly between 0 and 100", v1)
	}

	// Drag far to the right, outside both the dialog surface and its content.
	farRight := geometry.Pt(dialogTestWinW-10, start.Y)
	pointerMoveAt(win, farRight, event.ButtonStateLeft)

	v2 := value.Get()
	if v2 <= v1 {
		t.Errorf("slider value did not follow captured drag: %v -> %v", v1, v2)
	}
	if v2 != 100 {
		t.Errorf("slider value at far right = %v, want 100 (captured coordinates must be in widget space)", v2)
	}

	pointerUpAt(win, farRight)
	if win.capturedWidget != nil {
		t.Errorf("capturedWidget = %T after release, want nil", win.capturedWidget)
	}
	if !d.IsOpen() {
		t.Error("dialog closed during slider drag")
	}
}

func TestDialogContent_CloseMidPressDoesNotClickContent(t *testing.T) {
	clicks := 0
	btn := button.New(
		button.TextOpt("Apply"),
		button.OnClick(func() { clicks++ }),
	)
	win := newDialogTestWindow(t, nil)
	d := newTestDialog(primitives.VBox(btn), dialog.Action{Label: "OK", Default: true})
	showTestDialog(win, d)

	pos := rectCenterOf(screenBoundsOf(t, btn))
	pointerDownAt(win, pos)

	// Close the dialog while the pointer is still down.
	keyPressAt(win, event.KeyEscape, event.ModNone)
	if d.IsOpen() {
		t.Fatal("dialog did not close on Escape")
	}

	pointerUpAt(win, pos)
	if clicks != 0 {
		t.Errorf("content button clicked %d times after the dialog closed mid-gesture, want 0", clicks)
	}
}

func TestDialogContent_CloseMidDragDropsCapture(t *testing.T) {
	value := state.NewSignal[float32](0)
	s := slider.New(slider.Min(0), slider.Max(100), slider.ValueSignal(value))
	win := newDialogTestWindow(t, nil)
	d := newTestDialog(primitives.VBox(s), dialog.Action{Label: "OK", Default: true})
	showTestDialog(win, d)

	sb := screenBoundsOf(t, s)
	start := geometry.Pt(sb.Min.X+sb.Width()*0.2, sb.Min.Y+sb.Height()/2)
	pointerDownAt(win, start)
	if win.capturedWidget != s {
		t.Fatalf("capturedWidget after press = %T, want slider", win.capturedWidget)
	}

	keyPressAt(win, event.KeyEscape, event.ModNone)
	if d.IsOpen() {
		t.Fatal("dialog did not close on Escape")
	}
	before := value.Get()

	farRight := geometry.Pt(dialogTestWinW-10, start.Y)
	pointerMoveAt(win, farRight, event.ButtonStateLeft)

	if win.capturedWidget != nil {
		t.Errorf("capture survived dialog close: capturedWidget = %T", win.capturedWidget)
	}
	if got := value.Get(); got != before {
		t.Errorf("slider value changed after dialog closed mid-drag: %v -> %v", before, got)
	}
}

// --- Reopen ---

func TestDialogContent_ReopenKeepsContentInteractive(t *testing.T) {
	tf := textfield.New(textfield.Placeholder("Name"))
	win := newDialogTestWindow(t, nil)
	d := newTestDialog(primitives.VBox(tf), dialog.Action{Label: "OK", Default: true})
	showTestDialog(win, d)

	clickAt(win, rectCenterOf(screenBoundsOf(t, tf)))
	typeRuneAt(win, 'a')
	if got := tf.Text(); got != "a" {
		t.Fatalf("text after first open = %q, want %q", got, "a")
	}

	keyPressAt(win, event.KeyEscape, event.ModNone)
	if d.IsOpen() {
		t.Fatal("dialog did not close on Escape")
	}

	// Show the same dialog again: content was unmounted on close and must work
	// after being mounted again.
	showTestDialog(win, d)

	tb := screenBoundsOf(t, tf)
	if tb.IsEmpty() {
		t.Fatalf("textfield has empty ScreenBounds after reopening the dialog")
	}
	clickAt(win, rectCenterOf(tb))
	typeRuneAt(win, 'b')
	if got := tf.Text(); got != "ab" {
		t.Errorf("text after reopen = %q, want %q", got, "ab")
	}
	if !d.IsOpen() {
		t.Error("dialog closed while typing after reopen")
	}
}

// --- Overlay-aware gesture hit-test (unit level) ---

func TestWindow_GestureHitTest_WalksOnlyTopOverlay(t *testing.T) {
	uiApp := New()
	win := uiApp.Window()
	win.HandleResize(dialogTestWinW, dialogTestWinH)

	rootRec := gesture.NewClickRecognizer(gesture.ClickConfig{})
	rootWidget := newGestureAwareMock(rootRec)
	rootWidget.SetBounds(geometry.NewRect(0, 0, dialogTestWinW, dialogTestWinH))
	rootWidget.SetScreenOrigin(geometry.Pt(0, 0))
	win.SetRoot(rootWidget)

	overlayRec := gesture.NewClickRecognizer(gesture.ClickConfig{})
	overlayWidget := newGestureAwareMock(overlayRec)
	overlayWidget.SetBounds(geometry.NewRect(100, 100, 200, 100))
	overlayWidget.SetScreenOrigin(geometry.Pt(100, 100))
	container := overlay.NewContainer(overlayWidget, geometry.Sz(dialogTestWinW, dialogTestWinH))
	container.SetBounds(geometry.NewRect(0, 0, dialogTestWinW, dialogTestWinH))
	container.SetScreenOrigin(geometry.Pt(0, 0))
	win.Overlays().Push(container)

	// Inside the overlay content: only the overlay recognizer joins.
	inside := win.hitTestGestureAware(geometry.Pt(150, 150))
	if len(inside) != 1 || inside[0].rec != overlayRec {
		t.Errorf("recognizers inside overlay content = %v, want only the overlay recognizer (%p)", inside, overlayRec)
	}

	// Outside the overlay content (backdrop): nothing joins, the root is blocked.
	outside := win.hitTestGestureAware(geometry.Pt(450, 450))
	if len(outside) != 0 {
		t.Errorf("recognizers on backdrop = %v, want none (modal barrier blocks root)", outside)
	}

	// After the overlay closes, the root recognizers work again.
	win.Overlays().Pop()
	back := win.hitTestGestureAware(geometry.Pt(450, 450))
	if len(back) != 1 || back[0].rec != rootRec {
		t.Errorf("recognizers after overlay close = %v, want root recognizer", back)
	}
}
