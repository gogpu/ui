package dialog

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
)

// Default layout constants.
const (
	defaultMaxWidth  float32 = 560
	windowMargin     float32 = 0.9 // dialog can occupy up to 90% of window
	minDialogWidth   float32 = 280
	minDialogHeight  float32 = 120
	contentPadding   float32 = 24
	titleAreaHeight  float32 = 52 // padding + title + spacing
	actionAreaHeight float32 = 60 // padding + action buttons + padding
)

// Widget implements a modal dialog with title, content, and action buttons.
//
// A dialog is created in a hidden state with [New]. Call [Widget.Show] to
// push it as a modal overlay, and [Widget.Close] to remove it.
//
// The dialog renders a semi-transparent backdrop that blocks interaction
// with the background, and a centered surface containing the title,
// optional content widget, and action buttons.
type Widget struct {
	widget.WidgetBase
	cfg     config
	painter Painter
	visible bool

	// Overlay surface widget manages the dialog surface content.
	surface *surfaceWidget

	// previousFocus is the widget focused before the dialog was shown, so
	// closing the dialog can hand focus back to it.
	previousFocus widget.Widget
}

// New creates a new dialog Widget with the given options.
//
// The returned widget is NOT visible until [Widget.Show] is called.
// By default, the dialog is dismissible (backdrop click) and closes on Escape.
func New(opts ...Option) *Widget {
	w := &Widget{
		painter: DefaultPainter{},
	}
	// Defaults.
	w.cfg.dismissible = true
	w.cfg.escToClose = true
	w.cfg.maxWidth = defaultMaxWidth

	for _, opt := range opts {
		opt(&w.cfg)
	}

	if w.cfg.painter != nil {
		w.painter = w.cfg.painter
	}

	w.SetEnabled(true)

	return w
}

// IsOpen returns true if the dialog is currently visible as an overlay.
func (w *Widget) IsOpen() bool {
	return w.visible
}

// Show pushes the dialog as a modal overlay via the context's OverlayManager.
// If the dialog is already open, this is a no-op.
func (w *Widget) Show(ctx widget.Context) {
	if w.visible {
		return
	}

	om := ctx.OverlayManager()
	if om == nil {
		return
	}

	widget.PlaySound(widget.SoundAlert)

	w.previousFocus = ctx.FocusedWidget()
	w.visible = true
	w.SetVisible(true)

	// Create the surface widget for overlay rendering.
	w.surface = newSurfaceWidget(w, ctx)

	om.PushOverlay(w.surface, func() {
		w.doClose(ctx)
	})

	// ADR-028: visual only — overlay display is handled by DrawOverlays.
	w.SetNeedsRedraw(true)
}

// Close removes the dialog from the overlay stack.
// If the dialog is not open, this is a no-op.
func (w *Widget) Close(ctx widget.Context) {
	w.doClose(ctx)
}

// doClose is the internal close implementation.
func (w *Widget) doClose(ctx widget.Context) {
	if !w.visible {
		return
	}

	w.visible = false
	w.SetVisible(false)

	if w.surface != nil {
		// Release any focus held by content and hand focus back to the widget
		// that had it before Show. Close can be triggered from the surface's
		// own event handler, from Dismiss, from Esc/backdrop or programmatically.
		w.surface.releaseContentFocus(ctx)
		om := ctx.OverlayManager()
		if om != nil {
			om.RemoveOverlay(w.surface)
		}
		w.surface = nil
	}

	if w.cfg.onClose != nil {
		w.cfg.onClose()
	}

	// ADR-028: visual only — overlay removal handled by DrawOverlays.
	w.SetNeedsRedraw(true)
}

// Layout calculates the dialog's preferred size. When shown as an overlay,
// layout is handled by the surfaceWidget. This returns zero size when hidden.
func (w *Widget) Layout(_ widget.Context, constraints geometry.Constraints) geometry.Size {
	if !w.visible {
		return geometry.Size{}
	}
	return constraints.Constrain(geometry.Sz(defaultMaxWidth, minDialogHeight))
}

// Draw renders the dialog. When shown as an overlay, drawing is handled
// by the surfaceWidget. This is a no-op when hidden.
func (w *Widget) Draw(_ widget.Context, _ widget.Canvas) {
	// Rendering is handled by surfaceWidget in the overlay stack.
}

