package render

import (
	"slices"
	"testing"

	"github.com/gogpu/gg/scene"
	"github.com/gogpu/gg/text"
	"github.com/gogpu/ui/internal/render/fonts"
	"github.com/gogpu/ui/widget"
)

// caretSamples mix kerned pairs, a plain word, a multi-byte rune and the empty
// string, so the rune/byte distinction in the cluster walk is covered.
var caretSamples = []string{
	"",
	"A",
	"AV Wave",
	"To The Top",
	"hello world",
	"café — naïve",
}

func TestCanvasesImplementTextCaretPositioner(t *testing.T) {
	var _ widget.TextCaretPositioner = (*Canvas)(nil)
	var _ widget.TextCaretPositioner = (*SceneCanvas)(nil)
}

// TestCaretOffsetsContract pins the shape of the result every caller relies on:
// one entry per rune boundary, starting at zero and never going backwards.
func TestCaretOffsetsContract(t *testing.T) {
	const fontSize float32 = 14

	canvases := map[string]widget.TextCaretPositioner{
		"Canvas":      newTestCanvas(400, 60),
		"SceneCanvas": NewSceneCanvas(scene.NewScene(), 400, 60),
	}

	for name, canvas := range canvases {
		t.Run(name, func(t *testing.T) {
			for _, s := range caretSamples {
				offsets := canvas.CaretOffsets(s, fontSize, false)
				if want := len([]rune(s)) + 1; len(offsets) != want {
					t.Errorf("CaretOffsets(%q): %d entries, want %d", s, len(offsets), want)
					continue
				}
				if offsets[0] != 0 {
					t.Errorf("CaretOffsets(%q)[0] = %v, want 0", s, offsets[0])
				}
				for i := 1; i < len(offsets); i++ {
					if offsets[i] < offsets[i-1] {
						t.Errorf("CaretOffsets(%q) decreases at %d: %v then %v",
							s, i, offsets[i-1], offsets[i])
					}
				}
			}
		})
	}
}

// TestCaretOffsetsMatchTheShapedRun checks the offsets against the glyph run
// the renderer positions from. [scene.Scene.DrawText] shapes the whole string
// and encodes each glyph at its shaped X, so the shaped pen positions are
// where the characters actually begin.
func TestCaretOffsetsMatchTheShapedRun(t *testing.T) {
	const fontSize float32 = 14

	source, err := text.NewFontSource(fonts.InterRegular)
	if err != nil {
		t.Fatalf("load default font: %v", err)
	}
	face := source.Face(float64(fontSize))

	canvases := map[string]widget.TextCaretPositioner{
		"Canvas":      newTestCanvas(400, 60),
		"SceneCanvas": NewSceneCanvas(scene.NewScene(), 400, 60),
	}

	for name, canvas := range canvases {
		t.Run(name, func(t *testing.T) {
			for _, s := range caretSamples {
				runes := []rune(s)
				glyphs := text.Shape(s, face)
				offsets := canvas.CaretOffsets(s, fontSize, false)

				var (
					x float64
					g int
				)
				for i := 1; i <= len(runes); i++ {
					for g < len(glyphs) && glyphs[g].Cluster < i {
						x += glyphs[g].XAdvance
						g++
					}
					if diff := offsets[i] - float32(x); diff > 0.01 || diff < -0.01 {
						t.Errorf("CaretOffsets(%q)[%d] = %.4f, glyph begins at %.4f",
							s, i, offsets[i], x)
					}
				}
			}
		})
	}
}

// TestCaretOffsetsAgreeAcrossCanvases keeps the two implementations from
// drifting apart: a caret recorded into a scene and one drawn straight to a
// context resolve the same font, so they must place it identically.
func TestCaretOffsetsAgreeAcrossCanvases(t *testing.T) {
	const fontSize float32 = 14

	direct := newTestCanvas(400, 60)
	recorded := NewSceneCanvas(scene.NewScene(), 400, 60)

	for _, bold := range []bool{false, true} {
		for _, s := range caretSamples {
			a := direct.CaretOffsets(s, fontSize, bold)
			b := recorded.CaretOffsets(s, fontSize, bold)
			if len(a) != len(b) {
				t.Fatalf("CaretOffsets(%q, bold=%v): %d vs %d entries", s, bold, len(a), len(b))
			}
			for i := range a {
				if a[i] != b[i] {
					t.Errorf("CaretOffsets(%q, bold=%v)[%d]: Canvas %v, SceneCanvas %v",
						s, bold, i, a[i], b[i])
				}
			}
		}
	}
}

// TestCaretOffsetsWithoutAFace checks the fallback used when no font loaded:
// every rune advances by the same average width MeasureText assumes.
func TestCaretOffsetsWithoutAFace(t *testing.T) {
	const fontSize float32 = 10

	offsets := caretOffsets(nil, "café", fontSize)
	want := []float32{0, 5, 10, 15, 20}
	if len(offsets) != len(want) {
		t.Fatalf("caretOffsets(nil, %q): %d entries, want %d", "café", len(offsets), len(want))
	}
	for i := range want {
		if offsets[i] != want[i] {
			t.Errorf("caretOffsets(nil, %q)[%d] = %v, want %v", "café", i, offsets[i], want[i])
		}
	}
}

// visualShaper returns glyphs in display order with logical rune indices.
type visualShaper []text.ShapedGlyph

func (s visualShaper) Shape(string, text.Face) []text.ShapedGlyph {
	return s
}

func TestCaretOffsetsVisualOrder(t *testing.T) {
	old := text.GetShaper()
	t.Cleanup(func() { text.SetShaper(old) })
	direct := newTestCanvas(400, 60)
	recorded := NewSceneCanvas(scene.NewScene(), 400, 60)
	for _, tc := range []struct {
		name, input string
		glyphs      visualShaper
		want        []float32
	}{
		{"descending", "كتب", visualShaper{
			{Cluster: 2, XAdvance: 13}, {Cluster: 1, XAdvance: 8}, {Cluster: 0, XAdvance: 5},
		}, []float32{0, 5, 13, 26}},
		{"mixed", "aאבb", visualShaper{
			{Cluster: 0, XAdvance: 4}, {Cluster: 2, XAdvance: 9}, {Cluster: 1, XAdvance: 7}, {Cluster: 3, XAdvance: 3},
		}, []float32{0, 4, 11, 20, 23}},
		{"shared", "abcd", visualShaper{
			{Cluster: 3, XAdvance: 5}, {Cluster: 1, XAdvance: 6}, {Cluster: 1, XAdvance: 2}, {Cluster: 0, XAdvance: 3},
		}, []float32{0, 3, 11, 11, 16}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text.SetShaper(tc.glyphs)
			for _, c := range []widget.TextCaretPositioner{direct, recorded} {
				if got := c.CaretOffsets(tc.input, 16, false); !slices.Equal(got, tc.want) {
					t.Errorf("%T.CaretOffsets(%q) = %v, want %v", c, tc.input, got, tc.want)
				}
			}
		})
	}
}
