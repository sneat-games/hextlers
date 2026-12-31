package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/sneat-games/hextlers/match"
	"github.com/sneat-games/hextlers/packs"
)

func local(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	command := args[0]
	f := flag.NewFlagSet(command, flag.ContinueOnError)
	f.SetOutput(out)
	seats := f.Int("seats", 2, "total seats (2–4)")
	mode := f.String("mode", "standard", "standard or expansion")
	goal := f.Int("goal", 0, "points to win (4–30, zero for preset)")
	starting := f.String("starting-cards", "second", "second (tiles at the second building), each (1 of each resource), both or none")
	bonus := f.Bool("bonus-cards", false, "free cards for the active player on every roll except seven")
	board := f.String("island", "shuffled", "shuffled, intro (introductory island) or homes (with homes, Standard only)")
	first := f.Int("first", 0, "seat that starts (zero draws one)")
	var address, botPath string
	var dirs []string
	var seed uint64
	var humans, limit int
	var peerTrades bool
	if command == "serve" {
		f.StringVar(&address, "listen", "127.0.0.1:8080", "local address")
		f.IntVar(&humans, "humans", 2, "players to wait for before starting")
	} else {
		f.Uint64Var(&seed, "seed", 1, "repeatable game seed")
		f.IntVar(&limit, "limit", 2000, "maximum decisions")
		usage := "extension folder, repeat for several"
		if command == "simulate" {
			usage += " (trusted only, executes Lean)"
			f.BoolVar(&peerTrades, "peer-trades", false, "let bots offer and respond to peer trades")
			f.StringVar(&botPath, "bot", "", "trusted local Starlark strategy file")
		}
		f.Func("extension", usage, func(dir string) error {
			dirs = append(dirs, dir)
			return nil
		})
	}
	if err := f.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	badSeats := *seats < 2 || *seats > 4 || command == "serve" && (humans < 1 || humans > *seats)
	badLimit := command != "serve" && (limit < 1 || limit > 100000)
	cards, known := map[string]match.StartingCards{
		"second": match.SecondBuilding, "each": match.EachResource, "none": match.NoStartingCards, "both": match.BothNamed,
	}[*starting]
	island, found := map[string]match.Island{
		"shuffled": match.ShuffledIsland, "intro": match.IntroductoryIsland, "homes": match.IntroductoryHomes,
	}[*board]
	if f.NArg() != 0 || badSeats || badLimit || !known || !found {
		return fmt.Errorf("check %s -help for valid arguments", command)
	}
	if *goal == 0 {
		*goal = 10
		if *mode == "expansion" {
			*goal = 13
		}
	}
	var entropy [32]byte
	binary.LittleEndian.PutUint64(entropy[:], seed)
	if command == "serve" {
		rand.Read(entropy[:])
	}
	selection, err := packs.Compose("standard,cities-and-knights")
	var validation packs.Report
	switch {
	case len(dirs) == 0:
	case command == "simulate":
		selection, validation, err = packs.CheckLocal(dirs...)
	default:
		selection, err = packs.OpenLocal(dirs...)
	}
	if err != nil {
		return err
	}
	result := struct {
		Seed             uint64
		Decisions, Limit int
		Packs            []packs.Pin
		Validation       packs.Report
		Winner           int
		Score            []int
		PeerOffers       *int `json:",omitempty"`
		// Rules counts what each house rule did, with one number for each seat.
		Rules []match.RuleStat `json:",omitempty"`
	}{Seed: seed, Limit: limit, Packs: selection.Describe().Packs, Validation: validation}
	options := match.TableOptions{StartingCards: cards, Classic: true, BonusCards: *bonus, Island: island, First: *first}
	if botPath != "" {
		strategy, err := os.ReadFile(botPath)
		if err != nil {
			return err
		}
		if len(strategy) == 0 {
			return fmt.Errorf("empty bot file %s", botPath)
		}
		options.Strategy = string(strategy)
	}
	table, err := match.OpenTableWith(selection, *mode, *seats, *goal, entropy, options)
	if err != nil {
		return err
	}
	if command == "serve" {
		return serve(ctx, address, newRoom(table, humans), out)
	}
	if command == "simulate" {
		game, err := table.Simulate(limit, peerTrades)
		if err != nil {
			return err
		}
		result.Decisions, result.Winner, result.Score = game.Decisions, game.Winner, game.Score
		result.Rules = table.RuleStats()
		if peerTrades {
			result.PeerOffers = &game.PeerOffers
		}
		return json.NewEncoder(out).Encode(result)
	}
	scanner := bufio.NewScanner(in)
	told := 0
	_, _ = fmt.Fprintf(out, "Seat %d starts.\n", table.View(0).First)
	for result.Decisions < limit && table.View(0).Won == 0 {
		seat := table.Awaiting(1)
		if seat == 0 {
			seat = table.View(0).P
		}
		if seat == 1 {
			err = prompt(table, scanner, out)
		} else {
			err = table.PlayScout(seat, true)
		}
		if err != nil {
			return fmt.Errorf("decision %d: %w", result.Decisions+1, err)
		}
		result.Decisions++
		// One decision can carry the game through several bots' rolls.
		events := table.RuleEvents()
		for _, event := range events[told:] {
			_, _ = fmt.Fprintf(out, "Turn %d · seat %d · %s · %s\n", event.Turn, event.Seat, event.Text, title(event.Rule))
		}
		told = len(events)
	}
	v := table.View(0)
	result.Winner, result.Score, result.Rules = v.Won, v.Score, v.Rules
	return json.NewEncoder(out).Encode(result)
}

