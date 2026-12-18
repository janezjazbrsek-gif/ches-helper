package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Engine struct {
	path  string
	cmd   *exec.Cmd
	in    io.WriteCloser
	lines chan string
}

type Result struct {
	Move  string // UCI, "" if no legal move
	Score string // "+0.35", "Mate in 3", ...
	Mate  int
	CP    int
	PV    []string
	Note  string
}

func NewEngine(path string) (*Engine, error) {
	e := &Engine{path: path}
	return e, e.start()
}

func (e *Engine) start() error {
	cmd := exec.Command(e.path)
	hideWindow(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	e.cmd, e.in = cmd, in
	e.lines = make(chan string, 256)
	go func(ch chan string) {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			ch <- sc.Text()
		}
		close(ch)
	}(e.lines)
	e.send("uci")
	if _, err := e.waitFor("uciok", 10*time.Second); err != nil {
		e.Close()
		return err
	}
	threads := runtime.NumCPU() / 2
	if threads < 1 {
		threads = 1
	}
	e.send(fmt.Sprintf("setoption name Threads value %d", threads))
	e.send("setoption name Hash value 128")
	e.send("isready")
	_, err = e.waitFor("readyok", 10*time.Second)
	return err
}

func (e *Engine) send(s string) { fmt.Fprintln(e.in, s) }

func (e *Engine) waitFor(prefix string, timeout time.Duration) ([]string, error) {
	var got []string
	t := time.NewTimer(timeout)
	defer t.Stop()
	for {
		select {
		case l, ok := <-e.lines:
			if !ok {
				return got, errors.New("engine stopped")
			}
			got = append(got, l)
			if strings.HasPrefix(l, prefix) {
				return got, nil
			}
		case <-t.C:
			return got, errors.New("engine timeout")
		}
	}
}

func (e *Engine) Close() {
	if e.cmd != nil && e.cmd.Process != nil {
		e.send("quit")
		done := make(chan struct{})
		go func() { e.cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(time.Second):
			e.cmd.Process.Kill()
		}
	}
}

// Best analyses a FEN for a fixed time. Restarts the engine if it died.
func (e *Engine) Best(fen string, think time.Duration) (Result, error) {
	res, err := e.best(fen, think)
	if err != nil {
		e.Close()
		if err2 := e.start(); err2 != nil {
			return res, err2
		}
		res, err = e.best(fen, think)
	}
	return res, err
}

func (e *Engine) best(fen string, think time.Duration) (Result, error) {
	e.send("position fen " + fen)
	e.send(fmt.Sprintf("go movetime %d", think.Milliseconds()))
	lines, err := e.waitFor("bestmove", think+15*time.Second)
	if err != nil {
		return Result{}, err
	}
	var r Result
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if f[0] == "bestmove" && len(f) > 1 {
			if f[1] != "(none)" {
				r.Move = f[1]
			}
		}
		if f[0] != "info" {
			continue
		}
		for i := 0; i < len(f)-1; i++ {
			if f[i] == "score" && i+2 < len(f) {
				v, _ := strconv.Atoi(f[i+2])
				if f[i+1] == "cp" {
					r.CP, r.Mate = v, 0
				} else if f[i+1] == "mate" {
					r.Mate = v
				}
			}
			if f[i] == "pv" {
				r.PV = append([]string(nil), f[i+1:]...)
				break
			}
		}
	}
	switch {
	case r.Mate > 0:
		r.Score = fmt.Sprintf("Mate in %d", r.Mate)
	case r.Mate < 0:
		r.Score = fmt.Sprintf("Gets mated in %d", -r.Mate)
	default:
		r.Score = fmt.Sprintf("%+.2f", float64(r.CP)/100)
	}
	return r, nil
}
