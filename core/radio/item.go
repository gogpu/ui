package radio

import (
	"unicode/utf8"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/gesture"
	"github.com/gogpu/ui/widget"
)

// interactionState represents the current user interaction state of an item.
type interactionState uint8

const (
	stateNormal  interactionState = iota
	stateHover                    // mouse is over the item
	statePressed                  // mouse button is held down
)

// Item represents a single radio button within a [Group].
//
// Items are created automatically by [NewGroup] from the [ItemDef] list
// provided via the [Items] option. Each item holds a reference to its
// parent group for mutual-exclusion selection.
type Item struct {
	widget.WidgetBase
	value   string
	label   string
	group   *Group
	state   interactionState
	painter Painter

	// Gesture recognizer for click handling (ADR-049).
	clickRec *gesture.ClickRecognizer
}

// newItem creates a new radio item linked to the given group.
func newItem(def ItemDef, group *Group, painter Painter) *Item {
	it := &Item{
		value:   def.Value,
		label:   def.Label,
		group:   group,
		painter: painter,
	}
	it.SetVisible(true)
	it.SetEnabled(true)

	// Create ClickRecognizer for unified pointer pipeline (ADR-049).
	it.clickRec = gesture.NewClickRecognizer(gesture.ClickConfig{
		MaxClickCount: 1,
		OnClickDown: func(details gesture.ClickDownDetails) {
			if details.Button != event.ButtonLeft {
				return
			}
			it.state = statePressed
			it.SetNeedsRedraw(true)
		},
		OnClick: func(details gesture.ClickDetails) {
			if details.Button != event.ButtonLeft {
				return
			}
			it.state = stateNormal
			it.SetNeedsRedraw(true)
			it.group.selectValue(it.value)
		},
		OnClickCancel: func() {
			it.state = stateNormal
			it.SetNeedsRedraw(true)
		},
	})

	return it
}

// Value returns the programmatic value of this radio item.
func (it *Item) Value() string {
	return it.value
}

// Label returns the display label of this radio item.
func (it *Item) Label() string {
	return it.label
}

// IsFocusable reports whether the item can currently receive focus.
// An item is focusable when it is visible, enabled, and its group is not disabled.
func (it *Item) IsFocusable() bool {
	return it.IsVisible() && it.IsEnabled() && !it.group.cfg.ResolvedDisabled()
}

// Layout calculates the item's preferred size within the given constraints.
func (it *Item) Layout(_ widget.Context, constraints geometry.Constraints) geometry.Size {
	// Query LayoutMetrics from painter (type assert with default fallback).
	lm := resolveRadioLayoutMetrics(it.painter)

	radius := lm.RadioCircleRadius()
	pad := lm.RadioItemPadding()
	gap := lm.RadioLabelGap()
	fontSize := lm.RadioFontSize()

	totalWidth := radius*2 + pad*2
	totalHeight := radius*2 + pad*2

	if it.label != "" {
		textWidth := float32(utf8.RuneCountInString(it.label)) * fontSize * charWidthRatio
		totalWidth += gap + textWidth
	}

	if totalHeight < itemMinHeight {
		totalHeight = itemMinHeight
	}

	preferred := geometry.Sz(totalWidth, totalHeight)
	return constraints.Constrain(preferred)
}

// charWidthRatio is an approximate ratio of character width to font size
// for text width estimation in layout.
const charWidthRatio float32 = 0.55

// itemPadding is the padding around the radio circle.
const itemPadding float32 = 4

// itemMinHeight is the minimum item height for comfortable touch targets.
const itemMinHeight float32 = 24

// Draw renders the radio item to the canvas.
func (it *Item) Draw(ctx widget.Context, canvas widget.Canvas) {
	selected := it.group.isSelected(it.value)
	it.painter.PaintRadio(canvas, PaintState{
		Label:    it.label,
		Selected: selected,
		Hovered:  it.state == stateHover,
		Pressed:  it.state == statePressed,
		Focused:  it.IsFocusVisible(),
		Disabled: it.group.cfg.ResolvedDisabled(),
		Bounds:   it.Bounds(),
	})
}

// Event handles an input event and returns true if consumed.
func (it *Item) Event(ctx widget.Context, e event.Event) bool {
	return handleItemEvent(it, ctx, e)
}

// Children returns nil because a radio item is a leaf widget.
func (it *Item) Children() []widget.Widget {
	return nil
}

// Mount is called when the item is added to the widget tree.
// Implements [widget.Lifecycle].
func (it *Item) Mount(_ widget.Context) {}

// Unmount disposes gesture recognizers. Implements [widget.Lifecycle].
func (it *Item) Unmount() {
	if it.clickRec != nil {
		it.clickRec.Dispose()
	}
}

// GestureHitTest returns the gesture recognizers for a pointer event at pos.
// Implements [gesture.GestureAware] for the unified pointer pipeline (ADR-049).
// Radio item is a leaf widget — always returns recognizers (hit-test already
// confirmed bounds containment).
func (it *Item) GestureHitTest(_ geometry.Point) []gesture.Recognizer {
	if it.clickRec == nil {
		return nil
	}
	return []gesture.Recognizer{it.clickRec}
}

// Verify Item implements required interfaces at compile time.
var (
	_ widget.Widget        = (*Item)(nil)
	_ widget.Focusable     = (*Item)(nil)
	_ widget.Lifecycle     = (*Item)(nil)
	_ gesture.GestureAware = (*Item)(nil)
)
