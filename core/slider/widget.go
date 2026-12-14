package slider

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/gesture"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
)

// interactionState represents the current user interaction state.
type interactionState uint8

const (
	stateNormal   interactionState = iota
	stateHover                     // mouse is over the slider
	stateDragging                  // thumb is being dragged
)

// Widget implements a draggable slider for selecting a value from a range.
//
// A slider is created with [New] using functional options:
//
//	s := slider.New(
//	    slider.Min(0),
//	    slider.Max(100),
//	    slider.Value(50),
//	    slider.OnChange(handleChange),
//	)
//
// Fluent styling methods may be chained after construction:
//
//	s.Padding(8)
type Widget struct {
	widget.WidgetBase
	cfg                  config
	interaction          interactionState
	dragStart, dragValue float32
	painter              Painter

	// Gesture recognizers for drag and click-to-position (ADR-049).
	// Drag is captain in the Team so it wins over click when movement starts.
	clickRec *gesture.ClickRecognizer
	dragRec  *gesture.DragRecognizer
	team     *gesture.Team
	teamRecs []gesture.Recognizer // team-wrapped recognizers

	// Styling overrides set via fluent methods.
	padding float32
}

// New creates a new slider Widget with the given options.
//
// The returned widget is visible, enabled, and focusable by default.
// The default range is [0, 100] with Horizontal orientation.
func New(opts ...Option) *Widget {
	w := &Widget{
		padding: defaultPadding,
		painter: DefaultPainter{},
	}
	w.SetVisible(true)
	w.SetEnabled(true)

	// Default range.
	w.cfg.maxVal = defaultMaxVal

	for _, opt := range opts {
		opt(&w.cfg)
	}

	// Apply painter from config if set.
	if w.cfg.painter != nil {
		w.painter = w.cfg.painter
	}

	// Create gesture recognizers for gesture arena participation (ADR-049).
	// Slider uses a Team: click (tap-to-position) + drag (thumb drag).
	// Drag is captain so it wins when movement exceeds slop.
	//
	// The recognizers participate in the arena but do NOT modify widget state
	// or set values — all interaction (stateDragging, setValue, CapturePointer)
	// is handled by the derived MouseEvent handlers in event.go. Gesture
	// callbacks that modify w.interaction would race with the derived event
	// (gesture fires in Part 1 of HandlePointerEvent, derived event in Part 2).
	w.clickRec = gesture.NewClickRecognizer(gesture.ClickConfig{
		MaxClickCount: 1,
	})
	w.dragRec = gesture.NewDragRecognizer(gesture.DragConfig{})
	w.team = &gesture.Team{Captain: w.dragRec}
	w.teamRecs = []gesture.Recognizer{
		w.team.Add(w.clickRec),
		w.team.Add(w.dragRec),
	}

	return w
}

// Default values.
const (
	defaultPadding float32 = 4
	defaultMaxVal  float32 = 100
)

// IsFocusable reports whether the slider can currently receive focus.
// A slider is focusable when it is visible, enabled, and not disabled.
func (w *Widget) IsFocusable() bool {
	return w.IsVisible() && w.IsEnabled() && !w.cfg.ResolvedDisabled()
}

// Layout calculates the slider's preferred size within the given constraints.
func (w *Widget) Layout(_ widget.Context, constraints geometry.Constraints) geometry.Size {
	// Query LayoutMetrics from painter (type assert with default fallback).
	lm := resolveSliderLayoutMetrics(w.painter)
	tr := lm.SliderThumbRadius()

	if w.cfg.orientation == Vertical {
		height := constraints.MaxHeight
		if height <= 0 || height == geometry.Infinity {
			height = verticalDefaultHeight + w.padding*2
		}
		return constraints.Constrain(geometry.Sz(
			tr*2+w.padding*2, height))
	}
	width := constraints.MaxWidth
	if width <= 0 || width == geometry.Infinity {
		width = horizontalDefaultWidth + w.padding*2
	}
	return constraints.Constrain(geometry.Sz(
		width, tr*2+w.padding*2))
}

// Layout dimension constants.
const (
	horizontalDefaultWidth float32 = 200
	verticalDefaultHeight  float32 = 200
)

// Draw renders the slider to the canvas.
func (w *Widget) Draw(ctx widget.Context, canvas widget.Canvas) {
	rangeVal := w.cfg.maxVal - w.cfg.minVal
	var progress float32
	if rangeVal > 0 {
		progress = (w.cfg.ResolvedValue() - w.cfg.minVal) / rangeVal
		if progress < 0 {
			progress = 0
		}
		if progress > 1 {
			progress = 1
		}
	}

	w.painter.PaintSlider(canvas, PaintState{
		Value:       w.cfg.ResolvedValue(),
		Min:         w.cfg.minVal,
		Max:         w.cfg.maxVal,
		Progress:    progress,
		Hovered:     w.interaction == stateHover,
		Dragging:    w.interaction == stateDragging,
		Focused:     w.IsFocused(),
		Disabled:    w.cfg.ResolvedDisabled(),
		Bounds:      w.Bounds(),
		Orientation: w.cfg.orientation,
		Marks:       w.cfg.marks,
	})
}

// Event handles an input event and returns true if consumed.
func (w *Widget) Event(ctx widget.Context, e event.Event) bool {
	return handleEvent(w, ctx, e)
}

// Children returns nil because a slider is a leaf widget.
func (w *Widget) Children() []widget.Widget {
	return nil
}

// Mount creates signal bindings for push-based invalidation.
// Implements [widget.Lifecycle].
func (w *Widget) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil {
		return
	}
	if w.cfg.readonlyValueSignal != nil {
		b := state.BindToScheduler(w.cfg.readonlyValueSignal, w, sched)
		w.AddBinding(b)
	} else if w.cfg.valueSignal != nil {
		b := state.BindToScheduler(w.cfg.valueSignal, w, sched)
		w.AddBinding(b)
	}
	if w.cfg.readonlyDisabledSignal != nil {
		b := state.BindToScheduler(w.cfg.readonlyDisabledSignal, w, sched)
		w.AddBinding(b)
	} else if w.cfg.disabledSignal != nil {
		b := state.BindToScheduler(w.cfg.disabledSignal, w, sched)
		w.AddBinding(b)
	}
}

// Unmount is called when the slider is removed from the widget tree.
// Implements [widget.Lifecycle].
func (w *Widget) Unmount() {
	if w.clickRec != nil {
		w.clickRec.Dispose()
	}
	if w.dragRec != nil {
		w.dragRec.Dispose()
	}
	// Bindings are cleaned up automatically by WidgetBase.CleanupBindings().
}

// GestureHitTest returns the gesture recognizers for a pointer event at pos.
// Implements [gesture.GestureAware] for the unified pointer pipeline (ADR-049).
// Slider is a leaf widget — always returns recognizers (hit-test already
// confirmed bounds containment).
func (w *Widget) GestureHitTest(_ geometry.Point) []gesture.Recognizer {
	return w.teamRecs
}

// Verify Widget implements required interfaces at compile time.
var (
	_ widget.Widget        = (*Widget)(nil)
	_ widget.Focusable     = (*Widget)(nil)
	_ widget.Lifecycle     = (*Widget)(nil)
	_ gesture.GestureAware = (*Widget)(nil)
)
