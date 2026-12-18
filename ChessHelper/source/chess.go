package main

import (
	"fmt"
	"strings"
)

// Pos is indexed [rank][file], rank 0 = rank 1, file 0 = a-file.
type Pos [8][8]byte

func isWhite(p byte) bool { return p >= 'A' && p <= 'Z' }

func (b Pos) FEN(whiteToMove bool) string {
	var sb strings.Builder
	for r := 7; r >= 0; r-- {
		empty := 0
		for f := 0; f < 8; f++ {
			p := b[r][f]
			if p == 0 {
				empty++
				continue
			}
			if empty > 0 {
				sb.WriteByte(byte('0' + empty))
				empty = 0
			}
			sb.WriteByte(p)
		}
		if empty > 0 {
			sb.WriteByte(byte('0' + empty))
		}
		if r > 0 {
			sb.WriteByte('/')
		}
	}
	if whiteToMove {
		sb.WriteString(" w ")
	} else {
		sb.WriteString(" b ")
	}
	cast := ""
	if b[0][4] == 'K' {
		if b[0][7] == 'R' {
			cast += "K"
		}
		if b[0][0] == 'R' {
			cast += "Q"
		}
	}
	if b[7][4] == 'k' {
		if b[7][7] == 'r' {
			cast += "k"
		}
		if b[7][0] == 'r' {
			cast += "q"
		}
	}
	if cast == "" {
		cast = "-"
	}
	sb.WriteString(cast + " - 0 1")
	return sb.String()
}

// Sane checks the position could be a real game (so Stockfish won't choke).
func (b Pos) Sane() (bool, string) {
	count := map[byte]int{}
	for r := 0; r < 8; r++ {
		for f := 0; f < 8; f++ {
			p := b[r][f]
			if p == 0 {
				continue
			}
			count[p]++
			if (p == 'P' || p == 'p') && (r == 0 || r == 7) {
				return false, "pawn on first/last rank"
			}
		}
	}
	if count['K'] != 1 || count['k'] != 1 {
		return false, "need exactly one king each"
	}
	w, bl := 0, 0
	for p, n := range count {
		if isWhite(p) {
			w += n
		} else {
			bl += n
		}
	}
	if w > 16 || bl > 16 || count['P'] > 8 || count['p'] > 8 {
		return false, "too many pieces"
	}
	return true, ""
}

func (b Pos) kingSq(white bool) (int, int) {
	k := byte('k')
	if white {
		k = 'K'
	}
	for r := 0; r < 8; r++ {
		for f := 0; f < 8; f++ {
			if b[r][f] == k {
				return r, f
			}
		}
	}
	return -1, -1
}

// Attacked: is square (r,f) attacked by the given side?
func (b Pos) Attacked(r, f int, byWhite bool) bool {
	own := func(p byte, t byte) bool {
		if byWhite {
			return p == t-32
		}
		return p == t
	}
	in := func(r, f int) bool { return r >= 0 && r < 8 && f >= 0 && f < 8 }
	// pawns
	dr := -1
	if !byWhite {
		dr = 1
	}
	for _, df := range []int{-1, 1} {
		if in(r+dr, f+df) && own(b[r+dr][f+df], 'p') {
			return true
		}
	}
	for _, d := range [][2]int{{1, 2}, {2, 1}, {-1, 2}, {-2, 1}, {1, -2}, {2, -1}, {-1, -2}, {-2, -1}} {
		if in(r+d[0], f+d[1]) && own(b[r+d[0]][f+d[1]], 'n') {
			return true
		}
	}
	for _, d := range [][2]int{{1, 1}, {1, 0}, {1, -1}, {0, 1}, {0, -1}, {-1, 1}, {-1, 0}, {-1, -1}} {
		if in(r+d[0], f+d[1]) && own(b[r+d[0]][f+d[1]], 'k') {
			return true
		}
		diag := d[0] != 0 && d[1] != 0
		for i := 1; i < 8; i++ {
			rr, ff := r+d[0]*i, f+d[1]*i
			if !in(rr, ff) {
				break
			}
			p := b[rr][ff]
			if p == 0 {
				continue
			}
			if own(p, 'q') || (diag && own(p, 'b')) || (!diag && own(p, 'r')) {
				return true
			}
			break
		}
	}
	return false
}

// CanMove: is it legal for this side to be the one to move?
// (The other side's king may not be in check.)
func (b Pos) CanMove(white bool) bool {
	r, f := b.kingSq(!white)
	return r >= 0 && !b.Attacked(r, f, white)
}

func (b Pos) InCheck(white bool) bool {
	r, f := b.kingSq(white)
	return r >= 0 && b.Attacked(r, f, !white)
}

var pieceNames = map[byte]string{'p': "Pawn", 'n': "Knight", 'b': "Bishop", 'r': "Rook", 'q': "Queen", 'k': "King"}

// Describe turns "g1f3" into "Knight g1 → f3".
func (b Pos) Describe(uci string) string {
	if len(uci) < 4 {
		return uci
	}
	f, r := int(uci[0]-'a'), int(uci[1]-'1')
	name := "Piece"
	if f >= 0 && f < 8 && r >= 0 && r < 8 && b[r][f] != 0 {
		p := b[r][f]
		if isWhite(p) {
			p += 32
		}
		name = pieceNames[p]
	}
	s := fmt.Sprintf("%s %s → %s", name, uci[0:2], uci[2:4])
	if name == "King" && (uci == "e1g1" || uci == "e8g8") {
		s = "Castle short (O-O)"
	}
	if name == "King" && (uci == "e1c1" || uci == "e8c8") {
		s = "Castle long (O-O-O)"
	}
	if len(uci) == 5 {
		s += " =" + pieceNames[uci[4]]
	}
	return s
}
