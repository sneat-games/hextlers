package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sneat-games/hextlers/match"
	"github.com/sneat-games/hextlers/packs"
)

type announcement chan string

func (a announcement) Write(p []byte) (int, error) { a <- string(p); return len(p), nil }

func startRoom(t *testing.T, humans int) (string, string) {
	t.Helper()
	sel, _ := packs.Compose("standard,cities-and-knights")
	game, err := match.OpenTable(sel, "expansion", 2, 4, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	announce := make(announcement, 1)
	done := make(chan error, 1)
	go func() { done <- serve(ctx, "127.0.0.1:0", newRoom(game, humans), announce) }()
	select {
	case err := <-done:
		cancel()
		t.Fatal(err)
	case text := <-announce:
		t.Cleanup(func() {
			cancel()
			if err := <-done; !errors.Is(err, http.ErrServerClosed) {
				t.Error(err)
			}
		})
		if !strings.HasPrefix(text, warning+"\n") {
			t.Fatal(text)
		}
		fields := strings.Fields(strings.TrimPrefix(text, warning))
		return fields[0], fields[len(fields)-1]
	}
	return "", ""
}

func joinBody(code string) string {
	nonce := make([]byte, 16)
	rand.Read(nonce)
	return fmt.Sprintf(`{"Code":%q,"Nonce":%q}`, code, hex.EncodeToString(nonce))
}

// Play using only the address, join code and documented HTTP responses.
func TestRoomProtocol(t *testing.T) {
	base, code := startRoom(t, 2)
	client := &http.Client{Timeout: 12 * time.Second}
	call := func(path, token, body string, want int) []byte {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req, err := http.NewRequestWithContext(t.Context(), method, base+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		raw, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatal(path, resp.StatusCode, string(raw), err)
		}
		return raw
	}
	info := string(call("", "", "", 200))
	if !strings.Contains(info, warning) || strings.Contains(info, code) || !strings.Contains(info, `"Version":1`) {
		t.Fatal(info)
	}
	call("/other", "", "", 404)
	call("/view", "unknown", "", 401)
	call("/join", "", `{"Code":"X"}`, 403)
	for _, bad := range []string{`{"Code":"x","Other":2}`, `{"Code":"x","Code":"y"}`, `{}{}`, strings.Repeat(" ", 1025) + "{}"} {
		call("/join", "", bad, 400)
	}
	join := joinBody(code)
	first := join
	var tokens [3]string
	for i := 1; i <= 2; i++ {
		if i > 1 {
			join = joinBody(code)
		}
		var ticket struct {
			Seat  int
			Token string
		}
		if err := json.Unmarshal(call("/join", "", join, 200), &ticket); err != nil || ticket.Seat != i || ticket.Token == "" {
			t.Fatal(i, err)
		}
		tokens[i] = ticket.Token
		if i == 1 && !strings.Contains(string(call("/join", "", first, 200)), ticket.Token) {
			t.Fatal("lost seat after join retry")
		}
		if i == 1 {
			call("/action", tokens[i], `{"Revision":1,"Choice":0}`, 409)
		}
	}
	call("/join", "", joinBody(code), 403)
	if !strings.Contains(string(call("/join", "", first, 200)), tokens[1]) {
		t.Fatal("full room retry changed token")
	}
	call("/action", tokens[1], `{"Choice":0,"Dice":[1,2]}`, 400)
	call("/action", tokens[1], `{"Revision":2}`, 409)
	call("/action", tokens[2], `{"Revision":2,"Choice":0}`, 409)
	call("/action", tokens[1], `{"Revision":2,"Choice":999}`, 409)
	call("/view?after=-1", tokens[1], "", 400)
	read := func(raw []byte) state {
		var s state
		if err := json.Unmarshal(raw, &s); err != nil || s.Failed || strings.Contains(string(raw), "Decks") || strings.Contains(string(raw), "Bank") {
			t.Fatal("bad view", err)
		}
		return s
	}
	s := read(call("/view", tokens[1], "", 200))
	idle := false
	for range 200 {
		if s.Game.Won != 0 {
			if !idle || len(s.Game.Menu) > 0 || s.Game.Score[s.Game.Won] < 4 {
				t.Fatal("premature end")
			}
			t.Log("winner", s.Game.Won, "at revision", s.Revision)
			return
		}
		p := s.Game.P
		other := read(call("/view", tokens[3-p], "", 200))
		if other.Game.Seat != 3-p || len(other.Game.Menu) > 0 || other.Game.Phase != s.Game.Phase {
			t.Fatal("another player's choices escaped")
		}
		s = read(call("/view", tokens[p], "", 200))
		if len(s.Game.Menu) == 0 {
			t.Fatal("empty menu")
		}
		if !idle && s.Game.Before {
			idle = true
			prev := s.Revision
			client.CloseIdleConnections()
			s = read(call(fmt.Sprintf("/view?after=%d", prev), tokens[p], "", 200))
			if s.Game.Seat != p || s.Revision <= prev || s.Game.Before || len(s.Game.Dice) != 3 {
				t.Fatal("reconnect after idle pre-roll", s.Revision)
			}
			continue
		}
		choice := 0
		for i, m := range s.Game.Menu {
			if strings.HasPrefix(string(m), `["city"`) || strings.HasPrefix(string(m), `["settle"`) {
				choice = i
				break
			}
		}
		move := fmt.Sprintf(`{"Revision":%d,"Choice":%d}`, s.Revision, choice)
		s = read(call("/action", tokens[p], move, 200))
		call("/action", tokens[p], move, 409)
	}
	t.Fatal("no winner")
}

// A bot that starts must move without waiting for a person, and the first turn
// after introductory homes must have its full time.
func TestRoomStartsItsFirstSeat(t *testing.T) {
	sel, _ := packs.Compose("standard,cities-and-knights")
	open := func(humans int, options match.TableOptions) *room {
		t.Helper()
		options.Classic = true
		game, err := match.OpenTableWith(sel, "standard", 3, 10, [32]byte{4}, options)
		if err != nil {
			t.Fatal(err)
		}
		r := newRoom(game, humans)
		for i := range humans {
			r.tick(time.Now().Add(time.Hour))
			if r.rev != i || !r.deadline.IsZero() {
				t.Fatal("the game ran before everybody was there")
			}
			r.join(r.code, strings.Repeat(string(rune('a'+i)), 32))
		}
		return r
	}
	r := open(1, match.TableOptions{First: 2})
	for range 4 {
		r.tick(r.deadline)
	}
	if v := r.actor(); r.failed || v.P != 3 && v.P != 1 || v.Opening != 5 {
		t.Fatal("the bots did not place", v.P, v.Opening)
	}
	r = open(1, match.TableOptions{First: 1})
	if !r.deadline.IsZero() {
		t.Fatal("a person has no clock during the placement")
	}
	r = open(2, match.TableOptions{First: 1, Island: match.IntroductoryHomes})
	if left := time.Until(r.deadline); left < 50*time.Second {
		t.Fatal("no time for the first turn", left)
	}
	r = open(1, match.TableOptions{First: 3, Island: match.IntroductoryHomes})
	if left := time.Until(r.deadline); left > time.Second {
		t.Fatal("the bot waits", left)
	}
}

func TestRoomClock(t *testing.T) {
	sel, _ := packs.Compose("standard,cities-and-knights")
	game, err := match.OpenTable(sel, "standard", 2, 4, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	r := newRoom(game, 1)
	r.tick(time.Now())
	if r.rev != 0 {
		t.Fatal("clock advanced an empty room")
	}
	r.join(r.code, strings.Repeat("a", 32))
	for range 8 {
		if r.actor().P == 1 {
			if !r.submit(1, r.rev, 0) {
				t.Fatal("setup failed")
			}
		} else {
			rev := r.rev
			r.tick(r.deadline.Add(-time.Millisecond))
			if rev != r.rev {
				t.Fatal("early Scout")
			}
			r.tick(r.deadline)
			if rev == r.rev || r.failed {
				t.Fatal("Scout missed placement")
			}
		}
	}
	now := time.Now()
	v := r.actor()
	old := r.deadline
	if old.IsZero() || v.Opening != 0 {
		t.Fatal("missing clock")
	}
	v.Discard = 1
	if nextDeadline(v, v, 2, old, now) != old {
		t.Fatal("discard reset")
	}
	v.Discard = 0
	v.Phase = ""
	if got := nextDeadline(v, v, 2, old, now); got.Sub(old) != 10*time.Second {
		t.Fatal("bonus", got)
	}
	r.deadline = now.Add(-time.Second)
	if r.submit(1, r.rev, 0) {
		t.Fatal("late move")
	}
	rev := r.rev
	r.tick(now)
	if rev == r.rev || r.failed {
		t.Fatal("no timeout")
	}
}

func TestRoomTradeProtocol(t *testing.T) {
	sel, _ := packs.Compose("standard,cities-and-knights")
	game, err := match.OpenTable(sel, "standard", 3, 10, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	r := newRoom(game, 2)
	_, first := r.join(r.code, strings.Repeat("a", 32))
	_, second := r.join(r.code, strings.Repeat("b", 32))
	for range 12 {
		if r.actor().P == 3 {
			r.tick(r.deadline)
		} else if !r.submit(r.actor().P, r.rev, 0) {
			t.Fatal("placement")
		}
	}
	original := r.deadline
	request := func(token string, revision int, trade string, want int) state {
		t.Helper()
		w := httptest.NewRecorder()
		path := "/v1/trade"
		method := "POST"
		body := fmt.Sprintf(`{"Revision":%d,"Trade":%s}`, revision, trade)
		if trade == "" {
			method, path, body = "GET", fmt.Sprintf("/v1/view?after=%d", revision), ""
		}
		q := httptest.NewRequest(method, path, strings.NewReader(body))
		q.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w, q)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String(), trade)
		}
		var v state
		if want == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || v.Failed {
				t.Fatal(err)
			}
		}
		return v
	}
	const send = `{"Op":"offer","Peers":[2,3],"Give":[1,0,0,0,0,0,0,0,0],"Take":[0,1,0,0,0,0,0,0,0]}`
	const answer = `{"Op":"reply","Give":[1,0,0,0,0,0,0,0,0],"Take":[0,1,0,0,0,0,0,0,0]}`
	const accept = `{"Op":"accept","Peer":2}`
	request(first, r.rev, `{"Op":"pass","Seat":2}`, 400)
	request(second, r.rev, send, 409)
	rev := r.rev
	request(first, rev, send, 200)
	request(second, rev, answer, 409)
	request(second, r.rev, answer, 200)
	request(first, r.rev, answer, 409)
	r.tick(r.replyAt)
	if r.game.Awaiting(3) != 0 || r.failed || r.deadline != original {
		t.Fatal("offer clock or Scout reply")
	}
	rev = r.rev
	v := request(first, rev, accept, 200)
	if r.deadline.Sub(original) != 10*time.Second || len(v.Game.Trades) != 1 || v.Game.Trades[0].Peer != 2 {
		t.Fatal("settlement")
	}
	request(first, rev, accept, 409)
	request(first, r.rev, `{"Op":"offer","Peers":[3],"Give":[0,1,0,0,0,0,0,0,0],"Take":[1,0,0,0,0,0,0,0,0]}`, 200)
	r.deadline = time.Now().Add(-time.Second)
	request(first, r.rev, `{"Op":"cancel"}`, 409)
	if r.view(t.Context(), 1, -1).Game.Market.Offer != nil {
		t.Fatal("expired terms returned on reconnect")
	}
	for range cap(r.polls) {
		r.polls <- struct{}{}
	}
	request(first, r.rev, "", 429)
	<-r.polls
	request(first, r.rev-1, "", 200)
}

