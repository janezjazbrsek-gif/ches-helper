package main

// Board finding and piece recognition. Pure Go, no OS calls, so it can be
// tested on any platform with plain screenshots.

import (
	"math"
	"sort"
)

// Img is a BGRA top-down image (the layout Windows GDI gives us).
type Img struct {
	W, H int
	Pix  []byte // 4 bytes per pixel: B, G, R, A
}

func (m *Img) at(x, y int) (r, g, b int) {
	i := (y*m.W + x) * 4
	return int(m.Pix[i+2]), int(m.Pix[i+1]), int(m.Pix[i])
}

// Rect is a board rectangle in image coordinates (floats: squares are rarely whole pixels).
type Rect struct{ X, Y, W, H float64 }

func (r Rect) Valid() bool { return r.W > 40 && r.H > 40 }

func iabs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

type col3 struct{ r, g, b float64 }

func cdist(a, b col3) float64 {
	return math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)
}

// ---------------------------------------------------------------- detection

type vline struct {
	x      float64
	ys, ye int
	len    int
}

// FindBoards scans an image for chessboards and returns the best one (largest
// with a clean checker pattern). ok=false if none found.
func FindBoard(m *Img) (Rect, bool) {
	const thr = 22   // colour difference that counts as an edge
	const maxGap = 6 // edge pixels can be missing for a few rows (arrows, highlights)
	minLen := 120

	// 1. for every column, longest vertical run of "left differs from right".
	type run struct{ ys, ye int }
	runs := make([]run, m.W)
	for x := 1; x < m.W-1; x++ {
		bestS, bestE := -1, -1
		curS, lastE := -1, -100
		for y := 0; y < m.H; y++ {
			i1 := (y*m.W + x - 1) * 4
			i2 := (y*m.W + x + 1) * 4
			d := iabs(int(m.Pix[i1])-int(m.Pix[i2])) + iabs(int(m.Pix[i1+1])-int(m.Pix[i2+1])) + iabs(int(m.Pix[i1+2])-int(m.Pix[i2+2]))
			if d > thr {
				if curS < 0 || y-lastE > maxGap {
					curS = y
				}
				lastE = y
				if lastE-curS > bestE-bestS {
					bestS, bestE = curS, lastE
				}
			}
		}
		runs[x] = run{bestS, bestE}
	}
	// 2. merge neighbouring columns into line candidates
	var lines []vline
	for x := 1; x < m.W-1; {
		r := runs[x]
		if r.ys < 0 || r.ye-r.ys+1 < minLen {
			x++
			continue
		}
		x2 := x
		for x2+1 < m.W-1 {
			n := runs[x2+1]
			if n.ys < 0 || n.ye-n.ys+1 < minLen || iabs(n.ys-r.ys) > 8 || iabs(n.ye-r.ye) > 8 {
				break
			}
			x2++
		}
		// pick the longest run inside the cluster for the span
		bs, be := r.ys, r.ye
		for k := x; k <= x2; k++ {
			if runs[k].ye-runs[k].ys > be-bs {
				bs, be = runs[k].ys, runs[k].ye
			}
		}
		if x2-x <= 4 { // real square borders are thin
			lines = append(lines, vline{x: float64(x+x2) / 2, ys: bs, ye: be, len: be - bs + 1})
		}
		x = x2 + 1
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].x < lines[j].x })

	// 3. each line suggests a square size (span/8). Look for equally spaced partners.
	best := Rect{}
	bestScore := 0.0
	tried := map[[3]int]bool{}
	for _, L := range lines {
		s := float64(L.len) / 8
		if s < 15 {
			continue
		}
		tol := math.Max(2.5, 0.05*s)
		spanTol := int(math.Max(6, 0.05*float64(L.len)))
		has := func(px float64) bool {
			for _, o := range lines {
				if math.Abs(o.x-px) <= tol && iabs(o.ys-L.ys) <= spanTol && iabs(o.ye-L.ye) <= spanTol {
					return true
				}
			}
			return false
		}
		// count consecutive lines going right from L
		n := 1
		for k := 1; k <= 8; k++ {
			if !has(L.x + float64(k)*s) {
				break
			}
			n++
		}
		if n < 7 {
			continue
		}
		key := [3]int{int(L.x) / 4, L.ys / 4, L.len / 4}
		if tried[key] {
			continue
		}
		tried[key] = true
		for _, left := range []float64{L.x + 0.5 - s, L.x + 0.5} {
			r := Rect{X: left, Y: float64(L.ys), W: 8 * s, H: float64(L.len)}
			if r.X < 0 || r.X+r.W > float64(m.W)+1 {
				continue
			}
			sc := CheckerScore(m, r)
			if sc >= 0.84 && (sc > bestScore+0.05 || (sc > bestScore-0.05 && r.W > best.W)) {
				best, bestScore = r, sc
			}
		}
	}
	return best, bestScore > 0
}

