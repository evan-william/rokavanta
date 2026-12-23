package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func perft(p position, depth int) uint64 {
	if depth == 0 {
		return 1
	}
	var buffer [256]move
	moves := p.legalMoves(buffer[:0])
	if depth == 1 {
		return uint64(len(moves))
	}
	var nodes uint64
	for _, m := range moves {
		nodes += perft(p.play(m), depth-1)
	}
	return nodes
}

func TestLegalMoveCounts(t *testing.T) {
	// https://www.chessprogramming.org/Perft_Results
	cases := []struct {
		name, fen string
		depth     int
		want      uint64
	}{
		{"start", startFEN, 4, 197281},
		{"kiwipete", "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", 4, 4085603},
		{"en passant", "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", 4, 43238},
		{"promotions and castling", "r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", 4, 422333},
		{"promotion tactics", "rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8", 4, 2103487},
		{"checks and pins", "r4rk1/1pp1qppp/p1np1n2/2b1p1B1/2B1P1b1/P1NP1N2/1PP1QPPP/R4RK1 w - - 0 10", 4, 3894594},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := parseFEN(tc.fen)
			if err != nil {
				t.Fatal(err)
			}
			if got := perft(p, tc.depth); got != tc.want {
				t.Errorf("perft(%d) = %d, want %d", tc.depth, got, tc.want)
			}
		})
	}
}

func TestMateInOne(t *testing.T) {
	p, err := parseFEN("7k/5Q2/6K1/8/8/8/8/8 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	score := 0
	best := chooseMove(context.Background(), p, nil, searchLimits{depth: 3}, func(info searchInfo) {
		score = info.score
	})
	next := p.play(best)
	if score != mateScore-1 || !next.inCheck(next.side) || len(next.legalMoves(nil)) != 0 {
		t.Fatalf("expected mate in one, got move %s and score %d", best, score)
	}
}

func TestIncrementalPositionKey(t *testing.T) {
	for _, scenario := range []string{
		"startpos moves e2e4 a7a6 e4e5 d7d5 e5d6",
		"fen 4k3/6P1/8/8/8/8/8/4K3 w - - 0 1 moves g7g8n",
		"fen r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1 moves e1g1 e8c8",
		"fen r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1 moves h1h8",
	} {
		final, history, err := readPosition(strings.Fields(scenario))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range append(history, final) {
			if p.key != p.rebuildKey() {
				t.Fatalf("incremental key mismatch in %s", scenario)
			}
		}
	}
}

func TestKingShelter(t *testing.T) {
	var pawns [2][8]uint8
	var rooks [2][8]int
	pawns[1][5], pawns[1][6], pawns[1][7] = 1<<6, 1<<6, 1<<5
	kingSquare := parseSquare("g8")
	sheltered := kingShelter(kingSquare, 1, &pawns, &rooks)
	pawns[1][6] = 1 << 4
	loosened := kingShelter(kingSquare, 1, &pawns, &rooks)
	if loosened >= sheltered {
		t.Fatalf("pushing the g-pawn improved its own king shelter: %d → %d", sheltered, loosened)
	}
	pawns[1][7] = 0
	withoutRook := kingShelter(kingSquare, 1, &pawns, &rooks)
	rooks[0][7] = 1
	if withRook := kingShelter(kingSquare, 1, &pawns, &rooks); withRook >= withoutRook {
		t.Fatalf("opposing rook on open h-file did not weaken king shelter: %d → %d", withoutRook, withRook)
	}
}

func TestKnightVariationRewardsSafeOutpostsAndForks(t *testing.T) {
	square := parseSquare("d5")
	var ranks [2][8]uint8
	ranks[0][2] = 1 << 3
	outpost, err := parseFEN("4k3/8/8/3N4/2P5/8/8/4K3 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	fork, err := parseFEN("4k3/2r5/5q2/3N4/2P5/8/8/4K3 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	base := knightActivity(&outpost, square, 1, &ranks)
	if bonus := knightActivity(&fork, square, 1, &ranks); base <= 4 || bonus <= base {
		t.Fatalf("expected a safe fork to improve the outpost bonus: outpost %d, fork %d", base, bonus)
	}
	fork.replace(parseSquare("e6"), -pawn)
	ranks[1][4] = 1 << 5
	if bonus := knightActivity(&fork, square, 1, &ranks); bonus != 0 {
		t.Fatalf("a pawn can take the forking knight, got a bonus of %d", bonus)
	}
}

func TestKnightArmyKeepsDecisiveAdvantage(t *testing.T) {
	previous := knightVariation
	knightVariation = true
	t.Cleanup(func() { knightVariation = previous })
	cases := []struct {
		name, fen string
		timed     bool
		want      int8
	}{
		{"crushing lead", "5b1r/P3k1pp/8/8/5N2/2NQ4/1K6/6R1 w - - 0 1", true, knight},
		{"smaller lead", "5b1r/P3k3/8/8/8/8/1K6/6R1 w - - 0 1", true, queen},
		{"analysis without a clock", "5b1r/P3k1pp/8/8/5N2/2NQ4/1K6/6R1 w - - 0 1", false, queen},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := parseFEN(tc.fen)
			if err != nil {
				t.Fatal(err)
			}
			queenMove, queenOK := p.findMove("a7a8q")
			knightMove, knightOK := p.findMove("a7a8n")
			if !queenOK || !knightOK {
				t.Fatal("expected both promotions to be legal")
			}
			limits := searchLimits{depth: 4, timedPlay: tc.timed, rootMoves: []move{queenMove, knightMove}}
			lastPV := move{}
			best := chooseMove(context.Background(), p, nil, limits, func(info searchInfo) {
				if len(info.pv) > 0 {
					lastPV = info.pv[0]
				}
			})
			if best.promote != tc.want || best != lastPV {
				t.Fatalf("got %s and PV %s, want promotion to %c", best, lastPV, " pnbrqk"[tc.want])
			}
		})
	}
}

