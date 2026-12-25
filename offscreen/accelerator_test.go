package offscreen_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"log/slog"
	"strings"
	"testing"

	"github.com/gogpu/gg"
	"github.com/gogpu/ui"
	"github.com/gogpu/ui/offscreen"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
)

// queueAccelerator queues filled shapes like the GPU accelerator does and
// writes them to the pixmap only on Flush.
type queueAccelerator struct {
	queued   []image.Rectangle
	flushErr error
}

func (a *queueAccelerator) Name() string                        { return "queue" }
func (a *queueAccelerator) Init() error                         { return nil }
func (a *queueAccelerator) Close()                              {}
func (a *queueAccelerator) CanAccelerate(gg.AcceleratedOp) bool { return true }

func (a *queueAccelerator) FillPath(gg.GPURenderTarget, *gg.Path, *gg.Paint) error {
	return gg.ErrFallbackToCPU
}

func (a *queueAccelerator) StrokePath(gg.GPURenderTarget, *gg.Path, *gg.Paint) error {
	return gg.ErrFallbackToCPU
}

func (a *queueAccelerator) FillShape(_ gg.GPURenderTarget, s gg.DetectedShape, _ *gg.Paint) error {
	a.queued = append(a.queued, image.Rect(
		int(s.CenterX-s.Width/2), int(s.CenterY-s.Height/2),
		int(s.CenterX+s.Width/2), int(s.CenterY+s.Height/2),
	))
	return nil
}

func (a *queueAccelerator) StrokeShape(gg.GPURenderTarget, gg.DetectedShape, *gg.Paint) error {
	return gg.ErrFallbackToCPU
}

func (a *queueAccelerator) Flush(target gg.GPURenderTarget) error {
	queued := a.queued
	a.queued = nil
	if a.flushErr != nil {
		return a.flushErr
	}
	dst := &image.RGBA{Pix: target.Data, Stride: target.Stride, Rect: image.Rect(0, 0, target.Width, target.Height)}
	for _, r := range queued {
		draw.Draw(dst, r, image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	}
	return nil
}

func registerAccelerator(t *testing.T, a gg.GPUAccelerator) {
	t.Helper()
	if err := gg.RegisterAccelerator(a); err != nil {
		t.Fatalf("RegisterAccelerator: %v", err)
	}
	t.Cleanup(gg.CloseAccelerator)
}

func TestRender_FlushesAccelerator(t *testing.T) {
	registerAccelerator(t, &queueAccelerator{})

	r := offscreen.NewRenderer(100, 100, offscreen.WithBackground(widget.ColorWhite))
	r.Render(primitives.Box().Background(widget.ColorRed).Width(50).Height(50))

	red, white := color.RGBA{R: 255, A: 255}, color.RGBA{R: 255, G: 255, B: 255, A: 255}
	if got := r.Image().RGBAAt(25, 25); got != red {
		t.Errorf("pixel inside the box = %v, want %v", got, red)
	}
	if got := r.Image().RGBAAt(75, 75); got != white {
		t.Errorf("pixel outside the box = %v, want %v", got, white)
	}
}

func TestRender_LogsFlushError(t *testing.T) {
	registerAccelerator(t, &queueAccelerator{flushErr: errors.New("device lost")})

	var logs bytes.Buffer
	previous := ui.Logger()
	ui.SetLogger(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { ui.SetLogger(previous) })

	r := offscreen.NewRenderer(100, 100)
	r.Render(primitives.Box().Background(widget.ColorRed).Width(50).Height(50))

	if r.Image() == nil {
		t.Error("Image() returned nil after a failed flush")
	}
	if !strings.Contains(logs.String(), "device lost") {
		t.Errorf("log = %q, want the flush error", logs.String())
	}
}
