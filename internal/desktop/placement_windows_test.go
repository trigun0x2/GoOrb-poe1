package desktop

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

func TestPanelAlignment(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	u := overlay{search: trade.Search{Item: item.Item{Base: "Ring"}}}
	defer u.release()
	for _, tc := range []struct {
		area  rect
		dpi   int
		inset int32
	}{
		{rect{Right: 1920, Bottom: 1080}, 96, 666},
		{rect{Left: 127, Top: 54, Right: 1407, Bottom: 774}, 120, 444},
		{rect{Left: -3440, Top: -1440, Right: 0, Bottom: 0}, 144, 887},
		{rect{Left: 1920, Top: 120, Right: 5760, Bottom: 2280}, 192, 1331},
		{rect{Right: 2560, Bottom: 1600}, 96, 986},
	} {
		b := tc.area
		mid := b.Left + (b.Right-b.Left)/2
		for _, x := range []int32{b.Left + 1, b.Left + 123, mid, mid + 1, b.Right - 1} {
			for _, exchange := range []string{"", "Divine Orb"} {
				u.exchange = exchange
				u.layout(point{x, b.Bottom - 13}, b, tc.dpi)
				if x <= mid && u.box.Left != b.Left+tc.inset || x > mid && u.box.Right != b.Right-tc.inset {
					t.Fatalf("x=%d dpi=%d exchange=%q: got %+v for %+v", x, tc.dpi, exchange, u.box, b)
				}
				if u.box.Bottom != b.Bottom || exchange == "" && u.box.Top != b.Top {
					t.Fatal(u.box)
				}
			}
		}
	}
}

func TestOutsideClick(t *testing.T) {
	a := application{ui: overlay{visible: true, canvas: canvas{dpi: 144}, box: rect{Left: -700, Top: 50, Right: -1, Bottom: 1080}}}
	for _, msg := range []uintptr{0x201, 0x204, 0x207, 0x20b} {
		for _, p := range []point{{-700, 50}, {-2, 1079}, {-355, 251}} {
			if a.outsideClick(msg, p) {
				t.Fatal("click inside", msg, p)
			}
		}
		for _, p := range []point{{-701, 50}, {-1, 200}, {-300, 49}, {-300, 1080}, {1250, 0}} {
			if !a.outsideClick(msg, p) {
				t.Fatal("missed outside click", msg, p)
			}
		}
	}
	// Movement, releasing a dragged slider and scrolling never dismiss the panel.
	for _, msg := range []uintptr{0x200, 0x202, 0x205, 0x208, 0x20a, 0x20c, 0x20e} {
		if a.outsideClick(msg, point{1000, 500}) {
			t.Fatal("not a button press", msg)
		}
	}
	a.ui.visible = false
	if a.outsideClick(0x201, point{}) {
		t.Fatal("hidden panel")
	}
}

func TestGameClientArea(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 97, 62, 1280, 720, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(h)
	monitor := rect{Right: 1920, Bottom: 1080}
	if b := gameArea(h, monitor, point{110, 100}); b != (rect{Left: 97, Top: 62, Right: 1377, Bottom: 782}) {
		t.Fatal(b)
	}
	if b := gameArea(h, monitor, point{10, 10}); b != monitor {
		t.Fatal(b)
	}
}
