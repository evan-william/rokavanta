package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

func main() {
	runUCI(os.Stdin, os.Stdout)
}

func runUCI(input io.Reader, output io.Writer) {
	var outputLock sync.Mutex
	send := func(format string, args ...any) {
		outputLock.Lock()
		defer outputLock.Unlock()
		fmt.Fprintf(output, format+"\n", args...)
	}
	p, _ := parseFEN(startFEN)
	var history []position
	book := buildBook()
	useBook := false
	hashSize, threads, multiPV, moveOverhead := 16, 1, 1, 25
	var table *transpositionTable
	positionValid := true

	var stopSearch func()
	stop := func() {
		if stopSearch != nil {
			stopSearch()
			stopSearch = nil
		}
	}
	defer stop()

	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		args := strings.Fields(scanner.Text())
		if len(args) == 0 {
			continue
		}
		switch args[0] {
		case "uci":
			send("id name %s", engineName())
			send("id author Rokavanta contributors")
			send("option name Opening Book type check default false")
			send("option name Hash type spin default 16 min 1 max 256")
			send("option name Clear Hash type button")
			send("option name Threads type spin default 1 min 1 max 16")
			send("option name MultiPV type spin default 1 min 1 max 8")
			send("option name Move Overhead type spin default 25 min 0 max 1000")
			send("uciok")
		case "isready":
			send("readyok")
		case "setoption":
			name, value, hasValue := readOption(args[1:])
			if name == "clear hash" && !hasValue {
				table = nil
				continue
			}
			if !hasValue {
				continue
			}
			number, numberErr := strconv.Atoi(value)
			switch name {
			case "opening book":
				if enabled, err := strconv.ParseBool(value); err == nil {
					useBook = enabled
				}
			case "hash":
				if numberErr == nil && number >= 1 && number <= 256 && number != hashSize {
					hashSize, table = number, nil
				}
			case "threads":
				if numberErr == nil && number >= 1 && number <= 16 {
					threads = number
				}
			case "multipv":
				if numberErr == nil && number >= 1 && number <= 8 {
					multiPV = number
				}
			case "move overhead":
				if numberErr == nil && number >= 0 && number <= 1000 {
					moveOverhead = number
				}
			}
		case "ucinewgame":
			stop()
			p, _ = parseFEN(startFEN)
			history = nil
			positionValid = true
			table = nil
		case "position":
			stop()
			next, moves, err := readPosition(args[1:])
			positionValid = err == nil
			if err != nil {
				send("info string %s", err)
				continue
			}
			p, history = next, moves
		case "go":
			stop()
			if !positionValid {
				send("info string waiting for a valid position")
				send("bestmove 0000")
				continue
			}
			limits, err := readLimits(&p, args[1:], moveOverhead)
			if err != nil {
				send("info string %s", err)
				send("bestmove 0000")
				continue
			}
			if m, found := book[p.bookKey()]; useBook && found && limits.budget > 0 && !limits.infinite &&
				limits.rootMoves == nil && limits.nodes == 0 && limits.depth == maxPly-1 && multiPV == 1 {
				send("info depth 0 multipv 1 score cp %d nodes 0 time 0 pv %s", evaluate(&p), m)
				send("bestmove %s", m)
				continue
			}
			if table == nil {
				table = newTable(hashSize)
			}
			limits.table, limits.threads, limits.multiPV = table, threads, multiPV
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			stopSearch = func() {
				cancel()
				<-done
			}
			go func(root position, prior []position, finished chan struct{}) {
				defer close(finished)
				defer cancel()
				best := chooseMove(ctx, root, prior, limits, func(info searchInfo) {
					score := fmt.Sprintf("cp %d", info.score)
					if abs(info.score) >= mateScore-maxPly {
						plies := mateScore - abs(info.score)
						mate := (plies + 1) / 2
						if info.score < 0 {
							mate = -mate
						}
						score = fmt.Sprintf("mate %d", mate)
					}
					var line strings.Builder
					for _, m := range info.pv {
						fmt.Fprintf(&line, " %s", m)
					}
					elapsed := info.elapsed.Milliseconds()
					nps := info.nodes * 1000 / uint64(max(1, elapsed))
					send("info depth %d multipv %d score %s nodes %d nps %d time %d pv%s", info.depth, info.rank, score, info.nodes, nps, elapsed, line.String())
				})
				send("bestmove %s", best)
			}(p, history, done)
		case "stop":
			stop()
		case "quit":
			return
		}
	}
}

