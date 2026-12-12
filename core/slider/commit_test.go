package slider_test

import (
	"slices"
	"testing"

	"github.com/gogpu/ui/core/slider"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
)

func sliderMouse(s *slider.Widget, ctx widget.Context, kind event.MouseEventType, button event.Button, x float32) {
	point := geometry.Pt(x, 15)
	buttons := event.ButtonStateLeft
	if kind == event.MouseRelease && button == event.ButtonLeft {
		buttons = 0
	}
	s.Event(ctx, event.NewMouseEvent(kind, button, buttons, point, point, event.ModNone))
}

func TestCommitDrag(t *testing.T) {
	ctx := &mockPointerCapturerCtx{Context: widget.NewContext()}
	value := state.NewSignal[float32](0)
	var changes, commits []float32
	s := slider.New(
		slider.Step(10), slider.ValueSignal(value),
		slider.OnChange(func(v float32) { changes = append(changes, v) }),
		slider.OnCommit(func(v float32) {
			if ctx.captured != nil || value.Get() != v {
				t.Error("commit before pointer release or signal update")
			}
			commits = append(commits, v)
		}),
	)
	s.SetBounds(geometry.NewRect(0, 0, 200, 30))
	sliderMouse(s, ctx, event.MousePress, event.ButtonLeft, 100)
	sliderMouse(s, ctx, event.MouseLeave, event.ButtonNone, 201)
	sliderMouse(s, ctx, event.MouseEnter, event.ButtonNone, 199)
	sliderMouse(s, ctx, event.MouseMove, event.ButtonNone, 146)
	sliderMouse(s, ctx, event.MouseMove, event.ButtonNone, 400)
	sliderMouse(s, ctx, event.MouseRelease, event.ButtonRight, 400)
	if len(commits) != 0 || !slices.Equal(changes, []float32{50, 80, 100}) {
		t.Fatalf("before release: changes %v commits %v", changes, commits)
	}
	sliderMouse(s, ctx, event.MouseRelease, event.ButtonLeft, 400)
	sliderMouse(s, ctx, event.MouseRelease, event.ButtonLeft, 400)
	if !slices.Equal(commits, []float32{100}) || len(changes) != 3 {
		t.Fatalf("after release: changes %v commits %v", changes, commits)
	}
}

func TestCommitTrack(t *testing.T) {
	for _, tt := range []struct {
		name        string
		press, move float32
		want        []float32
	}{
		{"snapped click", 146, 146, []float32{80}},
		{"unchanged", 100, 101, nil},
		{"back to start", 146, 100, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var commits []float32
			// The owner updates its model only after the edit ends.
			s := slider.New(slider.Step(10), slider.ValueFn(func() float32 { return 50 }),
				slider.OnCommit(func(v float32) { commits = append(commits, v) }))
			s.SetBounds(geometry.NewRect(0, 0, 200, 30))
			ctx := widget.NewContext()
			sliderMouse(s, ctx, event.MousePress, event.ButtonLeft, tt.press)
			if tt.move != tt.press {
				sliderMouse(s, ctx, event.MouseMove, event.ButtonNone, tt.move)
			}
			sliderMouse(s, ctx, event.MouseRelease, event.ButtonLeft, tt.move)
			if !slices.Equal(commits, tt.want) {
				t.Fatalf("commits %v, want %v", commits, tt.want)
			}
		})
	}
}

func TestCommitKeyboard(t *testing.T) {
	var calls []float32
	s := slider.New(slider.Value(80), slider.Step(10),
		slider.OnChange(func(v float32) { calls = append(calls, -v) }),
		slider.OnCommit(func(v float32) { calls = append(calls, v) }))
	s.SetFocused(true)
	ctx := widget.NewContext()
	for _, kind := range []event.KeyEventType{event.KeyPress, event.KeyRepeat, event.KeyRepeat, event.KeyRelease} {
		s.Event(ctx, event.NewKeyEvent(kind, event.KeyRight, 0, event.ModNone))
	}
	if !slices.Equal(calls, []float32{-90, 90, -100, 100}) {
		t.Fatal(calls)
	}
}

func TestCommitDisabledDuringDrag(t *testing.T) {
	var commits []float32
	disabled := state.NewSignal(false)
	s := slider.New(slider.DisabledSignal(disabled),
		slider.OnCommit(func(v float32) { commits = append(commits, v) }))
	s.SetBounds(geometry.NewRect(0, 0, 200, 30))
	ctx := &mockPointerCapturerCtx{Context: widget.NewContext()}
	sliderMouse(s, ctx, event.MousePress, event.ButtonLeft, 100)
	disabled.Set(true)
	sliderMouse(s, ctx, event.MouseRelease, event.ButtonLeft, 100)
	if ctx.captured != nil {
		t.Fatal("disabled slider retained pointer capture")
	}
	disabled.Set(false)
	sliderMouse(s, ctx, event.MouseRelease, event.ButtonLeft, 100)
	if len(commits) != 0 {
		t.Fatalf("committed an abandoned drag: %v", commits)
	}
}
