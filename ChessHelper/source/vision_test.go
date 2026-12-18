package main

import (
	"encoding/json"
	"image"
	"image/draw"
	_ "image/png"
	"os"
	"strings"
	"testing"
	"time"
)

func loadImg(t *testing.T, path string) *Img {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := src.Bounds()
	rgba := image.NewRGBA(b)
	draw.Draw(rgba, b, src, b.Min, draw.Src)
	m := &Img{W: b.Dx(), H: b.Dy(), Pix: make([]byte, b.Dx()*b.Dy()*4)}
	for i := 0; i < b.Dx()*b.Dy(); i++ {
		m.Pix[i*4], m.Pix[i*4+1], m.Pix[i*4+2], m.Pix[i*4+3] = rgba.Pix[i*4+2], rgba.Pix[i*4+1], rgba.Pix[i*4], 255
	}
	return m
}

func boardFEN(p Pos) string { return strings.Fields(p.FEN(true))[0] }

func TestVision(t *testing.T) {
	var cases []struct {
		File    string
		Fen     string
		Flipped bool
	}
	data, _ := os.ReadFile("testdata/cases.json")
	json.Unmarshal(data, &cases)

	var profiles []*Profile
	for _, name := range []string{"g_start.png", "b_start_flipped.png"} {
		m := loadImg(t, "testdata/"+name)
		r, ok := FindBoard(m)
		if !ok {
			t.Fatalf("%s: board not found", name)
		}
		p, wb, msg := Learn(m, r)
		if p == nil {
			t.Fatalf("%s: learn failed: %s", name, msg)
		}
		t.Logf("%s learned, whiteBottom=%v thr=%.3f", name, wb, p.Thr)
		profiles = append(profiles, p)
	}
	for _, c := range cases {
		t0 := time.Now()
		m := loadImg(t, "testdata/"+c.File)
		r, ok := FindBoard(m)
		dt := time.Since(t0)
		if !ok {
			t.Errorf("%s: no board", c.File)
			continue
		}
		sb, cost := Read(m, r, profiles)
		wb, sure := GuessWhiteBottom(sb)
		got := boardFEN(Pos(ToPosition(sb, wb)))
		status := "OK"
		if got != c.Fen || wb == c.Flipped {
			status = "FAIL"
			t.Errorf("%s: got %s want %s (wb=%v sure=%v)", c.File, got, c.Fen, wb, sure)
		}
		t.Logf("%s %s rect=%.1f,%.1f %.1fx%.1f cost=%.3f find=%v", status, c.File, r.X, r.Y, r.W, r.H, cost, dt)
	}
}

func TestEngine(t *testing.T) {
	path := os.Getenv("SF")
	if path == "" {
		t.Skip("no SF")
	}
	e, err := NewEngine(path)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	fen := "r1bq1rk1/pp2bppp/2n1pn2/3p4/2PP4/2N1PN2/PP2BPPP/R2QKB1R"
	for _, side := range []string{"w", "b"} {
		r, err := e.Best(fen+" "+side+" KQ - 0 1", 500*time.Millisecond)
		t.Logf("%s: %+v err=%v", side, r, err)
	}
	r, _ := e.Best("7k/6Q1/6K1/8/8/8/8/8 b - - 0 1", 200*time.Millisecond)
	t.Logf("mated: %+v", r)
}