// Event handles input events. When shown as an overlay, events are handled
// by the surfaceWidget. This returns false when hidden.
func (w *Widget) Event(_ widget.Context, _ event.Event) bool {
	return false
}

// Children returns nil because the dialog's content is rendered via the
// overlay surface, not as a direct child.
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
	if w.cfg.readonlyTitleSignal != nil {
		b := state.BindToScheduler(w.cfg.readonlyTitleSignal, w, sched)
		w.AddBinding(b)
	} else if w.cfg.titleSignal != nil {
		b := state.BindToScheduler(w.cfg.titleSignal, w, sched)
		w.AddBinding(b)
	}
}

// Unmount is called when the dialog is removed from the widget tree.
// Implements [widget.Lifecycle].
func (w *Widget) Unmount() {
	// Bindings are cleaned up automatically by WidgetBase.CleanupBindings().
}

// restorePreviousFocus returns focus to the widget that had it before Show,
// if it is still part of a live tree and focusable.
func (w *Widget) restorePreviousFocus(ctx widget.Context) {
	prev := w.previousFocus
	w.previousFocus = nil
	if prev == nil || widget.IsDetached(prev) {
		return
	}
	if f, ok := prev.(widget.Focusable); ok && !f.IsFocusable() {
		return
	}
	ctx.RequestFocus(prev)
}

// dialogContentBounds returns the absolute rect available to the dialog content
// inside dialogBounds: within the surface padding, below the title area and
// above the action area. The dialog materializes the content at this rect.
func dialogContentBounds(dialogBounds geometry.Rect) geometry.Rect {
	return geometry.Rect{
		Min: geometry.Pt(dialogBounds.Min.X+contentPadding, dialogBounds.Min.Y+titleAreaHeight),
		Max: geometry.Pt(dialogBounds.Max.X-contentPadding, dialogBounds.Max.Y-actionAreaHeight),
	}
}

// setLayoutBounds sets bounds on a widget that supports it.
func setLayoutBounds(w widget.Widget, bounds geometry.Rect) {
	if setter, ok := w.(interface{ SetBounds(geometry.Rect) }); ok {
		setter.SetBounds(bounds)
	}
}

// widgetInTree reports whether target is root or one of its descendants.
func widgetInTree(root, target widget.Widget) bool {
	if root == nil || target == nil {
		return false
	}
	if root == target {
		return true
	}
	for _, child := range root.Children() {
		if widgetInTree(child, target) {
			return true
		}
	}
	return false
}

// collectContentFocusables appends the focusable widgets of w's subtree in
// depth-first tab order, using the same eligibility rules as the window focus
// manager: skip invisible and disabled subtrees; include widgets that report
// IsFocusable.
func collectContentFocusables(w widget.Widget, out *[]widget.Focusable) {
	if w == nil {
		return
	}
	if vis, ok := w.(interface{ IsVisible() bool }); ok && !vis.IsVisible() {
		return
	}
	if en, ok := w.(interface{ IsEnabled() bool }); ok && !en.IsEnabled() {
		return
	}
	if f, ok := w.(widget.Focusable); ok && f.IsFocusable() {
		*out = append(*out, f)
	}
	for _, child := range w.Children() {
		collectContentFocusables(child, out)
	}
}

