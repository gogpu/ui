package app_test

import (
	"testing"

	"github.com/gogpu/ui/app"
	"github.com/gogpu/ui/core/menu"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/uitest"
)

type submenuFixture struct {
	app    *app.App
	window *app.Window
	menu   *menu.ContextMenu
	picked []string
}

func newSubmenuFixture(t *testing.T) *submenuFixture {
	t.Helper()
	f := &submenuFixture{app: app.New()}
	f.window = f.app.Window()
	pick := func(label string) func() {
		return func() { f.picked = append(f.picked, label) }
	}
	f.app.SetRoot(primitives.Box())
	f.window.HandleResize(800, 600)
	f.app.Frame()
	f.menu = menu.NewContextMenu([]menu.MenuItem{
		menu.SubMenu("Export",
			menu.Item("PDF", "", pick("PDF")),
			menu.SubMenu("Image", menu.Item("PNG", "", pick("PNG"))),
		),
		menu.Item("Close", "", pick("Close")),
	})
	f.menu.Show(f.window.Context(), geometry.Pt(200, 200))
	f.app.Frame()
	return f
}

func (f *submenuFixture) mouse(kind event.MouseEventType, pos geometry.Point) {
	button := event.ButtonNone
	if kind == event.MousePress {
		button = event.ButtonLeft
	}
	f.app.HandleEvent(event.NewMouseEvent(kind, button, 0, pos, pos, event.ModNone))
	f.app.Frame()
}

func (f *submenuFixture) wantOverlays(t *testing.T, step string, want int) {
	t.Helper()
	if got := f.window.OverlayCount(); got != want {
		t.Fatalf("%s: %d overlays, want %d", step, got, want)
	}
}

func row(p menu.PanelState, index int) geometry.Point {
	return geometry.Pt(p.Bounds().Min.X+10, p.Bounds().Min.Y+20+float32(index)*36)
}

func TestContextMenuSubmenu_ShownBesideParent(t *testing.T) {
	f := newSubmenuFixture(t)
	f.wantOverlays(t, "menu shown", 1)

	f.mouse(event.MouseMove, row(f.menu.Panel(), 0))
	f.wantOverlays(t, "submenu hovered", 2)
	sub := f.menu.Panel().SubMenuPanel()
	if content := f.window.OverlayContentWidgets(); content[1] != sub {
		t.Error("the top overlay does not show the submenu panel")
	}
	canvas := &uitest.MockCanvas{}
	f.window.DrawTo(canvas)
	drawn := false
	for _, text := range canvas.Texts {
		drawn = drawn || text.Text == "PDF"
	}
	if !drawn {
		t.Error("the submenu items are not painted")
	}

	f.mouse(event.MouseMove, row(sub, 1))
	f.wantOverlays(t, "nested submenu hovered", 3)
}

func TestContextMenuSubmenu_ClickSelectsNestedItem(t *testing.T) {
	f := newSubmenuFixture(t)
	f.mouse(event.MouseMove, row(f.menu.Panel(), 0))
	f.mouse(event.MouseMove, row(f.menu.Panel().SubMenuPanel(), 1))
	f.mouse(event.MousePress, row(f.menu.Panel().SubMenuPanel().SubMenuPanel(), 0))

	if len(f.picked) != 1 || f.picked[0] != "PNG" {
		t.Errorf("picked %v, want [PNG]", f.picked)
	}
	f.wantOverlays(t, "item picked", 0)
}

func TestContextMenuSubmenu_ParentStaysInteractive(t *testing.T) {
	f := newSubmenuFixture(t)
	parent := f.menu.Panel()
	f.mouse(event.MouseMove, row(parent, 0))
	f.mouse(event.MouseMove, row(parent, 1))
	f.wantOverlays(t, "sibling hovered", 1)

	f.mouse(event.MouseMove, row(parent, 0))
	f.mouse(event.MousePress, row(parent, 1))
	if len(f.picked) != 1 || f.picked[0] != "Close" {
		t.Errorf("picked %v, want [Close]", f.picked)
	}
	f.wantOverlays(t, "sibling picked", 0)
}

func TestContextMenuSubmenu_PressOutsideClosesTheWholeMenu(t *testing.T) {
	f := newSubmenuFixture(t)
	f.mouse(event.MouseMove, row(f.menu.Panel(), 0))
	f.mouse(event.MouseMove, row(f.menu.Panel().SubMenuPanel(), 1))
	f.mouse(event.MousePress, geometry.Pt(20, 20))

	if f.menu.IsOpen() {
		t.Error("the menu is still open")
	}
	f.wantOverlays(t, "outside press", 0)
}

func TestContextMenuSubmenu_KeyboardClosesOneLevel(t *testing.T) {
	f := newSubmenuFixture(t)
	press := func(key event.Key) {
		f.app.HandleEvent(event.NewKeyEvent(event.KeyPress, key, 0, event.ModNone))
		f.app.Frame()
	}
	press(event.KeyDown)
	press(event.KeyRight)
	f.wantOverlays(t, "right", 2)
	press(event.KeyLeft)
	f.wantOverlays(t, "left", 1)
	press(event.KeyRight)
	press(event.KeyDown)
	press(event.KeyEnter)
	if len(f.picked) != 1 || f.picked[0] != "PDF" {
		t.Errorf("picked %v, want [PDF]", f.picked)
	}
	f.wantOverlays(t, "enter", 0)
}

func TestContextMenuSubmenu_SwitchReplacesOpenSubmenu(t *testing.T) {
	application := app.New()
	window := application.Window()
	application.SetRoot(primitives.Box())
	window.HandleResize(800, 600)
	application.Frame()
	cm := menu.NewContextMenu([]menu.MenuItem{
		menu.SubMenu("Export", menu.Item("PDF", "", nil)),
		menu.SubMenu("Share", menu.Item("Mail", "", nil)),
	})
	cm.Show(window.Context(), geometry.Pt(200, 200))
	application.Frame()

	for index := range 2 {
		pos := row(cm.Panel(), index)
		application.HandleEvent(event.NewMouseEvent(event.MouseMove, event.ButtonNone, 0, pos, pos, event.ModNone))
		application.Frame()
		content := window.OverlayContentWidgets()
		if len(content) != 2 || content[1] != cm.Panel().SubMenuPanel() {
			t.Fatalf("item %d: the overlays are not the menu and its open submenu", index)
		}
	}
	cm.Hide(window.Context())
	if got := window.OverlayCount(); got != 0 {
		t.Errorf("hiding the menu left %d overlays, want 0", got)
	}
}

func TestBarSubmenu_ShownAndSelectable(t *testing.T) {
	application := app.New()
	window := application.Window()
	picked := false
	bar := menu.NewBar([]menu.TopMenu{
		menu.BarMenu("File", menu.SubMenu("Export", menu.Item("PDF", "", func() { picked = true }))),
	})
	application.SetRoot(bar)
	window.HandleResize(800, 600)
	application.Frame()
	bar.SetFocused(true)
	for i, key := range []event.Key{event.KeyDown, event.KeyDown, event.KeyRight, event.KeyDown, event.KeyEnter} {
		application.HandleEvent(event.NewKeyEvent(event.KeyPress, key, 0, event.ModNone))
		application.Frame()
		if i == 2 && window.OverlayCount() != 2 {
			t.Fatalf("submenu opened: %d overlays, want 2", window.OverlayCount())
		}
	}
	if !picked || window.OverlayCount() != 0 {
		t.Errorf("picked=%v with %d overlays, want true with 0", picked, window.OverlayCount())
	}
}
