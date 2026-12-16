package splitview_test

import (
	"testing"

	"github.com/gogpu/ui/app"
	"github.com/gogpu/ui/core/splitview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/gesture"
	"github.com/gogpu/ui/primitives"
)

// The split in setupSplit is 600x400 with the default 6px divider, so at a
// 0.5 ratio the divider covers local x 297..303 (horizontal) or y 197..203
// (vertical).
func TestGestureHitTest_OnlyNearDivider(t *testing.T) {
	tests := []struct {
		name        string
		orientation splitview.Orientation
		pos         geometry.Point
		want        bool
	}{
		{"horizontal: first pane", splitview.Horizontal, geometry.Pt(100, 200), false},
		{"horizontal: second pane", splitview.Horizontal, geometry.Pt(500, 200), false},
		{"horizontal: on divider", splitview.Horizontal, geometry.Pt(300, 200), true},
		{"horizontal: slop before divider", splitview.Horizontal, geometry.Pt(295, 200), true},
		{"horizontal: slop after divider", splitview.Horizontal, geometry.Pt(305, 200), true},
		{"horizontal: past the slop", splitview.Horizontal, geometry.Pt(290, 200), false},
		{"vertical: first pane", splitview.Vertical, geometry.Pt(300, 50), false},
		{"vertical: second pane", splitview.Vertical, geometry.Pt(300, 350), false},
		{"vertical: on divider", splitview.Vertical, geometry.Pt(300, 200), true},
		{"vertical: slop before divider", splitview.Vertical, geometry.Pt(300, 195), true},
		{"vertical: past the slop", splitview.Vertical, geometry.Pt(300, 210), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sv, _ := setupSplit(
				splitview.First(newMockWidget()),
				splitview.Second(newMockWidget()),
				splitview.OrientationOpt(tt.orientation),
				splitview.InitialRatio(0.5),
			)

			got := len(sv.GestureHitTest(tt.pos)) > 0
			if got != tt.want {
				t.Errorf("GestureHitTest(%v) returned recognizers = %v, want %v", tt.pos, got, tt.want)
			}
		})
	}
}

// pointerDrag drags with the left button from one window position to another
// through Window.HandlePointerEvent, as the desktop delivers input.
func pointerDrag(win *app.Window, from, to geometry.Point) {
	send := func(kind gesture.PointerEventType, at geometry.Point, buttons event.ButtonState) {
		win.HandlePointerEvent(&gesture.PointerEvent{
			Base:           event.NewBase(event.TypeMouse, 0),
			EventType:      kind,
			PointerID:      1,
			PointerType:    gesture.PointerTypeMouse,
			Position:       at,
			GlobalPosition: at,
			Button:         event.ButtonLeft,
			Buttons:        buttons,
		})
	}

	send(gesture.PointerDown, from, event.ButtonStateLeft)
	send(gesture.PointerMove, geometry.Pt((from.X+to.X)/2, (from.Y+to.Y)/2), event.ButtonStateLeft)
	send(gesture.PointerMove, to, event.ButtonStateLeft)
	send(gesture.PointerUp, to, 0)
}

func newPointerWindow(root *splitview.Widget) *app.Window {
	a := app.New()
	a.SetRoot(root)
	win := a.Window()
	win.HandleResize(1000, 600)
	a.Frame()
	app.PaintBoundaryLayersWithContext(win.Root(), nil, win.Context())
	return win
}

func TestPointerDrag_InPaneDoesNotMoveDivider(t *testing.T) {
	sv := splitview.New(
		splitview.First(primitives.Box()),
		splitview.Second(primitives.Box()),
		splitview.InitialRatio(0.5),
	)
	win := newPointerWindow(sv)

	before := sv.Ratio()
	pointerDrag(win, geometry.Pt(100, 300), geometry.Pt(250, 300))

	if sv.Ratio() != before {
		t.Errorf("drag inside the first pane changed ratio %.3f -> %.3f, want unchanged", before, sv.Ratio())
	}
}

func TestPointerDrag_NestedSplitMovesInnerDivider(t *testing.T) {
	for _, o := range []splitview.Orientation{splitview.Horizontal, splitview.Vertical} {
		t.Run(o.String(), func(t *testing.T) {
			inner := splitview.New(
				splitview.First(primitives.Box()),
				splitview.Second(primitives.Box()),
				splitview.OrientationOpt(o),
				splitview.InitialRatio(0.5),
				splitview.DividerWidth(4),
			)
			outer := splitview.New(
				splitview.First(primitives.Box()),
				splitview.Second(inner),
				splitview.InitialRatio(0.3),
				splitview.DividerWidth(4),
			)
			win := newPointerWindow(outer)

			// Middle of the inner divider, in window coordinates.
			ib := inner.ScreenBounds()
			from := geometry.Pt(ib.Min.X+(ib.Width()-4)*inner.Ratio()+2, ib.Min.Y+ib.Height()/2)
			to := from.Add(geometry.Pt(-80, 0))
			if o == splitview.Vertical {
				from = geometry.Pt(ib.Min.X+ib.Width()/2, ib.Min.Y+(ib.Height()-4)*inner.Ratio()+2)
				to = from.Add(geometry.Pt(0, -80))
			}

			outerBefore, innerBefore := outer.Ratio(), inner.Ratio()
			pointerDrag(win, from, to)

			if inner.Ratio() >= innerBefore {
				t.Errorf("inner ratio %.3f -> %.3f, want it to decrease", innerBefore, inner.Ratio())
			}
			if outer.Ratio() != outerBefore {
				t.Errorf("outer ratio %.3f -> %.3f, want unchanged", outerBefore, outer.Ratio())
			}
		})
	}
}