// CheckerScore: fraction of squares whose background matches the alternating pattern.
func CheckerScore(m *Img, r Rect) float64 {
	var bgs [64]col3
	for row := 0; row < 8; row++ {
		for c := 0; c < 8; c++ {
			bgs[row*8+c] = squareBG(m, r, row, c)
		}
	}
	med := func(par int) col3 {
		var rs, gs, bs []float64
		for i := 0; i < 64; i++ {
			if (i/8+i%8)%2 == par {
				rs = append(rs, bgs[i].r)
				gs = append(gs, bgs[i].g)
				bs = append(bs, bgs[i].b)
			}
		}
		sort.Float64s(rs)
		sort.Float64s(gs)
		sort.Float64s(bs)
		return col3{rs[16], gs[16], bs[16]}
	}
	a, b := med(0), med(1)
	if cdist(a, b) < 30 {
		return 0
	}
	good := 0
	for i := 0; i < 64; i++ {
		own, other := a, b
		if (i/8+i%8)%2 == 1 {
			own, other = b, a
		}
		if cdist(bgs[i], own) < cdist(bgs[i], other) && cdist(bgs[i], own) < 60 {
			good++
		}
	}
	return float64(good) / 64
}

// mean colour of a box (fractions of the square)
func boxMean(m *Img, x0, y0, x1, y1 float64) col3 {
	ix0, iy0 := int(x0), int(y0)
	ix1, iy1 := int(math.Ceil(x1)), int(math.Ceil(y1))
	if ix1 <= ix0 {
		ix1 = ix0 + 1
	}
	if iy1 <= iy0 {
		iy1 = iy0 + 1
	}
	var sr, sg, sb, n float64
	for y := iy0; y < iy1; y++ {
		if y < 0 || y >= m.H {
			continue
		}
		for x := ix0; x < ix1; x++ {
			if x < 0 || x >= m.W {
				continue
			}
			r, g, b := m.at(x, y)
			sr += float64(r)
			sg += float64(g)
			sb += float64(b)
			n++
		}
	}
	if n == 0 {
		return col3{}
	}
	return col3{sr / n, sg / n, sb / n}
}

// squareBG estimates a square's background colour from its four corners,
// picking the corner most similar to the others (coordinate labels sit in corners).
func squareBG(m *Img, r Rect, row, c int) col3 {
	sw, sh := r.W/8, r.H/8
	x0 := r.X + float64(c)*sw
	y0 := r.Y + float64(row)*sh
	a, b := 0.04, 0.13
	cs := [4]col3{
		boxMean(m, x0+a*sw, y0+a*sh, x0+b*sw, y0+b*sh),
		boxMean(m, x0+(1-b)*sw, y0+a*sh, x0+(1-a)*sw, y0+b*sh),
		boxMean(m, x0+a*sw, y0+(1-b)*sh, x0+b*sw, y0+(1-a)*sh),
		boxMean(m, x0+(1-b)*sw, y0+(1-b)*sh, x0+(1-a)*sw, y0+(1-a)*sh),
	}
	bi, bd := 0, math.Inf(1)
	for i := 0; i < 4; i++ {
		d := 0.0
		for j := 0; j < 4; j++ {
			d += cdist(cs[i], cs[j])
		}
		if d < bd {
			bi, bd = i, d
		}
	}
	return cs[bi]
}