// title turns a pack ID such as storm-ports into Storm Ports.
func title(id string) string {
	words := strings.FieldsFunc(id, func(r rune) bool { return r == '-' })
	for i, word := range words {
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}

func prompt(table *match.Table, scanner *bufio.Scanner, out io.Writer) error {
	v := table.View(1)
	_, _ = fmt.Fprintf(out, "Turn %d · seat 1 · goal %d · scores %v · hand totals %v · dice %v\n", v.Turn, v.Goal, v.Score[1:], v.HandTotals[1:], v.Dice)
	_, _ = fmt.Fprintf(out, "Wood stone brick iron grain wool %v · goods %v · cards %v\n", v.Hand, v.Goods, v.ProgressCards)
	_, _ = fmt.Fprintf(out, "Acting seat %d · phase %q · merchant %d (seat %d) · played %q · revealed %v\n", v.P, v.Phase, v.Merchant, v.MerchantSeat, v.ProgressPlayed, v.Revealed)
	for _, closed := range v.Market.Closed {
		_, _ = fmt.Fprintf(out, "Ports: %s · %s. The bank still trades four for one.\n", visible(closed[1]), title(closed[0]))
	}
	if v.Market.Open || v.Market.Offer != nil {
		market, _ := json.Marshal(v.Market)
		_, _ = fmt.Fprintf(out, "Market (trade JSON) %s\n", visible(string(market)))
	}
	for i, move := range v.Menu {
		_, _ = fmt.Fprintf(out, "%d %s\n", i, move)
	}
	for {
		_, _ = fmt.Fprint(out, "Choose a number, trade, board, scout or quit > ")
		if !scanner.Scan() {
			return errors.New("input ended before a choice")
		}
		input := strings.TrimSpace(scanner.Text())
		if raw, ok := strings.CutPrefix(input, "trade "); ok {
			var c match.Trade
			if len(raw) <= 1024 && jsonv2.Unmarshal([]byte(raw), &c, jsonv2.RejectUnknownMembers(true)) == nil && table.Trade(1, c) == nil {
				return nil
			}
			_, _ = fmt.Fprintln(out, "Trade unavailable.")
			continue
		}
		switch input {
		case "board":
			for i, terrain := range v.Terrain {
				_, _ = fmt.Fprintf(out, "Tile %d · resource %d · roll %d · sites %v\n", i, terrain[0], terrain[1], v.Tiles[i])
			}
			_, _ = fmt.Fprintf(out, "Robber %d · roads %v\n", v.Robber, v.Roads)
			for i, site := range v.Sites {
				_, _ = fmt.Fprintf(out, "%d %s\n", i, site)
			}
		case "scout":
			return table.PlayScout(1, true)
		case "quit":
			return errors.New("game abandoned")
		default:
			i, err := strconv.Atoi(input)
			if err == nil && i >= 0 && i < len(v.Menu) {
				return table.Step(i)
			}
			_, _ = fmt.Fprintln(out, "That choice is unavailable.")
		}
	}
}