func readOption(args []string) (name, value string, hasValue bool) {
	if len(args) < 2 || args[0] != "name" {
		return "", "", false
	}
	for i, token := range args[1:] {
		if token == "value" {
			return strings.ToLower(strings.Join(args[1:i+1], " ")), strings.Join(args[i+2:], " "), true
		}
	}
	return strings.ToLower(strings.Join(args[1:], " ")), "", false
}

func readPosition(args []string) (position, []position, error) {
	if len(args) == 0 {
		return position{}, nil, fmt.Errorf("missing position")
	}
	fen := startFEN
	switch {
	case args[0] == "startpos":
		args = args[1:]
	case args[0] == "fen" && len(args) >= 7:
		fen = strings.Join(args[1:7], " ")
		args = args[7:]
	default:
		return position{}, nil, fmt.Errorf("expected startpos or a six-field FEN")
	}
	p, err := parseFEN(fen)
	if err != nil || len(args) == 0 {
		return p, nil, err
	}
	if args[0] != "moves" {
		return p, nil, fmt.Errorf("expected moves after position")
	}
	history := make([]position, 0, len(args)-1)
	for _, notation := range args[1:] {
		m, ok := p.findMove(notation)
		if !ok {
			return p, nil, fmt.Errorf("illegal move %s", notation)
		}
		history = append(history, p)
		p = p.play(m)
	}
	return p, history, nil
}

func goKeyword(s string) bool {
	switch s {
	case "searchmoves", "infinite", "wtime", "btime", "winc", "binc", "movestogo", "movetime", "depth", "nodes", "mate":
		return true
	default:
		return false
	}
}

func readLimits(p *position, args []string, moveOverhead int) (searchLimits, error) {
	limits := searchLimits{depth: maxPly - 1}
	values := make(map[string]uint64)
	for i := 0; i < len(args); i++ {
		key := args[i]
		switch key {
		case "infinite":
			limits.infinite = true
		case "searchmoves":
			limits.rootMoves = make([]move, 0)
			for i+1 < len(args) && !goKeyword(args[i+1]) {
				i++
				m, ok := p.findMove(args[i])
				if !ok {
					return limits, fmt.Errorf("illegal search move %s", args[i])
				}
				duplicate := false
				for _, previous := range limits.rootMoves {
					duplicate = duplicate || previous == m
				}
				if !duplicate {
					limits.rootMoves = append(limits.rootMoves, m)
				}
			}
		default:
			if !goKeyword(key) {
				continue
			}
			if i+1 >= len(args) {
				return limits, fmt.Errorf("missing value for %s", key)
			}
			value, err := strconv.ParseUint(args[i+1], 10, 64)
			if err != nil {
				return limits, fmt.Errorf("invalid value for %s", key)
			}
			values[key] = value
			i++
		}
	}
	if depth := values["depth"]; depth > 0 {
		limits.depth = int(min(depth, uint64(limits.depth)))
	}
	if mate := values["mate"]; mate > 0 {
		limits.depth = min(limits.depth, int(2*min(mate, maxPly)))
		limits.mate = true
	}
	limits.nodes = values["nodes"]
	if limits.infinite {
		return limits, nil
	}
	const maxClock = uint64(24 * time.Hour / time.Millisecond)
	if fixed, ok := values["movetime"]; ok {
		limits.budget = time.Duration(max(1, min(fixed, maxClock))) * time.Millisecond
		limits.timedPlay = limits.nodes == 0 && !limits.mate
		return limits, nil
	}
	clockKey, incrementKey := "wtime", "winc"
	if p.side == -1 {
		clockKey, incrementKey = "btime", "binc"
	}
	if remaining, ok := values[clockKey]; ok {
		remaining = min(remaining, maxClock)
		increment := min(values[incrementKey], maxClock)
		moves := values["movestogo"]
		if moves == 0 {
			moves = 28
		}
		reserve := min(uint64(moveOverhead), remaining/4)
		usable := max(1, remaining-reserve)
		budget := min(usable, max(1, usable/moves+increment*3/4))
		limits.budget = time.Duration(budget) * time.Millisecond
		limits.timedPlay = limits.nodes == 0 && !limits.mate
	} else if values["depth"] == 0 && values["mate"] == 0 && limits.nodes == 0 {
		limits.budget = time.Second
	}
	return limits, nil
}
