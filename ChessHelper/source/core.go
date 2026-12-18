package main

import (
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Snapshot is what the window draws.
type Snapshot struct {
	Status      string
	HaveBoard   bool
	Board       Rect // screen coordinates
	HavePos     bool
	Pos         Pos
	WhiteBottom bool
	Manual      bool
	AutoOrient  bool
	Paused      bool
	Arrows      bool
	Thinking    bool
	W, B        Result
	WNote       string
	BNote       string
	Learned     int
}

type Core struct {
	mu sync.Mutex
	s  Snapshot

	profiles  []*Profile
	learnReq  bool
	detectReq bool
	lastDet   time.Time
	lastSB    ScreenBoard
	stable    int
	doneFEN   string
	eng       *Engine
	engErr    string
	Think     time.Duration

	// supplied by the platform layer
	Capture    func(x, y, w, h int) *Img // screen coordinates
	Screen     func() (x, y, w, h int)   // whole virtual desktop
	Changed    func()
	EnginePath string
}

func NewCore() *Core {
	c := &Core{Think: 900 * time.Millisecond}
	c.s.AutoOrient = true
	c.s.WhiteBottom = true
	c.s.Arrows = true
	c.s.Status = "Starting…"
	c.loadProfiles()
	c.s.Learned = len(c.profiles)
	return c
}

func (c *Core) Snap() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.s
}

func (c *Core) update(f func(s *Snapshot)) {
	c.mu.Lock()
	f(&c.s)
	c.mu.Unlock()
	if c.Changed != nil {
		c.Changed()
	}
}

func (c *Core) setStatus(msg string) { c.update(func(s *Snapshot) { s.Status = msg }) }

// --- user actions (called from the UI thread)

func (c *Core) RequestLearn() {
	c.mu.Lock()
	c.learnReq = true
	c.mu.Unlock()
}
func (c *Core) RequestDetect() {
	c.update(func(s *Snapshot) {
		s.Manual = false
		s.AutoOrient = true
		s.HaveBoard = false
		s.Status = "Looking for a chess board…"
	})
	c.mu.Lock()
	c.detectReq = true
	c.doneFEN = ""
	c.mu.Unlock()
}
func (c *Core) SetManualBoard(r Rect) {
	c.update(func(s *Snapshot) { s.Manual = true; s.HaveBoard = true; s.Board = r; s.Status = "Board selected." })
	c.mu.Lock()
	c.doneFEN = ""
	c.mu.Unlock()
}
func (c *Core) Flip() {
	c.update(func(s *Snapshot) { s.AutoOrient = false; s.WhiteBottom = !s.WhiteBottom })
	c.mu.Lock()
	c.doneFEN = ""
	c.mu.Unlock()
}
func (c *Core) TogglePause()  { c.update(func(s *Snapshot) { s.Paused = !s.Paused }) }
func (c *Core) ToggleArrows() { c.update(func(s *Snapshot) { s.Arrows = !s.Arrows }) }
func (c *Core) ForgetPieces() {
	c.mu.Lock()
	c.profiles = nil
	c.doneFEN = ""
	c.mu.Unlock()
	c.saveProfiles()
	c.update(func(s *Snapshot) { s.Learned = 0; s.HavePos = false; s.Status = "Forgot all learned pieces." })
}

// --- worker

func (c *Core) Run() {
	for {
		c.Step()
		time.Sleep(350 * time.Millisecond)
	}
}

