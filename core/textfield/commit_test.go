package textfield_test

import (
	"slices"
	"testing"

	"github.com/gogpu/ui/app"
	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/focus"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"
)

// A property editor previews each keystroke but records one change in
// document history only when the user finishes editing the field.
func TestCommitNumber(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  event.Key
	}{
		{"transfer", event.KeyUnknown},
		{"enter", event.KeyEnter},
		{"numpad", event.KeyNumpadEnter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := widget.NewContext()
			var previews, history []string
			field := textfield.New(
				textfield.InputTypeOpt(textfield.TypeNumber),
				textfield.OnChange(func(s string) { previews = append(previews, s) }),
				textfield.OnCommit(func(s string) { history = append(history, s) }),
			)
			ctx.RequestFocus(field)
			typeRune(field, ctx, '1')
			typeRune(field, ctx, '2')
			if !slices.Equal(previews, []string{"1", "12"}) || len(history) != 0 {
				t.Fatalf("previews %v, history %v", previews, history)
			}
			if tc.key != event.KeyUnknown {
				pressKey(field, ctx, tc.key, event.ModNone)
				field.Event(ctx, event.NewKeyEvent(event.KeyRepeat, tc.key, 0, event.ModNone))
				if len(history) != 1 {
					t.Fatal("missing Enter commit")
				}
			}
			ctx.RequestFocus(textfield.New())
			if !slices.Equal(history, []string{"12"}) {
				t.Fatalf("previews %v, history %v, want a single commit of 12", previews, history)
			}
		})
	}
}

type countingField struct {
	*textfield.Widget
	losses int
}

func (f *countingField) FocusLost() {
	f.losses++
	f.Widget.FocusLost()
}

func TestCommitTab(t *testing.T) {
	window := app.New().Window()
	var history []string
	ctx := window.Context()
	second, third := textfield.New(), textfield.New()
	first := &countingField{Widget: textfield.New(textfield.OnCommit(func(s string) {
		if ctx.FocusedWidget() != second || window.FocusManager().Focused() != second {
			t.Fatal("Tab commit observed stale focus")
		}
		history = append(history, s)
		ctx.RequestFocus(third)
	}))}
	window.SetRoot(primitives.VBox(first, second, third))
	ctx.RequestFocus(first)
	typeRune(first.Widget, ctx, '3')
	window.HandleEvent(event.NewKeyEvent(event.KeyPress, event.KeyTab, 0, event.ModNone))
	if first.losses != 1 {
		t.Fatalf("manager and context reported %d focus losses, want 1", first.losses)
	}
	if ctx.FocusedWidget() != third || window.FocusManager().Focused() != third || !slices.Equal(history, []string{"3"}) {
		t.Fatalf("Tab: redirected focus %v, history %v", third.IsFocused(), history)
	}
}

func TestCommitReentrant(t *testing.T) {
	for name, ctx := range map[string]widget.Context{"real": widget.NewContext(), "mock": uitest.NewMockContext()} {
		t.Run(name, func(t *testing.T) {
			var history []string
			next := textfield.New()
			field := textfield.New(textfield.OnCommit(func(s string) {
				history = append(history, s)
				// This must run outside the context lock.
				ctx.RequestFocus(next)
			}))
			ctx.RequestFocus(field)
			typeRune(field, ctx, '1')
			ctx.ReleaseFocus(field)
			if !next.IsFocused() || !slices.Equal(history, []string{"1"}) {
				t.Fatalf("release history %v", history)
			}
			ctx.RequestFocus(field)
			typeRune(field, ctx, '2')
			pressKey(field, ctx, event.KeyEnter, event.ModNone)
			if !next.IsFocused() || !slices.Equal(history, []string{"1", "12"}) {
				t.Fatalf("enter history %v", history)
			}
		})
	}
}

func TestCommitBoundaries(t *testing.T) {
	ctx := widget.NewContext()
	disabled := false
	value := state.NewSignal("1")
	var history, submits []string
	field := textfield.New(
		textfield.ValueSignal(value),
		textfield.DisabledFn(func() bool { return disabled }),
		textfield.Validation(func(s string) string {
			if s == "1-" {
				return "incomplete"
			}
			return ""
		}),
		textfield.OnCommit(func(s string) { history = append(history, s) }),
		textfield.OnSubmit(func(s string) { submits = append(submits, s) }),
	)
	ctx.RequestFocus(field)
	pressKey(field, ctx, event.KeyEnter, event.ModNone)
	typeRune(field, ctx, '-')
	pressKey(field, ctx, event.KeyEnter, event.ModNone)
	pressKey(field, ctx, event.KeyBackspace, event.ModNone)
	ctx.ReleaseFocus(field)
	if len(history) != 0 || !slices.Equal(submits, []string{"1", "1-"}) {
		t.Fatalf("invalid edit: %v, submits %v", history, submits)
	}
	ctx.RequestFocus(field)
	typeRune(field, ctx, '2')
	pressKey(field, ctx, event.KeyBackspace, event.ModNone)
	ctx.ReleaseFocus(field)
	ctx.RequestFocus(field)
	typeRune(field, ctx, '3')
	value.Set("42")
	ctx.ReleaseFocus(field)
	ctx.RequestFocus(field)
	typeRune(field, ctx, '4')
	field.SetText("5")
	ctx.ReleaseFocus(field)
	ctx.RequestFocus(field)
	typeRune(field, ctx, '6')
	disabled = true
	ctx.ReleaseFocus(field)
	disabled = false
	ctx.RequestFocus(field)
	ctx.ReleaseFocus(field)
	if len(history) != 0 {
		t.Fatalf("no-op, replaced or disabled edit: %v", history)
	}
}

// Escape is a host shortcut. Restoring the saved value must clear the
// pending edit, even when focus moves before another key is pressed.
func TestCommitCancel(t *testing.T) {
	ctx := widget.NewContext()
	var history []string
	field := textfield.New(textfield.InitialValue("1"), textfield.OnCommit(func(s string) { history = append(history, s) }))
	manager := focus.New(field)
	manager.Focus(field)
	typeRune(field, ctx, '2')
	if pressKey(field, ctx, event.KeyEscape, event.ModNone) {
		t.Fatal("Escape consumed")
	}
	field.SetText("1")
	manager.Blur()
	if len(history) != 0 {
		t.Fatalf("canceled edit %v", history)
	}
	manager.Focus(field)
	typeRune(field, ctx, '3')
	manager.Blur()
	if !slices.Equal(history, []string{"13"}) {
		t.Fatalf("second edit %v", history)
	}
}