// classicRoom plays until the given seat can trade and both seats hold cards.
func classicRoom(t *testing.T, humans, seat int) *room {
	t.Helper()
	sel, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	for seed := range byte(20) {
		game, err := match.OpenTableWith(sel, "standard", 2, 10, [32]byte{seed}, match.TableOptions{Classic: true, StartingCards: match.BothNamed})
		if err != nil {
			t.Fatal(err)
		}
		r := newRoom(game, humans)
		for i := range humans {
			r.join(r.code, strings.Repeat(string("ab"[i]), 32))
		}
		for range 60 {
			v := r.actor()
			if v.Opening == 0 && v.P == seat && v.Market.Open && game.View(1).Hand[0] > 0 && game.View(2).Hand[1] > 0 {
				return r
			}
			r.advance(0, v.P > humans)
			if r.failed {
				t.Fatal("setup failed")
			}
		}
	}
	t.Fatal("no open market")
	return nil
}

// A person proposes to a Scout that plays its own turn.
func TestRoomScoutAnswersProposal(t *testing.T) {
	r := classicRoom(t, 1, 2)
	if !r.trade(1, r.rev, match.Trade{Op: "propose", Give: []int{0, 1, 0, 0, 0, 0, 0, 0, 0}, Take: []int{1, 0, 0, 0, 0, 0, 0, 0, 0}}) {
		t.Fatal("refused the proposal")
	}
	r.tick(r.deadline)
	if r.failed || r.actor().Market.Offer != nil {
		t.Fatal("Scout did not answer the proposal")
	}
	r.tick(r.deadline)
	if r.failed {
		t.Fatal("the room stopped after the answer")
	}
}

func TestRoomPaysTimeOncePerPartner(t *testing.T) {
	r := classicRoom(t, 2, 1)
	wood, stone := []int{1, 0, 0, 0, 0, 0, 0, 0, 0}, []int{0, 1, 0, 0, 0, 0, 0, 0, 0}
	start := time.Now().Add(time.Minute)
	r.deadline = start
	for deal, want := range []time.Duration{10 * time.Second, 10 * time.Second} {
		give, take := wood, stone
		if deal == 1 {
			give, take = stone, wood
		}
		if !r.trade(2, r.rev, match.Trade{Op: "propose", Give: give, Take: take}) || !r.trade(1, r.rev, match.Trade{Op: "accept", Peer: 2}) {
			t.Fatal("deal refused", deal)
		}
		if got := r.deadline.Sub(start); got != want {
			t.Fatal("wrong time after deal", deal, got)
		}
	}
}