// ---------------------------------------------------------------- features

const G = 24 // feature grid size

var circle [G * G]bool
var circleN int

func init() {
	for y := 0; y < G; y++ {
		for x := 0; x < G; x++ {
			dx := (float64(x)+0.5)/G - 0.5
			dy := (float64(y)+0.5)/G - 0.5
			if dx*dx+dy*dy <= 0.25 {
				circle[y*G+x] = true
				circleN++
			}
		}
	}
}

// Feat is a small picture of what's on a square: foreground mask + brightness.
type Feat struct {
	M    [G * G]bool
	L    [G * G]uint8
	Frac float64
}

func squareFeat(m *Img, r Rect, row, c int) Feat {
	var f Feat
	bg := squareBG(m, r, row, c)
	sw, sh := r.W/8, r.H/8
	x0 := r.X + float64(c)*sw
	y0 := r.Y + float64(row)*sh
	lo, hi := 0.04, 0.96
	cw := (hi - lo) * sw / G
	ch := (hi - lo) * sh / G
	n := 0
	for gy := 0; gy < G; gy++ {
		for gx := 0; gx < G; gx++ {
			i := gy*G + gx
			if !circle[i] {
				continue
			}
			px := x0 + lo*sw + float64(gx)*cw
			py := y0 + lo*sh + float64(gy)*ch
			col := boxMean(m, px, py, px+cw, py+ch)
			if cdist(col, bg) > 45 {
				f.M[i] = true
				n++
			}
			f.L[i] = uint8(0.299*col.r + 0.587*col.g + 0.114*col.b)
		}
	}
	f.Frac = float64(n) / float64(circleN)
	return f
}

func featDist(a, b *Feat) float64 {
	d := 0.0
	for i := 0; i < G*G; i++ {
		if !circle[i] {
			continue
		}
		if a.M[i] != b.M[i] {
			d += 1
		} else if a.M[i] {
			l := math.Abs(float64(a.L[i])-float64(b.L[i])) / 90
			if l > 1 {
				l = 1
			}
			d += l
		}
	}
	return d / float64(circleN)
}

// ---------------------------------------------------------------- learning / reading

type Sample struct {
	Piece byte // 'P','n', ... (FEN letters)
	F     Feat
}

// Profile = one learned piece set (one board/piece style).
type Profile struct {
	Samples []Sample
	Thr     float64 // foreground fraction that means "something is here"
}

var startRows = [2]string{"RNBQKBNR", "PPPPPPPP"}

// pieceAtStart returns the piece standing on (file, rank) in the starting position (0 = empty).
func pieceAtStart(file, rank int) byte {
	switch rank {
	case 0:
		return startRows[0][file]
	case 1:
		return 'P'
	case 6:
		return 'p'
	case 7:
		return startRows[0][file] + 32
	}
	return 0
}

// screen (row, col) -> (file, rank). whiteBottom = normal orientation.
func toSquare(row, c int, whiteBottom bool) (file, rank int) {
	if whiteBottom {
		return c, 7 - row
	}
	return 7 - c, row
}