// computeDialogBounds calculates the centered dialog surface bounds within the
// given window size.
//
// It also lays the content widget out. The dialog is what gives the content a
// size: the surface fills the window, so nothing else would lay it out, and a
// container drawn without a layout draws nothing, because its children keep
// empty bounds (#241). The measured content height is part of the dialog
// height, so the content is not clipped to the padding alone.
func (w *Widget) computeDialogBounds(ctx widget.Context, windowSize geometry.Size) geometry.Rect {
	// Query LayoutMetrics from painter (type assert with default fallback).
	lm := resolveDialogLayoutMetrics(w.painter)

	maxW := w.cfg.maxWidth
	if maxW <= 0 {
		maxW = lm.DialogMaxWidth()
	}

	// Constrain to window bounds.
	availW := windowSize.Width * windowMargin
	availH := windowSize.Height * windowMargin

	if maxW > availW {
		maxW = availW
	}
	if maxW < minDialogWidth && availW >= minDialogWidth {
		maxW = minDialogWidth
	}

	// Lay the content out within the width the dialog will have, and take its
	// height into the dialog height.
	contentH := availH - titleAreaHeight - actionAreaHeight - contentPadding*2
	if contentH < 0 {
		contentH = 0
	}
	var contentSize geometry.Size
	if w.cfg.content != nil {
		contentSize = w.cfg.content.Layout(
			ctx,
			geometry.BoxConstraints(0, maxW-contentPadding*2, 0, contentH),
		)
	}

	dialogH := titleAreaHeight + actionAreaHeight + contentSize.Height
	if w.cfg.content != nil {
		dialogH += contentPadding * 2 // content padding top + bottom
	}

	maxH := w.cfg.maxHeight
	if maxH <= 0 || maxH > availH {
		maxH = availH
	}
	if dialogH > maxH {
		dialogH = maxH
	}
	if dialogH < minDialogHeight {
		dialogH = minDialogHeight
	}

	// Center in window.
	x := (windowSize.Width - maxW) / 2
	y := (windowSize.Height - dialogH) / 2

	return geometry.NewRect(x, y, maxW, dialogH)
}

// computeActionRects pre-computes action button rects using MeasureText for
// accurate text measurement. This is the preferred path when a canvas is
// available (during Draw). Buttons are laid out right-to-left.
func computeActionRects(canvas widget.Canvas, dialogBounds geometry.Rect, actions []Action) []geometry.Rect {
	if len(actions) == 0 {
		return nil
	}

	rects := make([]geometry.Rect, len(actions))
	x := dialogBounds.Max.X - dialogPadding
	y := dialogBounds.Max.Y - dialogPadding - actionHeight

	for i := len(actions) - 1; i >= 0; i-- {
		textW := canvas.MeasureText(actions[i].Label, actionFontSize, false)
		btnWidth := textW + actionPaddingX*2
		x -= btnWidth
		rects[i] = geometry.NewRect(x, y, btnWidth, actionHeight)
		x -= actionSpacing
	}
	return rects
}

// computeActionRectsLegacy computes action button rects using the character
// count estimate. Used for hit-testing when no canvas is available.
func computeActionRectsLegacy(dialogBounds geometry.Rect, actions []Action) []geometry.Rect {
	if len(actions) == 0 {
		return nil
	}

	rects := make([]geometry.Rect, len(actions))
	x := dialogBounds.Max.X - dialogPadding
	y := dialogBounds.Max.Y - dialogPadding - actionHeight

	for i := len(actions) - 1; i >= 0; i-- {
		btnWidth := float32(len(actions[i].Label))*actionCharWidth + actionPaddingX*2
		x -= btnWidth
		rects[i] = geometry.NewRect(x, y, btnWidth, actionHeight)
		x -= actionSpacing
	}
	return rects
}

// Compile-time interface checks.
var (
	_ widget.Widget    = (*Widget)(nil)
	_ widget.Lifecycle = (*Widget)(nil)
)

// surfaceWidget is the overlay widget that renders the backdrop and dialog
// surface and routes input to the dialog content and action buttons. It
// implements [overlay.Overlay] to participate in the overlay stack.
type surfaceWidget struct {
	widget.WidgetBase
	dialog     *Widget
	ctx        widget.Context
	focusIndex int // index of focused action button (-1 = none, or content focused)

	// Last computed surface and content geometry, refreshed by Layout, Draw
	// and press handling. Used by wheel/event routing without re-running
	// content layout on every event.
	dialogBounds  geometry.Rect
	contentBounds geometry.Rect
	boundsValid   bool
}

// newSurfaceWidget creates a new surface widget for rendering the dialog overlay.
func newSurfaceWidget(d *Widget, ctx widget.Context) *surfaceWidget {
	s := &surfaceWidget{
		dialog:     d,
		ctx:        ctx,
		focusIndex: -1,
	}
	s.SetVisible(true)
	s.SetEnabled(true)

	// Set initial focus to the default action.
	for i, a := range d.cfg.actions {
		if a.Default {
			s.focusIndex = i
		}
	}
	// If no default, focus the last action (common UX pattern).
	if s.focusIndex < 0 && len(d.cfg.actions) > 0 {
		s.focusIndex = len(d.cfg.actions) - 1
	}

	return s
}

