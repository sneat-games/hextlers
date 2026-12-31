package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/sneat-games/hextlers/match"
)

const warning = "Stopping the server ends this game. There are no saved games."

// One process hosts one game. All transitions, including timeouts and
// reconnect snapshots, are serialized. Never hold the lock over network I/O.
type room struct {
	mu       sync.Mutex
	game     *match.Table
	humans   int
	code     string
	seats    map[string]int
	tickets  map[string]string
	polls    chan struct{}
	replyAt  time.Time
	rev      int
	changed  chan struct{}
	deadline time.Time
	failed   bool
}

func newRoom(game *match.Table, humans int) *room {
	return &room{game: game, humans: humans, code: rand.Text()[:12], seats: map[string]int{}, tickets: map[string]string{}, polls: make(chan struct{}, 8), changed: make(chan struct{})}
}

func (r *room) publish() {
	r.rev++
	close(r.changed)
	r.changed = make(chan struct{})
}

func (r *room) join(code, nonce string) (int, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key, err := hex.DecodeString(nonce)
	if code != r.code || err != nil || len(key) != 16 {
		return 0, ""
	}
	if token, ok := r.tickets[string(key)]; ok {
		return r.seats["Bearer "+token], token
	}
	if len(r.seats) == r.humans {
		return 0, ""
	}
	seat, token := len(r.seats)+1, rand.Text()
	r.tickets[string(key)] = token
	r.seats["Bearer "+token] = seat
	if len(r.seats) == r.humans {
		// The table waits for its people. Now the first seat gets its time, also
		// when a bot starts or the homes stand already.
		before := r.actor()
		before.Opening = 1
		r.deadline = nextDeadline(before, r.actor(), r.humans, time.Time{}, time.Now())
	}
	r.publish()
	return seat, token
}

func (r *room) actor() match.SeatView { return r.game.View(r.game.View(0).P) }

func (r *room) advance(choice int, scout bool) {
	before := r.actor()
	var err error
	if scout {
		err = r.game.PlayScout(before.P, false)
	} else {
		err = r.game.Step(choice)
	}
	r.failed = err != nil
	r.deadline = nextDeadline(before, r.actor(), r.humans, r.deadline, time.Now())
	r.publish()
}

func nextDeadline(prev, v match.SeatView, humans int, old, now time.Time) time.Time {
	switch {
	case v.Won != 0:
		return time.Time{}
	case v.P > humans:
		return now.Add(time.Second)
	case v.Opening != 0:
		return time.Time{}
	case prev.P == v.P && prev.Discard > 0 && v.Discard > 0:
		return old
	case v.Before && v.Phase == "":
		return now.Add(time.Duration(v.Clock.Pre) * time.Second)
	case prev.Turn == v.Turn && prev.P == v.P && prev.Opening == 0 && !prev.Before && prev.Phase == "" && v.Phase == "" && prev.Discard == 0 && v.Discard == 0:
		return old.Add(time.Duration(v.Clock.Bonus) * time.Second)
	default:
		return now.Add(time.Duration(v.Clock.Turn) * time.Second)
	}
}

func (r *room) tick(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failed || r.deadline.IsZero() {
		return
	}
	if !now.Before(r.deadline) {
		r.advance(0, r.actor().P > r.humans)
	} else if seat := r.game.Awaiting(r.humans + 1); seat != 0 && !now.Before(r.replyAt) {
		r.failed = r.game.PlayScout(seat, true) != nil
		r.replyAt = time.Now().Add(time.Second)
		r.publish()
	}
}

func (r *room) ready(revision int) bool {
	return !r.failed && len(r.seats) == r.humans && r.rev == revision && (r.deadline.IsZero() || time.Now().Before(r.deadline))
}

func (r *room) trade(seat, revision int, c match.Trade) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Partners of a classic game can deal again and again. Only the first deal
	// with each of them in a turn earns time.
	again := c.Op == "accept" && slices.Contains(r.actor().Market.Used, c.Peer)
	if !r.ready(revision) || r.game.Trade(seat, c) != nil {
		return false
	}
	switch c.Op {
	case "offer":
		r.replyAt = time.Now().Add(time.Second)
	case "bank", "accept":
		if !again {
			r.deadline = r.deadline.Add(time.Duration(r.actor().Clock.Bonus) * time.Second)
		}
	}
	r.publish()
	return true
}

