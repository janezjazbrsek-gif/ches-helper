//go:build windows

package main

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

func init() { runtime.LockOSThread() }

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassExW           = user32.NewProc("RegisterClassExW")
	pCreateWindowExW            = user32.NewProc("CreateWindowExW")
	pDefWindowProcW             = user32.NewProc("DefWindowProcW")
	pGetMessageW                = user32.NewProc("GetMessageW")
	pTranslateMessage           = user32.NewProc("TranslateMessage")
	pDispatchMessageW           = user32.NewProc("DispatchMessageW")
	pPostQuitMessage            = user32.NewProc("PostQuitMessage")
	pPostMessageW               = user32.NewProc("PostMessageW")
	pShowWindow                 = user32.NewProc("ShowWindow")
	pDestroyWindow              = user32.NewProc("DestroyWindow")
	pInvalidateRect             = user32.NewProc("InvalidateRect")
	pBeginPaint                 = user32.NewProc("BeginPaint")
	pEndPaint                   = user32.NewProc("EndPaint")
	pLoadCursorW                = user32.NewProc("LoadCursorW")
	pSetCursor                  = user32.NewProc("SetCursor")
	pGetDC                      = user32.NewProc("GetDC")
	pReleaseDC                  = user32.NewProc("ReleaseDC")
	pGetSystemMetrics           = user32.NewProc("GetSystemMetrics")
	pSetProcessDPIAware         = user32.NewProc("SetProcessDPIAware")
	pSetProcessDpiAwarenessCtx  = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForSystem            = user32.NewProc("GetDpiForSystem")
	pSetWindowDisplayAffinity   = user32.NewProc("SetWindowDisplayAffinity")
	pSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	pSetWindowPos               = user32.NewProc("SetWindowPos")
	pFillRect                   = user32.NewProc("FillRect")
	pFrameRect                  = user32.NewProc("FrameRect")
	pDrawTextW                  = user32.NewProc("DrawTextW")
	pSetCapture                 = user32.NewProc("SetCapture")
	pReleaseCapture             = user32.NewProc("ReleaseCapture")
	pGetClientRect              = user32.NewProc("GetClientRect")
	pSetForegroundWindow        = user32.NewProc("SetForegroundWindow")
	pAdjustWindowRectEx         = user32.NewProc("AdjustWindowRectEx")
	pMessageBoxW                = user32.NewProc("MessageBoxW")
	pCreateCompatibleDC         = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap     = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject               = gdi32.NewProc("SelectObject")
	pDeleteObject               = gdi32.NewProc("DeleteObject")
	pDeleteDC                   = gdi32.NewProc("DeleteDC")
	pBitBlt                     = gdi32.NewProc("BitBlt")
	pGetDIBits                  = gdi32.NewProc("GetDIBits")
	pCreateSolidBrush           = gdi32.NewProc("CreateSolidBrush")
	pCreatePen                  = gdi32.NewProc("CreatePen")
	pCreateFontW                = gdi32.NewProc("CreateFontW")
	pSetTextColor               = gdi32.NewProc("SetTextColor")
	pSetBkMode                  = gdi32.NewProc("SetBkMode")
	pMoveToEx                   = gdi32.NewProc("MoveToEx")
	pLineTo                     = gdi32.NewProc("LineTo")
	pPolygon                    = gdi32.NewProc("Polygon")
	pGetModuleHandleW           = kernel32.NewProc("GetModuleHandleW")
)

type wndclassex struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}
type point struct{ X, Y int32 }
type msgT struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	priv    uint32
}
type rectT struct{ L, T, R, B int32 }
type paintstruct struct {
	hdc      uintptr
	fErase   int32
	rc       rectT
	fRestore int32
	fIncUp   int32
	reserved [32]byte
}
type bitmapinfo struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
	colors          [4]uint32
}