// recomputeBounds lays the content out for the current window size, records
// the surface and content rects, and gives the content its absolute bounds so
// event dispatch and hit-testing use the same geometry as drawing.
func (s *surfaceWidget) recomputeBounds(ctx widget.Context) (geometry.Rect, geometry.Rect) {
	dialogBounds := s.dialog.computeDialogBounds(ctx, ctx.WindowSize())
	contentBounds := dialogContentBounds(dialogBounds)
	s.dialogBounds = dialogBounds
	s.contentBounds = contentBounds
	s.boundsValid = true
	if content := s.dialog.cfg.content; content != nil {
		setLayoutBounds(content, contentBounds)
	}
	return dialogBounds, contentBounds
}

// ensureBounds returns the last computed geometry, computing it once if no
// layout or draw has run yet.
func (s *surfaceWidget) ensureBounds(ctx widget.Context) (geometry.Rect, geometry.Rect) {
	if !s.boundsValid {
		return s.recomputeBounds(ctx)
	}
	return s.dialogBounds, s.contentBounds
}

// Layout fills the entire window and lays the dialog content out.
func (s *surfaceWidget) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	windowSize := ctx.WindowSize()
	size := constraints.Constrain(windowSize)
	s.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
	s.recomputeBounds(ctx)
	return size
}

// Draw renders the backdrop and dialog surface.
func (s *surfaceWidget) Draw(ctx widget.Context, canvas widget.Canvas) {
	if canvas == nil {
		return
	}

	d := s.dialog

	// Draw backdrop.
	backdropColor := defaultBackdropColor
	canvas.DrawRect(s.Bounds(), backdropColor)

	// Compute dialog bounds (and lay the content out).
	dialogBounds, _ := s.recomputeBounds(ctx)

	// Pre-compute action button rects using MeasureText (ADR-034 Phase 4).
	actionRects := computeActionRects(canvas, dialogBounds, d.cfg.actions)

	// Delegate to painter for the dialog surface.
	d.painter.PaintDialog(canvas, PaintState{
		Title:       d.cfg.ResolvedTitle(),
		HasContent:  d.cfg.content != nil,
		Actions:     d.cfg.actions,
		Focused:     s.focusIndex >= 0,
		Bounds:      dialogBounds,
		ActionRects: actionRects,
	})

	// Draw content widget if present. StampScreenOrigin records the content's
	// window-space origin (its bounds are absolute; the surface is at the
	// window origin) so ScreenBounds-based hit-testing, hover and gesture
	// coordinate conversion address the content and its descendants.
	if d.cfg.content != nil {
		widget.StampScreenOrigin(d.cfg.content, canvas)
		d.cfg.content.Draw(ctx, canvas)
	}
}

// Event handles input events for the dialog overlay.
func (s *surfaceWidget) Event(ctx widget.Context, e event.Event) bool {
	switch ev := e.(type) {
	case *event.KeyEvent:
		return s.handleKeyEvent(ctx, ev)
	case *event.MouseEvent:
		return s.handleMouseEvent(ctx, ev)
	case *event.WheelEvent:
		return s.handleWheelEvent(ctx, ev)
	default:
		// Modal: consume all events to prevent interaction with background.
		return true
	}
}

// handleKeyEvent processes keyboard events.
func (s *surfaceWidget) handleKeyEvent(ctx widget.Context, e *event.KeyEvent) bool {
	d := s.dialog
	content := d.cfg.content

	if e.KeyType != event.KeyPress && e.KeyType != event.KeyRepeat {
		// Key releases are still consumed for modality, but focused content
		// widgets need them: buttons activate on Enter/Space release.
		if e.KeyType == event.KeyRelease && content != nil {
			_ = content.Event(ctx, e)
			s.syncFocusWithContent(ctx)
		}
		return true
	}

	// A click or earlier RequestFocus may have moved focus into the content;
	// that clears action focus until Tab returns to an action.
	s.syncFocusWithContent(ctx)

	switch e.Key {
	case event.KeyEscape:
		if d.cfg.escToClose {
			d.doClose(ctx)
		}
		return true

	case event.KeyTab:
		// A focused content widget may claim Tab (e.g. an editor); same rule
		// as the window focus manager's KeyGrabber escape hatch. Only content
		// focus counts: a KeyGrabber left focused in the background tree must
		// not swallow the dialog's Tab navigation.
		if content != nil {
			if fw := ctx.FocusedWidget(); fw != nil && widgetInTree(content, fw) {
				if g, ok := fw.(widget.KeyGrabber); ok && g.GrabsKey(e.Key) {
					_ = content.Event(ctx, e)
					return true
				}
			}
		}
		s.cycleFocus(ctx, e.IsShift())
		return true

	case event.KeyEnter, event.KeySpace:
		if s.focusIndex >= 0 && s.focusIndex < len(d.cfg.actions) {
			action := d.cfg.actions[s.focusIndex]
			if action.OnClick != nil {
				action.OnClick()
			}
			d.doClose(ctx)
			return true
		}
		if content != nil {
			_ = content.Event(ctx, e)
			s.syncFocusWithContent(ctx)
		}
		return true

	default:
		// Route keys (characters, arrows, shortcuts, layout text) to the
		// content tree unchanged; focused content widgets decide to consume.
		if content != nil {
			_ = content.Event(ctx, e)
			s.syncFocusWithContent(ctx)
		}
		return true // modal: consume all keys
	}
}