func (c *Core) Step() {
	snap := c.Snap()
	if snap.Paused {
		return
	}
	c.mu.Lock()
	detect := c.detectReq || (!snap.HaveBoard && !snap.Manual && time.Since(c.lastDet) > 1500*time.Millisecond)
	c.detectReq = false
	c.mu.Unlock()

	if detect {
		vx, vy, vw, vh := c.Screen()
		full := c.Capture(vx, vy, vw, vh)
		c.lastDet = time.Now()
		if full == nil {
			c.setStatus("Couldn't take a screenshot.")
			return
		}
		r, ok := FindBoard(full)
		if !ok {
			c.update(func(s *Snapshot) {
				s.HaveBoard = false
				s.HavePos = false
				s.Status = "No chess board found on screen. Make sure the whole board is visible, or use 'Select board'."
			})
			return
		}
		r.X += float64(vx)
		r.Y += float64(vy)
		c.update(func(s *Snapshot) { s.HaveBoard = true; s.Board = r; s.Status = "Board found." })
		snap = c.Snap()
	}
	if !snap.HaveBoard {
		return
	}

	// capture just the board (with a small margin)
	br := snap.Board
	ix, iy := int(br.X)-2, int(br.Y)-2
	iw, ih := int(br.W)+6, int(br.H)+6
	img := c.Capture(ix, iy, iw, ih)
	if img == nil {
		c.setStatus("Couldn't take a screenshot.")
		return
	}
	rr := Rect{X: br.X - float64(ix), Y: br.Y - float64(iy), W: br.W, H: br.H}

	if !snap.Manual && CheckerScore(img, rr) < 0.6 {
		c.update(func(s *Snapshot) {
			s.HaveBoard = false
			s.HavePos = false
			s.Status = "Lost the board – searching again…"
		})
		return
	}

	c.mu.Lock()
	learn := c.learnReq
	c.learnReq = false
	c.mu.Unlock()
	if learn {
		p, wb, msg := Learn(img, rr)
		if p == nil {
			c.setStatus(msg)
			return
		}
		c.mu.Lock()
		c.profiles = append(c.profiles, p)
		if len(c.profiles) > 8 {
			c.profiles = c.profiles[1:]
		}
		c.doneFEN = ""
		n := len(c.profiles)
		c.mu.Unlock()
		c.saveProfiles()
		c.update(func(s *Snapshot) {
			s.Learned = n
			s.WhiteBottom = wb
			s.Status = "Pieces learned! Now play – moves update automatically."
		})
	}

	c.mu.Lock()
	profiles := c.profiles
	c.mu.Unlock()
	if len(profiles) == 0 {
		c.setStatus("Start a NEW game (pieces in starting position), then click 'Learn pieces'.")
		return
	}

	sb, cost := Read(img, rr, profiles)
	if sb != c.lastSB {
		c.lastSB = sb
		c.stable = 0
		return // wait until the picture stops changing (animations, dragging)
	}
	c.stable++

	if snap.AutoOrient {
		if wb, sure := GuessWhiteBottom(sb); sure && wb != snap.WhiteBottom {
			c.update(func(s *Snapshot) { s.WhiteBottom = wb })
			snap.WhiteBottom = wb
		}
	}
	pos := Pos(ToPosition(sb, snap.WhiteBottom))
	fenKey := pos.FEN(true)
	c.mu.Lock()
	same := fenKey == c.doneFEN
	c.mu.Unlock()
	if same {
		return
	}

	if ok, why := pos.Sane(); !ok {
		msg := "Can't read the position clearly (" + why + ")."
		if cost > 0.2 {
			msg += " These pieces look new – at the start of a game click 'Learn pieces'."
		}
		c.update(func(s *Snapshot) { s.HavePos = false; s.Status = msg })
		return
	}

	if c.eng == nil {
		e, err := NewEngine(c.EnginePath)
		if err != nil {
			c.setStatus("Couldn't start Stockfish: " + err.Error() + ". Keep stockfish.exe next to ChessHelper.exe.")
			return
		}
		c.eng = e
	}

	c.update(func(s *Snapshot) {
		s.HavePos = true
		s.Pos = pos
		s.Thinking = true
		s.W, s.B = Result{}, Result{}
		s.WNote, s.BNote = "thinking…", "thinking…"
		s.Status = "Analysing…"
	})

	for _, white := range []bool{true, false} {
		var r Result
		note := ""
		if !pos.CanMove(white) {
			if white {
				note = "Not possible – Black is in check"
			} else {
				note = "Not possible – White is in check"
			}
		} else {
			var err error
			r, err = c.eng.Best(pos.FEN(white), c.Think)
			if err != nil {
				note = "Engine error: " + err.Error()
			} else if r.Move == "" {
				if pos.InCheck(white) {
					note = "Checkmate"
				} else {
					note = "Stalemate"
				}
			}
		}
		c.update(func(s *Snapshot) {
			if white {
				s.W, s.WNote = r, note
			} else {
				s.B, s.BNote = r, note
			}
		})
	}
	c.mu.Lock()
	c.doneFEN = fenKey
	c.mu.Unlock()
	c.update(func(s *Snapshot) { s.Thinking = false; s.Status = "Ready. Watching the board…" })
}

// --- saving learned pieces

func profilePath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "ChessHelper", "pieces.gob")
}

func (c *Core) saveProfiles() {
	p := profilePath()
	os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.Create(p)
	if err != nil {
		return
	}
	defer f.Close()
	c.mu.Lock()
	defer c.mu.Unlock()
	gob.NewEncoder(f).Encode(c.profiles)
}

func (c *Core) loadProfiles() {
	f, err := os.Open(profilePath())
	if err != nil {
		return
	}
	defer f.Close()
	var ps []*Profile
	if gob.NewDecoder(f).Decode(&ps) == nil {
		c.profiles = ps
	}
}

var _ = fmt.Sprintf