const (
	wmDestroy     = 0x0002
	wmPaint       = 0x000F
	wmClose       = 0x0010
	wmEraseBkgnd  = 0x0014
	wmSetCursor   = 0x0020
	wmKeyDown     = 0x0100
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonDown = 0x0204
	wmUpdate      = 0x8001 // WM_APP+1

	hwndTopmost = ^uintptr(0)
)

func u16(s string) *uint16    { p, _ := syscall.UTF16PtrFromString(s); return p }
func rgb(r, g, b int) uintptr { return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16 }

var (
	hInst    uintptr
	mainWnd  uintptr
	overWnd  uintptr
	selWnd   uintptr
	core     *Core
	scale    = 1.0
	canHide  bool // overlay can be hidden from screenshots
	fontBig  uintptr
	fontMid  uintptr
	fontSm   uintptr
	fontBold uintptr
	fontPc   uintptr
)

func S(v float64) int32 { return int32(math.Round(v * scale)) }

// ------------------------------------------------------------ screen capture

func capture(x, y, w, h int) *Img {
	if w <= 0 || h <= 0 {
		return nil
	}
	sdc, _, _ := pGetDC.Call(0)
	if sdc == 0 {
		return nil
	}
	defer pReleaseDC.Call(0, sdc)
	mdc, _, _ := pCreateCompatibleDC.Call(sdc)
	defer pDeleteDC.Call(mdc)
	bmp, _, _ := pCreateCompatibleBitmap.Call(sdc, uintptr(w), uintptr(h))
	if bmp == 0 {
		return nil
	}
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(mdc, bmp)
	ok, _, _ := pBitBlt.Call(mdc, 0, 0, uintptr(w), uintptr(h), sdc, uintptr(int32(x)), uintptr(int32(y)), 0x00CC0020|0x40000000)
	pSelectObject.Call(mdc, old)
	if ok == 0 {
		return nil
	}
	img := &Img{W: w, H: h, Pix: make([]byte, w*h*4)}
	bi := bitmapinfo{biSize: 40, biWidth: int32(w), biHeight: -int32(h), biPlanes: 1, biBitCount: 32}
	n, _, _ := pGetDIBits.Call(mdc, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&bi)), 0)
	if n == 0 {
		return nil
	}
	return img
}

func virtualScreen() (int, int, int, int) {
	g := func(i uintptr) int { v, _, _ := pGetSystemMetrics.Call(i); return int(int32(v)) }
	return g(76), g(77), g(78), g(79)
}

// ------------------------------------------------------------ drawing helpers

func fill(dc uintptr, x, y, w, h int32, col uintptr) {
	br, _, _ := pCreateSolidBrush.Call(col)
	r := rectT{x, y, x + w, y + h}
	pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), br)
	pDeleteObject.Call(br)
}

func frame(dc uintptr, x, y, w, h int32, col uintptr) {
	br, _, _ := pCreateSolidBrush.Call(col)
	r := rectT{x, y, x + w, y + h}
	pFrameRect.Call(dc, uintptr(unsafe.Pointer(&r)), br)
	pDeleteObject.Call(br)
}

func text(dc uintptr, s string, x, y, w, h int32, font, col uintptr, flags uintptr) {
	pSelectObject.Call(dc, font)
	pSetTextColor.Call(dc, col)
	pSetBkMode.Call(dc, 1)
	r := rectT{x, y, x + w, y + h}
	p, _ := syscall.UTF16FromString(s)
	pDrawTextW.Call(dc, uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)-1), uintptr(unsafe.Pointer(&r)), flags|0x800)
}

func mkFont(size float64, weight int, face string) uintptr {
	f, _, _ := pCreateFontW.Call(uintptr(-S(size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16(face))))
	return f
}