// cycleFocus moves focus to the next or previous focusable in the dialog's
// tab ring: the content focusables in depth-first order, then the actions.
func (s *surfaceWidget) cycleFocus(ctx widget.Context, reverse bool) {
	focusables := s.contentFocusables()
	nActions := len(s.dialog.cfg.actions)
	n := len(focusables) + nActions
	if n == 0 {
		return
	}

	// Locate the current position in the ring. Action focus is tracked by
	// focusIndex; content focus lives in the context (ctx.FocusedWidget).
	cur := -1
	if s.focusIndex >= 0 && s.focusIndex < nActions {
		cur = len(focusables) + s.focusIndex
	} else if fw := ctx.FocusedWidget(); fw != nil {
		for i, f := range focusables {
			if fwWidget, ok := f.(widget.Widget); ok && fwWidget == fw {
				cur = i
				break
			}
		}
	}

	var next int
	switch {
	case cur < 0 && reverse:
		next = n - 1
	case cur < 0:
		next = 0
	case reverse:
		next = (cur - 1 + n) % n
	default:
		next = (cur + 1) % n
	}

	s.applyFocus(ctx, focusables, next)
}

// applyFocus moves focus to ring position idx: a content focusable or an
// action button.
func (s *surfaceWidget) applyFocus(ctx widget.Context, focusables []widget.Focusable, idx int) {
	if idx < len(focusables) {
		s.applyContentFocus(ctx, focusables, idx)
	} else {
		s.applyActionFocus(ctx, idx-len(focusables))
	}
	// ADR-028: visual only — focus highlight moved between content and actions.
	s.SetNeedsRedraw(true)
	ctx.InvalidateRect(s.Bounds())
}

// applyContentFocus gives focus to a content focusable.
func (s *surfaceWidget) applyContentFocus(ctx widget.Context, focusables []widget.Focusable, idx int) {
	s.focusIndex = -1
	if fw, ok := focusables[idx].(widget.Widget); ok {
		ctx.RequestFocus(fw)
		return
	}
	// Focusable not backed by a widget: still update its state.
	for i, f := range focusables {
		f.SetFocused(i == idx)
	}
}

// applyActionFocus moves focus to the indexed action, releasing any content
// focus first.
func (s *surfaceWidget) applyActionFocus(ctx widget.Context, actionIndex int) {
	if cur := ctx.FocusedWidget(); cur != nil && widgetInTree(s.dialog.cfg.content, cur) {
		ctx.ReleaseFocus(cur)
	}
	s.focusIndex = actionIndex
}

// contentFocusables returns the focusable widgets of the dialog content in
// depth-first tab order.
func (s *surfaceWidget) contentFocusables() []widget.Focusable {
	var focusables []widget.Focusable
	collectContentFocusables(s.dialog.cfg.content, &focusables)
	return focusables
}

// syncFocusWithContent clears action focus when focus is inside the content
// (a content widget called ctx.RequestFocus on click, Tab or programmatically).
func (s *surfaceWidget) syncFocusWithContent(ctx widget.Context) {
	if s.focusIndex < 0 || s.dialog.cfg.content == nil {
		return
	}
	if fw := ctx.FocusedWidget(); fw != nil && widgetInTree(s.dialog.cfg.content, fw) {
		s.focusIndex = -1
		s.SetNeedsRedraw(true)
		ctx.InvalidateRect(s.Bounds())
	}
}