func TestRepetition(t *testing.T) {
	p, history, err := readPosition(strings.Fields("startpos moves g1f3 g8f6 f3g1 f6g8 g1f3 g8f6 f3g1 f6g8"))
	if err != nil {
		t.Fatal(err)
	}
	s := searcher{positions: history}
	if !s.draw(&p) {
		t.Fatal("third occurrence must be evaluated as a draw")
	}
	s.positions = history[4:]
	if s.draw(&p) {
		t.Fatal("second occurrence is not a drawn position")
	}
}

func TestOpeningTransposition(t *testing.T) {
	book := buildBook()
	for _, moves := range []string{"e2e4 c7c5 g1f3 d7d6", "g1f3 d7d6 e2e4 c7c5"} {
		p, _, err := readPosition(strings.Fields("startpos moves " + moves))
		if err != nil {
			t.Fatal(err)
		}
		if m := book[p.bookKey()]; m.String() != "d2d4" {
			t.Errorf("after %s got %s, want d2d4", moves, m)
		}
	}
}

func TestUCISession(t *testing.T) {
	input, commands := io.Pipe()
	output, engine := io.Pipe()
	defer commands.Close()
	defer output.Close()
	go func() {
		defer engine.Close()
		runUCI(input, engine)
	}()
	lines := make(chan string)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(output)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	send := func(s string) {
		t.Helper()
		if _, err := fmt.Fprintln(commands, s); err != nil {
			t.Fatal(err)
		}
	}
	waitFor := func(prefix string) string {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					t.Fatalf("engine closed before %s", prefix)
				}
				if strings.HasPrefix(line, prefix) {
					return line
				}
			case <-deadline:
				t.Fatalf("timed out waiting for %s", prefix)
			}
		}
	}
	send("uci")
	waitFor("uciok")
	send("position startpos moves e2e4")
	send("go depth 3 searchmoves c7c5")
	if line := waitFor("bestmove "); line != "bestmove c7c5" {
		t.Fatal(line)
	}
	send("go infinite")
	waitFor("info depth 1 ")
	send("isready")
	waitFor("readyok")
	send("stop")
	line := waitFor("bestmove ")
	p, _, _ := readPosition(strings.Fields("startpos moves e2e4"))
	if _, ok := p.findMove(strings.TrimPrefix(line, "bestmove ")); !ok {
		t.Fatal(line)
	}
	// Replay the reported game, including the transition from book to search.
	const ruyLopez = "position startpos moves e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1h1 f8e7 f1e1 b7b5 a4b3"
	send("setoption name Opening Book value true")
	send(ruyLopez)
	send("go movetime 40")
	if line := waitFor("info depth 0 "); !strings.HasSuffix(line, " pv d7d6") {
		t.Fatal(line)
	}
	if line := waitFor("bestmove "); line != "bestmove d7d6" {
		t.Fatal(line)
	}
	send(ruyLopez + " d7d6 c2c3")
	send("go depth 20 movetime 40 searchmoves e8h8")
	if line := waitFor("bestmove "); line != "bestmove e8g8" {
		t.Fatal(line)
	}
	send("position startpos moves e1h1")
	waitFor("info string illegal move")
	send("go movetime 40")
	if line := waitFor("bestmove "); line != "bestmove 0000" {
		t.Fatal(line)
	}
	send("position startpos")
	send("go nodes 1 searchmoves e2e4")
	if line := waitFor("info depth 0 "); !strings.HasSuffix(line, " pv e2e4") {
		t.Fatal(line)
	}
	if line := waitFor("bestmove "); line != "bestmove e2e4" {
		t.Fatal(line)
	}
	send("setoption name Hash value 4")
	send("setoption name Threads value 2")
	send("setoption name MultiPV value 3")
	send("setoption name Clear Hash")
	send("go depth 4")
	start, _ := parseFEN(startFEN)
	seen := make(map[string]bool)
	for rank := 1; rank <= 3; rank++ {
		line := waitFor(fmt.Sprintf("info depth 4 multipv %d ", rank))
		_, pv, _ := strings.Cut(line, " pv ")
		sequence := strings.Fields(pv)
		if len(sequence) == 0 || seen[sequence[0]] {
			t.Fatalf("missing or duplicate variation: %s", line)
		}
		seen[sequence[0]] = true
		position := start
		for _, step := range sequence {
			m, ok := position.findMove(step)
			if !ok {
				t.Fatalf("illegal line: %s", line)
			}
			position = position.play(m)
		}
	}
	if line := waitFor("bestmove "); !seen[strings.TrimPrefix(line, "bestmove ")] {
		t.Fatal(line)
	}
	send("setoption name MultiPV value 1")
	send("go nodes 12345")
	waitFor("info depth ")
	for {
		line := waitFor("")
		if strings.HasPrefix(line, "bestmove ") {
			t.Fatalf("missing final node count: %s", line)
		}
		if strings.Contains(line, " nodes 12345 ") {
			break
		}
	}
	waitFor("bestmove ")
	send("ucinewgame")
	send("position fen 7k/6Q1/6K1/8/8/8/8/8 b - - 0 1")
	send("go movetime 100")
	if line := waitFor("bestmove "); line != "bestmove 0000" {
		t.Fatal(line)
	}
	send("quit")
}