// arrow from (x1,y1) to (x2,y2) with given shaft width.
func arrow(dc uintptr, x1, y1, x2, y2, width float64, col uintptr) {
	dx, dy := x2-x1, y2-y1
	l := math.Hypot(dx, dy)
	if l < 1 {
		return
	}
	ux, uy := dx/l, dy/l
	head := width * 2.6
	if head > l*0.6 {
		head = l * 0.6
	}
	bx, by := x2-ux*head, y2-uy*head
	pen, _, _ := pCreatePen.Call(0, uintptr(width), col)
	old, _, _ := pSelectObject.Call(dc, pen)
	pMoveToEx.Call(dc, uintptr(int32(x1)), uintptr(int32(y1)), 0)
	pLineTo.Call(dc, uintptr(int32(bx)), uintptr(int32(by)))
	pSelectObject.Call(dc, old)
	pDeleteObject.Call(pen)

	px, py := -uy, ux
	hw := width * 1.5
	pts := [3]point{
		{int32(x2), int32(y2)},
		{int32(bx + px*hw), int32(by + py*hw)},
		{int32(bx - px*hw), int32(by - py*hw)},
	}
	br, _, _ := pCreateSolidBrush.Call(col)
	pen2, _, _ := pCreatePen.Call(0, 1, col)
	ob, _, _ := pSelectObject.Call(dc, br)
	op, _, _ := pSelectObject.Call(dc, pen2)
	pPolygon.Call(dc, uintptr(unsafe.Pointer(&pts[0])), 3)
	pSelectObject.Call(dc, ob)
	pSelectObject.Call(dc, op)
	pDeleteObject.Call(br)
	pDeleteObject.Call(pen2)
}

// centre of a square (from a UCI square like "e4") inside a board drawn at bx,by with square size sq.
func sqCenter(sqName string, bx, by, sqw, sqh float64, whiteBottom bool) (float64, float64) {
	f := int(sqName[0] - 'a')
	r := int(sqName[1] - '1')
	col, row := f, 7-r
	if !whiteBottom {
		col, row = 7-f, r
	}
	return bx + (float64(col)+0.5)*sqw, by + (float64(row)+0.5)*sqh
}

var (
	colWhiteMove = rgb(40, 200, 90)
	colBlackMove = rgb(60, 140, 255)
	colBG        = rgb(38, 36, 33)
	colPanel     = rgb(52, 49, 45)
	colText      = rgb(235, 235, 235)
	colDim       = rgb(170, 170, 165)
)

// ------------------------------------------------------------ main panel

type button struct {
	x, y, w, h float64
	label      func(s Snapshot) string
	act        func()
}

var buttons = []button{
	{20, 548, 145, 32, func(Snapshot) string { return "Find board" }, func() { core.RequestDetect() }},
	{175, 548, 145, 32, func(Snapshot) string { return "Select board" }, startSelect},
	{20, 586, 145, 32, func(Snapshot) string { return "Learn pieces" }, func() { core.RequestLearn() }},
	{175, 586, 145, 32, func(Snapshot) string { return "Flip board" }, func() { core.Flip() }},
	{20, 624, 145, 32, func(s Snapshot) string {
		if s.Arrows {
			return "Screen arrows: ON"
		}
		return "Screen arrows: OFF"
	}, func() { core.ToggleArrows() }},
	{175, 624, 145, 32, func(s Snapshot) string {
		if s.Paused {
			return "Resume"
		}
		return "Pause"
	}, func() { core.TogglePause() }},
	{20, 662, 300, 26, func(s Snapshot) string { return "Forget learned pieces" }, func() { core.ForgetPieces() }},
}

const panelW, panelH = 340, 700

var glyphFilled = map[byte]string{'k': "♚", 'q': "♛", 'r': "♜", 'b': "♝", 'n': "♞", 'p': "♟"}
var glyphOutline = map[byte]string{'k': "♔", 'q': "♕", 'r': "♖", 'b': "♗", 'n': "♘", 'p': "♙"}