// releaseContentFocus releases focus held by a content widget and restores
// the focus that was active before the dialog opened. Idempotent.
func (s *surfaceWidget) releaseContentFocus(ctx widget.Context) {
	if content := s.dialog.cfg.content; content != nil {
		if cur := ctx.FocusedWidget(); cur != nil && widgetInTree(content, cur) {
			ctx.ReleaseFocus(cur)
		}
	}
	s.dialog.restorePreviousFocus(ctx)
}

// handleWheelEvent routes wheel events inside the content area to the content;
// the modal dialog consumes everything.
func (s *surfaceWidget) handleWheelEvent(ctx widget.Context, e *event.WheelEvent) bool {
	if content := s.dialog.cfg.content; content != nil {
		_, contentBounds := s.ensureBounds(ctx)
		if contentBounds.Contains(e.Position) {
			_ = content.Event(ctx, e)
		}
	}
	return true
}

// handleMouseEvent processes mouse events.
func (s *surfaceWidget) handleMouseEvent(ctx widget.Context, e *event.MouseEvent) bool {
	d := s.dialog
	content := d.cfg.content

	if e.MouseType != event.MousePress {
		// Non-press mouse events (hover, drag, release, double-click) go to
		// the content tree like in any container: Box dispatch applies the
		// bounds test and translates coordinates, so a release outside a
		// pressed child cancels it and drags keep working while captured.
		if content != nil {
			_ = content.Event(ctx, e)
		}
		return true
	}

	dialogBounds, contentBounds := s.recomputeBounds(ctx)

	if !dialogBounds.Contains(e.Position) {
		// Click on backdrop.
		if d.cfg.dismissible {
			d.doClose(ctx)
		}
		return true
	}

	// Check if click is on an action button.
	if s.handleActionClick(ctx, e, dialogBounds) {
		return true
	}

	// Click inside the dialog content: forward in window coordinates. The
	// content's bounds are absolute, so its own dispatch (Box subtracts
	// Bounds().Min) delivers parent-local coordinates to the widgets.
	if content != nil && contentBounds.Contains(e.Position) {
		_ = content.Event(ctx, e)
		s.syncFocusWithContent(ctx)
	}

	return true
}

// handleActionClick checks if a mouse press hit an action button and activates
// it. Returns true when an action was hit (the dialog closes).
func (s *surfaceWidget) handleActionClick(ctx widget.Context, e *event.MouseEvent, dialogBounds geometry.Rect) bool {
	d := s.dialog
	if len(d.cfg.actions) == 0 {
		return false
	}

	// Use the same pre-computed rects as painting (ADR-034 Phase 4).
	// Fall back to legacy charWidth estimate if no canvas available.
	actionRects := computeActionRectsLegacy(dialogBounds, d.cfg.actions)

	for i, rect := range actionRects {
		if rect.Contains(e.Position) {
			action := d.cfg.actions[i]
			if action.OnClick != nil {
				action.OnClick()
			}
			d.doClose(ctx)
			return true
		}
	}
	return false
}

// Children exposes the dialog content so mount/unmount, dirty propagation,
// hit-testing, hover and the gesture walker reach the widgets inside the
// overlay while the dialog is shown.
func (s *surfaceWidget) Children() []widget.Widget {
	if s.dialog.cfg.content != nil {
		return []widget.Widget{s.dialog.cfg.content}
	}
	return nil
}

// Mount is a no-op: content subtree mounting happens through MountTree, which
// reaches the content via Children.
func (s *surfaceWidget) Mount(_ widget.Context) {}

// Unmount releases focus held by content when the overlay is removed by a
// path that does not run Widget.Close (PopOverlay, stack truncation, Close).
func (s *surfaceWidget) Unmount() {
	s.releaseContentFocus(s.ctx)
}

// Dismiss is called by the overlay stack when the overlay should close.
func (s *surfaceWidget) Dismiss() {
	s.dialog.doClose(s.ctx)
}

// Compile-time checks.
var _ widget.Lifecycle = (*surfaceWidget)(nil)

// Modal returns true; dialogs always block interaction with the background.
func (s *surfaceWidget) Modal() bool {
	return true
}