func (r *room) submit(seat, revision, choice int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.actor()
	if !r.ready(revision) || seat != v.P || choice < 0 || choice >= len(v.Menu) {
		return false
	}
	r.advance(choice, false)
	return !r.failed
}

type state struct {
	Revision, Joined, Humans int
	Deadline                 time.Time
	Failed                   bool
	Game                     match.SeatView
}

func (r *room) view(ctx context.Context, seat, after int) state {
	r.mu.Lock()
	if r.rev == after {
		ch := r.changed
		r.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
		case <-time.After(10 * time.Second):
		}
		r.mu.Lock()
	}
	defer r.mu.Unlock()
	game := r.game.View(seat)
	if !r.ready(r.rev) {
		game.Menu = nil
		game.Market.Offer = nil
		game.Market.Open = false
	}
	return state{r.rev, len(r.seats), r.humans, r.deadline, r.failed, game}
}

func decode(w http.ResponseWriter, q *http.Request, target any) bool {
	err := jsonv2.UnmarshalRead(http.MaxBytesReader(w, q.Body, 1024), target, jsonv2.RejectUnknownMembers(true))
	if err != nil {
		http.Error(w, "invalid request", 400)
	}
	return err == nil
}

func (r *room) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	out := json.NewEncoder(w)
	route := q.Method + " " + q.URL.Path
	switch route {
	case "GET /v1":
		v := r.view(q.Context(), 0, -1)
		_ = out.Encode(struct {
			Version, Seats, Humans, Joined, Goal int
			Mode, Warning                        string
		}{1, len(v.Game.Score) - 1, v.Humans, v.Joined, v.Game.Goal, v.Game.Mode, warning})
	case "POST /v1/join":
		var req struct{ Code, Nonce string }
		if !decode(w, q, &req) {
			return
		}
		seat, token := r.join(req.Code, req.Nonce)
		if seat == 0 {
			http.Error(w, "cannot join", http.StatusForbidden)
			return
		}
		_ = out.Encode(struct {
			Seat  int
			Token string
		}{seat, token})
	case "GET /v1/view", "POST /v1/action", "POST /v1/trade":
		r.mu.Lock()
		seat := r.seats[q.Header.Get("Authorization")]
		r.mu.Unlock()
		if seat == 0 {
			http.Error(w, "seat required", http.StatusUnauthorized)
			return
		}
		after := -1
		if route == "POST /v1/trade" {
			var req struct {
				Revision int
				Trade    match.Trade
			}
			if !decode(w, q, &req) {
				return
			}
			if !r.trade(seat, req.Revision, req.Trade) {
				http.Error(w, "unavailable trade", http.StatusConflict)
				return
			}
		} else if route == "POST /v1/action" {
			var req struct{ Revision, Choice *int }
			if !decode(w, q, &req) {
				return
			}
			if req.Revision == nil || req.Choice == nil || !r.submit(seat, *req.Revision, *req.Choice) {
				http.Error(w, "unavailable action", http.StatusConflict)
				return
			}
		} else if value := q.URL.Query().Get("after"); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				http.Error(w, "invalid revision", 400)
				return
			}
			select {
			case r.polls <- struct{}{}:
				defer func() { <-r.polls }()
			default:
				http.Error(w, "too many polls", http.StatusTooManyRequests)
				return
			}
			after = n
		}
		_ = out.Encode(r.view(q.Context(), seat, after))
	default:
		http.NotFound(w, q)
	}
}

func serve(ctx context.Context, address string, r *room, out io.Writer) error {
	l, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: r, ReadTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	_, _ = fmt.Fprintf(out, "%s\nhttp://%s/v1 · join code %s\n", warning, l.Addr(), r.code)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				_ = srv.Close()
				return
			case now := <-ticker.C:
				r.tick(now)
			}
		}
	}()
	return srv.Serve(l)
}
