package bridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"sync"
	"time"

	"hub.local/internal/proc"
)

type pending struct {
	reply chan Reply
	token string
	notes chan message // progress; dropped when the caller is too slow to read it
}

// Stdio talks to a program over its stdin and stdout.
type Stdio struct {
	p    *proc.Proc
	info json.RawMessage
	log  func(string)

	wmu sync.Mutex // one line at a time

	mu      sync.Mutex
	next    int64
	waiting map[string]*pending
	closed  bool
	done    chan struct{}
	err     error
}

// OpenStdio does the initialize exchange with a program that has just started.
func OpenStdio(ctx context.Context, p *proc.Proc, version string, log func(string)) (*Stdio, error) {
	s := &Stdio{p: p, log: log, waiting: map[string]*pending{}, done: make(chan struct{})}
	go s.read()
	r, err := s.Call(ctx, "initialize", initParams(version), nil)
	if err == nil && r.Error != nil {
		err = fmt.Errorf("initialize: %s", r.Error)
	}
	if err == nil {
		_, err = negotiated(r.Result)
	}
	if err == nil {
		s.info = r.Result
		err = s.write(message{JSONRPC: "2.0", Method: "notifications/initialized"})
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Stdio) Info() json.RawMessage { return s.info }
func (s *Stdio) Done() <-chan struct{} { return s.done }
func (s *Stdio) Err() error            { return s.err }
func (s *Stdio) Close()                { s.p.Stop(3 * time.Second) }

func (s *Stdio) write(m message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_, err = s.p.Stdin.Write(append(b, '\n'))
	return err
}

func (s *Stdio) Call(ctx context.Context, method string, params json.RawMessage, n Notify) (Reply, error) {
	params, token, n := swapToken(params, n)
	w := &pending{reply: make(chan Reply, 1), token: token, notes: make(chan message, 64)}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return Reply{}, ErrClosed
	}
	s.next++
	id := strconv.FormatInt(s.next, 10)
	s.waiting[id] = w
	s.mu.Unlock()
	drop := func() { s.mu.Lock(); delete(s.waiting, id); s.mu.Unlock() }

	if err := s.write(message{JSONRPC: "2.0", ID: json.RawMessage(id), Method: method, Params: params}); err != nil {
		drop()
		return Reply{}, ErrClosed
	}
	for {
		select {
		case m := <-w.notes:
			n(m.Method, m.Params)
		case r := <-w.reply:
			return r, nil
		case <-s.done:
			select { // it may have answered and then stopped
			case r := <-w.reply:
				return r, nil
			default:
				return Reply{}, ErrClosed
			}
		case <-ctx.Done():
			drop()
			if method != "initialize" {
				p, _ := json.Marshal(map[string]any{"requestId": json.RawMessage(id), "reason": "the caller is gone"})
				go s.write(message{JSONRPC: "2.0", Method: "notifications/cancelled", Params: p})
			}
			return Reply{}, ctx.Err()
		}
	}
}

func (s *Stdio) read() {
	r := bufio.NewReaderSize(s.p.Stdout, 1<<16)
	var err error
	for {
		var line []byte
		line, err = r.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			s.handle(line)
		}
		if err != nil {
			break
		}
	}
	s.p.Stdout.Close()
	s.p.Stop(time.Second) // stdout is gone, so nothing more can come
	s.mu.Lock()
	s.closed = true
	if s.err = s.p.Err(); s.err == nil && err != io.EOF {
		s.err = err
	}
	s.mu.Unlock()
	close(s.done)
}

func (s *Stdio) handle(line []byte) {
	var m message
	if json.Unmarshal(line, &m) != nil || m.JSONRPC != "2.0" {
		s.log(string(line)) // a stray print, which would otherwise be lost
		return
	}
	switch {
	case m.Method != "" && m.ID != nil:
		go s.write(answerServer(m))
	case m.Method != "":
		if m.Method != "notifications/progress" {
			return
		}
		var p struct {
			ProgressToken json.RawMessage `json:"progressToken"`
		}
		json.Unmarshal(m.Params, &p)
		s.mu.Lock()
		for _, w := range s.waiting {
			if w.token != "" && w.token == string(p.ProgressToken) {
				select {
				case w.notes <- m:
				default:
				}
			}
		}
		s.mu.Unlock()
	default:
		s.mu.Lock()
		w := s.waiting[string(m.ID)]
		delete(s.waiting, string(m.ID))
		s.mu.Unlock()
		if w == nil {
			return
		}
		if isNull(m.Error) {
			m.Error = nil
			if m.Result == nil {
				m.Result = json.RawMessage(`{}`)
			}
		}
		w.reply <- Reply{Result: m.Result, Error: m.Error}
	}
}