func paintMain(dc uintptr, w, h int32) {
	s := core.Snap()
	fill(dc, 0, 0, w, h, colBG)

	text(dc, "Chess Helper", S(20), S(8), S(300), S(28), fontBig, colText, 0x20)
	st := "for games vs bots"
	text(dc, st, S(170), S(14), S(150), S(20), fontSm, colDim, 0x20|0x2)

	// mini board
	bx, by, sq := 26.0, 42.0, 36.0
	for row := 0; row < 8; row++ {
		for c := 0; c < 8; c++ {
			col := rgb(238, 238, 210)
			if (row+c)%2 == 1 {
				col = rgb(118, 150, 86)
			}
			fill(dc, S(bx+float64(c)*sq), S(by+float64(row)*sq), S(sq)+1, S(sq)+1, col)
		}
	}
	// file/rank labels
	for i := 0; i < 8; i++ {
		f := string(rune('a' + i))
		r := string(rune('8' - i))
		if !s.WhiteBottom {
			f = string(rune('h' - i))
			r = string(rune('1' + i))
		}
		text(dc, f, S(bx+float64(i)*sq), S(by+8*sq), S(sq), S(14), fontSm, colDim, 0x1|0x20)
		text(dc, r, S(bx-16), S(by+float64(i)*sq), S(14), S(sq), fontSm, colDim, 0x1|0x4|0x20)
	}
	if s.HavePos {
		for rank := 0; rank < 8; rank++ {
			for file := 0; file < 8; file++ {
				p := s.Pos[rank][file]
				if p == 0 {
					continue
				}
				col, row := file, 7-rank
				if !s.WhiteBottom {
					col, row = 7-file, rank
				}
				x, y := S(bx+float64(col)*sq), S(by+float64(row)*sq)
				if isWhite(p) {
					lp := p + 32
					text(dc, glyphFilled[lp], x, y, S(sq), S(sq), fontPc, rgb(255, 255, 255), 0x1|0x4|0x20)
					text(dc, glyphOutline[lp], x, y, S(sq), S(sq), fontPc, rgb(20, 20, 20), 0x1|0x4|0x20)
				} else {
					text(dc, glyphFilled[p], x, y, S(sq), S(sq), fontPc, rgb(15, 15, 15), 0x1|0x4|0x20)
				}
			}
		}
		if !s.Thinking {
			draw := func(m string, col uintptr) {
				if len(m) < 4 {
					return
				}
				x1, y1 := sqCenter(m[0:2], bx, by, sq, sq, s.WhiteBottom)
				x2, y2 := sqCenter(m[2:4], bx, by, sq, sq, s.WhiteBottom)
				arrow(dc, x1*scale, y1*scale, x2*scale, y2*scale, 6*scale, col)
			}
			draw(s.B.Move, colBlackMove)
			draw(s.W.Move, colWhiteMove)
		}
	} else {
		fill(dc, S(bx), S(by+3*sq), S(8*sq), S(2*sq), colPanel)
		text(dc, "waiting for a board…", S(bx), S(by+3*sq), S(8*sq), S(2*sq), fontMid, colDim, 0x1|0x4|0x20)
	}

	// best moves
	line := func(y float64, who string, col uintptr, r Result, note string) {
		fill(dc, S(20), S(y), S(300), S(58), colPanel)
		fill(dc, S(20), S(y), S(6), S(58), col)
		text(dc, who, S(34), S(y+4), S(200), S(20), fontBold, col, 0x20)
		var mv, ev string
		switch {
		case !s.HavePos:
			mv = "–"
		case note != "":
			mv = note
		case r.Move != "":
			mv = s.Pos.Describe(r.Move)
			ev = r.Score
		default:
			mv = "–"
		}
		text(dc, ev, S(200), S(y+4), S(112), S(20), fontBold, colText, 0x2|0x20)
		text(dc, mv, S(34), S(y+26), S(280), S(26), fontMid, colText, 0x20|0x8000)
	}
	line(350, "If WHITE is to move", colWhiteMove, s.W, s.WNote)
	line(414, "If BLACK is to move", colBlackMove, s.B, s.BNote)

	// status
	status := s.Status
	if s.Paused {
		status = "Paused."
	}
	extra := ""
	if s.Learned > 0 {
		extra = "  ·  learned sets: " + itoa(s.Learned)
	}
	if s.Manual {
		extra += "  ·  manual board"
	}
	text(dc, status, S(20), S(480), S(300), S(46), fontSm, colText, 0x10)
	text(dc, strings.TrimPrefix(extra, "  ·  "), S(20), S(526), S(300), S(18), fontSm, colDim, 0x20)

	for _, b := range buttons {
		fill(dc, S(b.x), S(b.y), S(b.w), S(b.h), rgb(70, 66, 60))
		frame(dc, S(b.x), S(b.y), S(b.w), S(b.h), rgb(100, 96, 90))
		text(dc, b.label(s), S(b.x), S(b.y), S(b.w), S(b.h), fontMid, colText, 0x1|0x4|0x20)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func doubleBufferedPaint(hwnd uintptr, draw func(dc uintptr, w, h int32)) {
	var ps paintstruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	var rc rectT
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := rc.R-rc.L, rc.B-rc.T
	if w > 0 && h > 0 {
		mdc, _, _ := pCreateCompatibleDC.Call(hdc)
		bmp, _, _ := pCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
		old, _, _ := pSelectObject.Call(mdc, bmp)
		draw(mdc, w, h)
		pBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), mdc, 0, 0, 0x00CC0020)
		pSelectObject.Call(mdc, old)
		pDeleteObject.Call(bmp)
		pDeleteDC.Call(mdc)
	}
	pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

func lparamXY(l uintptr) (int, int) { return int(int16(l & 0xffff)), int(int16((l >> 16) & 0xffff)) }

func mainProc(hwnd, msgU, wp, lp uintptr) uintptr {
	msg := uint32(msgU)
	switch msg {
	case wmPaint:
		doubleBufferedPaint(hwnd, paintMain)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmLButtonDown:
		x, y := lparamXY(lp)
		fx, fy := float64(x)/scale, float64(y)/scale
		for _, b := range buttons {
			if fx >= b.x && fx < b.x+b.w && fy >= b.y && fy < b.y+b.h {
				b.act()
				pInvalidateRect.Call(hwnd, 0, 0)
				break
			}
		}
		return 0
	case wmUpdate:
		pInvalidateRect.Call(hwnd, 0, 0)
		updateOverlay()
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

// ------------------------------------------------------------ on-screen arrows

var overSnap Snapshot

func updateOverlay() {
	s := core.Snap()
	show := canHide && s.Arrows && !s.Paused && s.HaveBoard && s.HavePos && !s.Thinking && (s.W.Move != "" || s.B.Move != "")
	if !show {
		pShowWindow.Call(overWnd, 0)
		return
	}
	overSnap = s
	b := s.Board
	pSetWindowPos.Call(overWnd, hwndTopmost, uintptr(int32(b.X)), uintptr(int32(b.Y)), uintptr(int32(b.W)), uintptr(int32(b.H)), 0x10|0x40)
	pInvalidateRect.Call(overWnd, 0, 0)
}

func paintOverlay(dc uintptr, w, h int32) {
	fill(dc, 0, 0, w, h, rgb(255, 0, 255)) // transparent colour key
	s := overSnap
	sqw, sqh := float64(w)/8, float64(h)/8
	width := math.Max(4, sqw*0.16)
	draw := func(m string, col uintptr) {
		if len(m) < 4 {
			return
		}
		x1, y1 := sqCenter(m[0:2], 0, 0, sqw, sqh, s.WhiteBottom)
		x2, y2 := sqCenter(m[2:4], 0, 0, sqw, sqh, s.WhiteBottom)
		arrow(dc, x1, y1, x2, y2, width, col)
	}
	draw(s.B.Move, colBlackMove)
	draw(s.W.Move, colWhiteMove)
}

func overlayProc(hwnd, msgU, wp, lp uintptr) uintptr {
	msg := uint32(msgU)
	switch msg {
	case wmPaint:
		doubleBufferedPaint(hwnd, paintOverlay)
		return 0
	case wmEraseBkgnd:
		return 1
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

// ------------------------------------------------------------ manual board selection

var (
	selDown      bool
	selX0, selY0 int
	selX1, selY1 int
	selOX, selOY int
	crossCursor  uintptr
)

func startSelect() {
	if selWnd != 0 {
		return
	}
	vx, vy, vw, vh := virtualScreen()
	selOX, selOY = vx, vy
	selDown = false
	hwnd, _, _ := pCreateWindowExW.Call(0x8|0x80|0x80000, uintptr(unsafe.Pointer(u16("ChessHelperSelect"))), 0,
		0x80000000, uintptr(int32(vx)), uintptr(int32(vy)), uintptr(vw), uintptr(vh), 0, 0, hInst, 0)
	selWnd = hwnd
	pSetLayeredWindowAttributes.Call(hwnd, 0, 120, 2)
	pShowWindow.Call(hwnd, 5)
	pSetForegroundWindow.Call(hwnd)
}

func paintSelect(dc uintptr, w, h int32) {
	fill(dc, 0, 0, w, h, rgb(0, 0, 0))
	text(dc, "Drag a box from the top-left corner to the bottom-right corner of the chess board.   (Esc = cancel)",
		0, S(40), w, S(40), fontBig, rgb(255, 255, 255), 0x1|0x20)
	if selDown {
		x0, x1 := minI(selX0, selX1), maxI(selX0, selX1)
		y0, y1 := minI(selY0, selY1), maxI(selY0, selY1)
		fill(dc, int32(x0), int32(y0), int32(x1-x0), int32(y1-y0), rgb(90, 160, 255))
		frame(dc, int32(x0), int32(y0), int32(x1-x0), int32(y1-y0), rgb(255, 255, 255))
	}
}

func minI(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func selectProc(hwnd, msgU, wp, lp uintptr) uintptr {
	msg := uint32(msgU)
	switch msg {
	case wmPaint:
		doubleBufferedPaint(hwnd, paintSelect)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmSetCursor:
		pSetCursor.Call(crossCursor)
		return 1
	case wmLButtonDown:
		selX0, selY0 = lparamXY(lp)
		selX1, selY1 = selX0, selY0
		selDown = true
		pSetCapture.Call(hwnd)
		return 0
	case wmMouseMove:
		if selDown {
			selX1, selY1 = lparamXY(lp)
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmLButtonUp:
		if selDown {
			pReleaseCapture.Call()
			selX1, selY1 = lparamXY(lp)
			x0, x1 := minI(selX0, selX1), maxI(selX0, selX1)
			y0, y1 := minI(selY0, selY1), maxI(selY0, selY1)
			if x1-x0 > 60 && y1-y0 > 60 {
				core.SetManualBoard(Rect{X: float64(x0 + selOX), Y: float64(y0 + selOY), W: float64(x1 - x0), H: float64(y1 - y0)})
			}
			pDestroyWindow.Call(hwnd)
		}
		return 0
	case wmKeyDown:
		if wp == 0x1B {
			pDestroyWindow.Call(hwnd)
		}
		return 0
	case wmRButtonDown:
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		selWnd = 0
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

// ------------------------------------------------------------ startup

func registerClass(name string, proc func(uintptr, uintptr, uintptr, uintptr) uintptr, cursor uintptr) {
	wc := wndclassex{
		style:         3,
		lpfnWndProc:   syscall.NewCallback(proc),
		hInstance:     hInst,
		hCursor:       cursor,
		lpszClassName: u16(name),
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
}

func findEngine() string {
	exe, err := os.Executable()
	dir := "."
	if err == nil {
		dir = filepath.Dir(exe)
	}
	for _, pat := range []string{"stockfish.exe", "stockfish*.exe", "stockfish/stockfish*.exe"} {
		if m, _ := filepath.Glob(filepath.Join(dir, pat)); len(m) > 0 {
			return m[0]
		}
	}
	return filepath.Join(dir, "stockfish.exe")
}

func msgBox(text string) {
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16("Chess Helper"))), 0x30)
}

func main() {
	// real pixels, so screen coordinates match the screenshot
	if pSetProcessDpiAwarenessCtx.Find() == nil {
		pSetProcessDpiAwarenessCtx.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
	} else {
		pSetProcessDPIAware.Call()
	}
	if pGetDpiForSystem.Find() == nil {
		d, _, _ := pGetDpiForSystem.Call()
		if d >= 96 {
			scale = float64(d) / 96
		}
	}

	hInst, _, _ = pGetModuleHandleW.Call(0)
	arrowCur, _, _ := pLoadCursorW.Call(0, 32512)
	crossCursor, _, _ = pLoadCursorW.Call(0, 32515)

	fontBig = mkFont(20, 700, "Segoe UI")
	fontBold = mkFont(14, 700, "Segoe UI")
	fontMid = mkFont(14, 400, "Segoe UI")
	fontSm = mkFont(12, 400, "Segoe UI")
	fontPc = mkFont(29, 400, "Segoe UI Symbol")

	registerClass("ChessHelperMain", mainProc, arrowCur)
	registerClass("ChessHelperOverlay", overlayProc, arrowCur)
	registerClass("ChessHelperSelect", selectProc, crossCursor)

	enginePath := findEngine()
	if _, err := os.Stat(enginePath); err != nil {
		msgBox("stockfish.exe was not found.\n\nKeep stockfish.exe in the same folder as ChessHelper.exe.")
	}

	core = NewCore()
	core.Capture = capture
	core.Screen = virtualScreen
	core.EnginePath = enginePath

	style := uintptr(0x00C00000 | 0x00080000 | 0x00020000) // caption, sysmenu, minimize
	exStyle := uintptr(0x8)                                // topmost
	rc := rectT{0, 0, S(panelW), S(panelH)}
	pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), style, 0, exStyle)
	vx, vy, vw, _ := virtualScreen()
	_ = vx
	mainWnd, _, _ = pCreateWindowExW.Call(exStyle, uintptr(unsafe.Pointer(u16("ChessHelperMain"))), uintptr(unsafe.Pointer(u16("Chess Helper"))),
		style, uintptr(int32(vx+vw-int(rc.R-rc.L)-30)), uintptr(int32(vy+60)), uintptr(rc.R-rc.L), uintptr(rc.B-rc.T), 0, 0, hInst, 0)
	if mainWnd == 0 {
		msgBox("Could not create the window.")
		return
	}
	// keep our own window out of our screenshots
	pSetWindowDisplayAffinity.Call(mainWnd, 0x11)

	overWnd, _, _ = pCreateWindowExW.Call(0x8|0x80|0x80000|0x20|0x08000000, uintptr(unsafe.Pointer(u16("ChessHelperOverlay"))), 0,
		0x80000000, 0, 0, 10, 10, 0, 0, hInst, 0)
	pSetLayeredWindowAttributes.Call(overWnd, rgb(255, 0, 255), 210, 1|2)
	if r, _, _ := pSetWindowDisplayAffinity.Call(overWnd, 0x11); r != 0 {
		canHide = true // otherwise the arrows would confuse the board reader
	}

	pShowWindow.Call(mainWnd, 5)

	core.Changed = func() { pPostMessageW.Call(mainWnd, wmUpdate, 0, 0) }
	go core.Run()

	var m msgT
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	if core.eng != nil {
		core.eng.Close()
	}
}
