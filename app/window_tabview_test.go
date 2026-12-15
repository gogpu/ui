package app

import (
	"testing"

	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/core/tabview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/gesture"
	"github.com/gogpu/ui/state"
)

// An inactive tab keeps the ScreenBounds it had when it was last selected, so
// after going back to a lower tab its content still lies under the pointer.
// Clicks and hover must reach the selected tab's content only (#290).
func TestWindow_TabViewPointerReachesSelectedTabOnly(t *testing.T) {
	var clicks [3]int
	var buttons [3]*button.Widget
	for i := range buttons {
		buttons[i] = button.New(button.OnClick(func() { clicks[i]++ }))
	}
	selected := state.NewSignal(0)
	tv := tabview.New([]tabview.Tab{
		{Label: "0", Content: buttons[0]},
		{Label: "1", Content: buttons[1]},
		{Label: "2", Content: buttons[2]},
	}, tabview.SelectedSignalOpt(selected))

	w := New().Window()
	w.SetRoot(tv)
	canvas := &mockCanvas{}
	pos := geometry.Pt(200, 200)

	for step, tab := range []int{0, 2, 0, 1, 0} {
		selected.Set(tab)
		tv.MarkNeedsLayout()
		w.Frame()
		w.DrawTo(canvas)
		if !buttons[tab].ScreenBounds().Contains(pos) {
			t.Fatalf("step %d: selected content %v is not under %v", step, buttons[tab].ScreenBounds(), pos)
		}

		clicks = [3]int{}
		clickAt(w, pos)
		want := [3]int{}
		want[tab] = 1
		if clicks != want {
			t.Errorf("step %d: tab %d selected, clicks = %v, want %v", step, tab, clicks, want)
		}

		w.updateHover(pos, 0, event.ModNone)
		if w.HoveredWidget() != buttons[tab] {
			t.Errorf("step %d: tab %d selected, but another widget is hovered", step, tab)
		}
	}
}

func clickAt(w *Window, pos geometry.Point) {
	for _, typ := range []gesture.PointerEventType{gesture.PointerDown, gesture.PointerUp} {
		ev := &gesture.PointerEvent{
			Base:           event.NewBase(event.TypeMouse, event.ModNone),
			EventType:      typ,
			PointerID:      1,
			PointerType:    gesture.PointerTypeMouse,
			Position:       pos,
			GlobalPosition: pos,
			Button:         event.ButtonLeft,
		}
		if typ == gesture.PointerDown {
			ev.Buttons = event.ButtonStateLeft
		}
		w.HandlePointerEvent(ev)
	}
}