// Learn builds a profile from a board showing the starting position.
func Learn(m *Img, r Rect) (*Profile, bool, string) {
	var feats [64]Feat
	for row := 0; row < 8; row++ {
		for c := 0; c < 8; c++ {
			feats[row*8+c] = squareFeat(m, r, row, c)
		}
	}
	maxEmpty, minPiece := 0.0, 1.0
	for row := 0; row < 8; row++ {
		for c := 0; c < 8; c++ {
			f := feats[row*8+c].Frac
			if row >= 2 && row <= 5 {
				maxEmpty = math.Max(maxEmpty, f)
			} else {
				minPiece = math.Min(minPiece, f)
			}
		}
	}
	if maxEmpty >= minPiece || minPiece < 0.04 {
		return nil, false, "The board isn't in the starting position. Start a new game first."
	}
	// which side is at the bottom? white pieces are brighter.
	lum := func(rows ...int) float64 {
		s, n := 0.0, 0.0
		for _, row := range rows {
			for c := 0; c < 8; c++ {
				f := &feats[row*8+c]
				for i := 0; i < G*G; i++ {
					if f.M[i] {
						s += float64(f.L[i])
						n++
					}
				}
			}
		}
		return s / math.Max(n, 1)
	}
	whiteBottom := lum(6, 7) > lum(0, 1)
	p := &Profile{Thr: (maxEmpty + minPiece) / 2}
	for row := 0; row < 8; row++ {
		if row >= 2 && row <= 5 {
			continue
		}
		for c := 0; c < 8; c++ {
			fl, rk := toSquare(row, c, whiteBottom)
			p.Samples = append(p.Samples, Sample{Piece: pieceAtStart(fl, rk), F: feats[row*8+c]})
		}
	}
	return p, whiteBottom, ""
}

// ScreenBoard is what we see, in screen layout: [row][col], 0 = empty.
type ScreenBoard [8][8]byte

// Read recognises all squares using the profile that fits best.
func Read(m *Img, r Rect, profiles []*Profile) (ScreenBoard, float64) {
	var feats [64]Feat
	for row := 0; row < 8; row++ {
		for c := 0; c < 8; c++ {
			feats[row*8+c] = squareFeat(m, r, row, c)
		}
	}
	var best ScreenBoard
	bestCost := math.Inf(1)
	for _, p := range profiles {
		var sb ScreenBoard
		cost := 0.0
		for i := 0; i < 64; i++ {
			f := &feats[i]
			emptyD := f.Frac // distance to an empty square
			if f.Frac < p.Thr*0.5 {
				cost += emptyD
				continue
			}
			bd, bp := math.Inf(1), byte(0)
			for k := range p.Samples {
				d := featDist(f, &p.Samples[k].F)
				if d < bd {
					bd, bp = d, p.Samples[k].Piece
				}
			}
			if bd < emptyD {
				sb[i/8][i%8] = bp
				cost += bd
			} else {
				cost += emptyD
			}
		}
		if cost < bestCost {
			best, bestCost = sb, cost
		}
	}
	return best, bestCost / 64
}

// GuessWhiteBottom: white pieces are usually nearer their own side.
func GuessWhiteBottom(sb ScreenBoard) (bool, bool) {
	var ws, wn, bs, bn float64
	for row := 0; row < 8; row++ {
		for c := 0; c < 8; c++ {
			p := sb[row][c]
			if p == 0 {
				continue
			}
			w := 1.0
			if p == 'K' || p == 'k' {
				w = 4 // kings tell the most
			}
			if p >= 'A' && p <= 'Z' {
				ws += float64(row) * w
				wn += w
			} else {
				bs += float64(row) * w
				bn += w
			}
		}
	}
	if wn == 0 || bn == 0 {
		return true, false
	}
	diff := ws/wn - bs/bn
	if math.Abs(diff) < 0.8 {
		return true, false
	}
	return diff > 0, true
}

// ToPosition converts a screen board into a [rank][file] board.
func ToPosition(sb ScreenBoard, whiteBottom bool) [8][8]byte {
	var b [8][8]byte
	for row := 0; row < 8; row++ {
		for c := 0; c < 8; c++ {
			f, r := toSquare(row, c, whiteBottom)
			b[r][f] = sb[row][c]
		}
	}
	return b
}
