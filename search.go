package main

import (
	"context"
	"math/bits"
	"sync"
	"sync/atomic"
	"time"
)

const (
	mateScore = 30000
	maxPly    = 96
)

var pieceValue = [...]int{0, 100, 320, 335, 510, 970, 0}

type searchLimits struct {
	depth     int
	nodes     uint64
	budget    time.Duration
	rootMoves []move
	infinite  bool
	timedPlay bool
	mate      bool
	threads   int
	multiPV   int
	table     *transpositionTable
}

type searcher struct {
	ctx         context.Context
	limits      searchLimits
	nodes       *atomic.Uint64
	stopped     bool
	positions   []position
	pv          [maxPly][maxPly]move
	pvEnd       [maxPly]int
	killers     [maxPly][2]move
	history     [2][128][128]int
	repetitions uint64
	onTick      func()
}

type searchInfo struct {
	depth, score int
	nodes        uint64
	elapsed      time.Duration
	pv           []move
	rank         int
}

func evaluate(p *position) int {
	phase, middle, ending := 0, 0, 0
	var pawns [2][8]int
	var pawnRanks [2][8]uint8
	var rooks [2][8]int
	var attackingMaterial [2]int
	var bishops [2]int
	var knightSquares [2][16]int
	var knightCount [2]int
	for square, piece := range p.cells {
		if piece == 0 {
			continue
		}
		side := 1
		rank := square / 16
		if piece < 0 {
			side = -1
			rank = 7 - rank
		}
		file := square % 16
		color := (1 - side) / 2
		center := 14 - abs(2*file-7) - abs(2*rank-7)
		kind := abs(piece)
		mg, eg := pieceValue[kind], pieceValue[kind]
		switch kind {
		case pawn:
			mg += 3*rank + 2*center
			eg += 2 * rank * rank
			pawns[color][file]++
			pawnRanks[color][file] |= 1 << (square / 16)
		case knight:
			phase++
			attackingMaterial[color]++
			mg += 5*center - 24
			eg += 3*center - 18
			if knightVariation && knightCount[color] < len(knightSquares[color]) {
				knightSquares[color][knightCount[color]] = square
				knightCount[color]++
			}
		case bishop:
			phase++
			attackingMaterial[color]++
			mg += 3 * center
			eg += 2 * center
			bishops[(1-side)/2]++
		case rook:
			phase += 2
			attackingMaterial[color] += 2
			rooks[color][file]++
			if rank == 6 {
				mg += 18
				eg += 24
			}
		case queen:
			phase += 4
			attackingMaterial[color] += 4
			mg += center - 3*max(0, rank-2)
			eg += 2 * center
		case king:
			mg -= center*4 + rank*9
			if rank == 0 && (file == 6 || file == 2) {
				mg += 26
			}
			eg += center * 5
		}
		middle += side * mg
		ending += side * eg
	}
	for color, files := range pawns {
		side := 1 - 2*color
		shelter := kingShelter(p.kings[color], color, &pawnRanks, &rooks)
		middle += side * shelter * min(attackingMaterial[1-color], 10) / 10
		if bishops[color] >= 2 {
			middle += side * 23
			ending += side * 34
		}
		for file, count := range files {
			if rooks[color][file] > 0 && count == 0 {
				bonus := 13
				if pawns[1-color][file] == 0 {
					bonus += 11
				}
				middle += side * bonus * rooks[color][file]
			}
			if count == 0 {
				continue
			}
			middle -= side * 13 * (count - 1)
			ending -= side * 19 * (count - 1)
			if (file == 0 || files[file-1] == 0) && (file == 7 || files[file+1] == 0) {
				middle -= side * count * 11
				ending -= side * count * 9
			}
			if count == 1 {
				opposing := pawnRanks[1-color][file]
				if file > 0 {
					opposing |= pawnRanks[1-color][file-1]
				}
				if file < 7 {
					opposing |= pawnRanks[1-color][file+1]
				}
				rank := bits.TrailingZeros8(pawnRanks[color][file])
				ahead := uint8(0xff << (rank + 1))
				if side < 0 {
					ahead = uint8((1 << rank) - 1)
					rank = 7 - rank
				}
				if opposing&ahead == 0 {
					middle += side * (4 + rank*rank/2)
					ending += side * (8 + rank*rank*2)
				}
			}
		}
	}
	phase = min(phase, 24)
	score := (middle*phase + ending*(24-phase)) / 24
	if knightVariation {
		for color, squares := range knightSquares {
			side := int8(1 - 2*color)
			bonus := 0
			for _, square := range squares[:knightCount[color]] {
				bonus += knightActivity(p, square, side, &pawnRanks)
			}
			// Hold on to the original knights while the board is still crowded.
			// Fade the extra material preference as the game enters the ending.
			keep := knightCount[color] * phase * 22 / 24
			score += int(side) * (keep + min(60, bonus))
		}
	}
	return int(p.side)*score + 9
}

func kingShelter(square, color int, pawns *[2][8]uint8, rooks *[2][8]int) int {
	kingFile, kingRank := square%16, square/16
	if color == 1 {
		kingRank = 7 - kingRank
	}
	value := 0
	for file := max(0, kingFile-1); file <= min(7, kingFile+1); file++ {
		friendly, enemy := pawns[color][file], pawns[1-color][file]
		if color == 1 {
			friendly, enemy = bits.Reverse8(friendly), bits.Reverse8(enemy)
		}
		ahead := uint8(0xff << (kingRank + 1))
		friendly, enemy = friendly&ahead, enemy&ahead
		distance := bits.TrailingZeros8(friendly) - kingRank
		var cover int
		switch {
		case distance == 1:
			cover = 16
		case distance == 2:
			cover = 8
		case distance == 3 && friendly != 0:
			cover = -12
		case friendly != 0:
			cover = -23
		default:
			cover = -34
			if enemy == 0 {
				cover -= 9 + 9*rooks[1-color][file]
			}
		}
		if enemy != 0 {
			approach := bits.TrailingZeros8(enemy) - kingRank
			if approach <= 3 {
				storm := (4 - approach) * 10
				if friendly != 0 && distance <= approach {
					storm /= 2
				}
				cover -= storm
			}
		}
		if file == kingFile {
			cover += cover / 3
		}
		value += cover
	}
	return value
}

func (s *searcher) draw(p *position) bool {
	if p.halfmove >= 100 || p.insufficientMaterial() {
		return true
	}
	matches := 0
	for distance := 4; distance <= p.halfmove && distance <= len(s.positions); distance += 2 {
		old := &s.positions[len(s.positions)-distance]
		if old.castle == p.castle && old.cells == p.cells && old.relevantEP() == p.relevantEP() {
			matches++
			if matches == 2 {
				return true
			}
		}
	}
	return false
}

func captureValue(p *position, m move) int {
	if abs(p.cells[m.from]) == pawn && m.to == p.ep {
		return pieceValue[pawn]
	}
	return pieceValue[abs(p.cells[m.to])]
}

func (s *searcher) order(p *position, moves []move, prior move, ply int) {
	var buffer [256]int
	scores := buffer[:]
	if len(moves) > len(scores) {
		scores = make([]int, len(moves))
	}
	for i, m := range moves {
		captured := captureValue(p, m)
		switch {
		case m == prior:
			scores[i] = 30000
		case m.promote != 0:
			scores[i] = 20000 + pieceValue[m.promote] + captured
		case captured != 0:
			scores[i] = 10000 + captured*8 - pieceValue[abs(p.cells[m.from])]
		case m == s.killers[ply][0]:
			scores[i] = 4002
		case m == s.killers[ply][1]:
			scores[i] = 4001
		default:
			scores[i] = s.history[colorIndex(p.side)][m.from][m.to]
		}
	}
	for i := 1; i < len(moves); i++ {
		m, score := moves[i], scores[i]
		j := i
		for j > 0 && score > scores[j-1] {
			moves[j], scores[j] = moves[j-1], scores[j-1]
			j--
		}
		moves[j], scores[j] = m, score
	}
}

func (s *searcher) visit() bool {
	if s.stopped || s.ctx.Err() != nil {
		s.stopped = true
		return false
	}
	if s.limits.nodes == 0 {
		count := s.nodes.Add(1)
		if s.onTick != nil && count&4095 == 0 {
			s.onTick()
		}
		return true
	}
	for count := s.nodes.Load(); count < s.limits.nodes; count = s.nodes.Load() {
		if s.nodes.CompareAndSwap(count, count+1) {
			if s.onTick != nil && (count+1)&4095 == 0 {
				s.onTick()
			}
			return true
		}
	}
	s.stopped = true
	return false
}

func (s *searcher) negamax(p position, depth, ply, alpha, beta int, root []move, previous move) int {
	if !s.visit() {
		return 0
	}
	s.pvEnd[ply] = ply
	repetitions := s.repetitions
	drawing := ply > 0 && s.draw(&p)
	if drawing && p.halfmove < 100 && !p.insufficientMaterial() {
		s.repetitions++
	}
	alphaStart := alpha
	pvNode := beta-alpha > 1
	key := p.key ^ (uint64(p.halfmove) * 0x9e3779b97f4a7c15)
	if ply > 0 && depth > 0 && !drawing && s.limits.table != nil {
		entry := s.limits.table.probe(key)
		if entry.bound != 0 {
			previous = entry.bestMove()
			if !pvNode && int(entry.depth) >= depth {
				score := entry.value(ply)
				if entry.bound == boundExact || entry.bound == boundLower && score >= beta ||
					entry.bound == boundUpper && score <= alpha {
					return score
				}
			}
		}
	}
	var buffer [256]move
	moves := root
	if ply != 0 {
		moves = p.pseudoMoves(buffer[:0])
	}
	checked := p.inCheck(p.side)
	best := -mateScore
	tacticalOnly := depth <= 0 && !checked
	if tacticalOnly {
		best = evaluate(&p)
		alpha = max(alpha, best)
	}
	if drawing || ply == maxPly-1 || tacticalOnly && (best >= beta || depth <= -8) {
		for _, m := range moves {
			next := p.play(m)
			if !next.inCheck(p.side) {
				if drawing {
					return 0
				}
				if tacticalOnly {
					return best
				}
				return evaluate(&p)
			}
		}
		if checked {
			return -mateScore + ply
		}
		return 0
	}
	s.order(&p, moves, previous, ply)
	s.positions = append(s.positions, p)
	bestMove := move{}
	legalFound, searched := false, 0
	for _, m := range moves {
		quiet := m.promote == 0 && captureValue(&p, m) == 0
		if tacticalOnly && quiet && legalFound {
			continue
		}
		child := p.play(m)
		if ply != 0 && child.inCheck(p.side) {
			continue
		}
		legalFound = true
		if tacticalOnly && quiet {
			continue
		}
		index := searched
		searched++
		var score int
		if depth <= 0 || index == 0 {
			score = -s.negamax(child, depth-1, ply+1, -beta, -alpha, nil, move{})
		} else {
			reduction := 0
			if depth >= 3 && ply > 0 && index >= 3 && quiet && !checked &&
				m != s.killers[ply][0] && !child.inCheck(child.side) &&
				!(knightVariation && p.cells[m.from] == p.side*knight && knightFork(&child, m.to, p.side)) {
				reduction = 1
				if !pvNode && depth >= 5 && index >= 8 {
					reduction++
				}
			}
			score = -s.negamax(child, depth-1-reduction, ply+1, -alpha-1, -alpha, nil, move{})
			if !s.stopped && reduction > 0 && score > alpha {
				score = -s.negamax(child, depth-1, ply+1, -alpha-1, -alpha, nil, move{})
			}
			if !s.stopped && score > alpha && score < beta {
				score = -s.negamax(child, depth-1, ply+1, -beta, -alpha, nil, move{})
			}
		}
		if s.stopped {
			break
		}
		if score > best {
			best, bestMove = score, m
		}
		if score > alpha {
			alpha = score
			s.pv[ply][ply] = m
			s.pvEnd[ply] = s.pvEnd[ply+1]
			copy(s.pv[ply][ply+1:s.pvEnd[ply]], s.pv[ply+1][ply+1:s.pvEnd[ply]])
		}
		if alpha >= beta {
			if depth > 0 && quiet {
				if m != s.killers[ply][0] {
					s.killers[ply][1] = s.killers[ply][0]
					s.killers[ply][0] = m
				}
				credit := &s.history[colorIndex(p.side)][m.from][m.to]
				*credit = min(4000, *credit+depth*depth)
			}
			break
		}
	}
	s.positions = s.positions[:len(s.positions)-1]
	if !legalFound {
		if checked {
			return -mateScore + ply
		}
		return 0
	}
	if ply > 0 && depth > 0 && !s.stopped && s.repetitions == repetitions && s.limits.table != nil {
		bound := boundExact
		if best >= beta {
			bound = boundLower
		} else if best <= alphaStart {
			bound = boundUpper
		}
		s.limits.table.store(key, depth, ply, best, bound, bestMove)
	}
	return best
}

func newSearcher(ctx context.Context, limits searchLimits, history []position, nodes *atomic.Uint64) *searcher {
	s := &searcher{ctx: ctx, limits: limits, nodes: nodes}
	s.positions = make([]position, 0, len(history)+maxPly)
	s.positions = append(s.positions, history...)
	return s
}

func chooseMove(ctx context.Context, p position, history []position, limits searchLimits, report func(searchInfo)) move {
	started := time.Now()
	if limits.budget > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, started.Add(limits.budget))
		defer cancel()
	}
	var buffer [256]move
	root := p.legalMoves(buffer[:0])
	if limits.rootMoves != nil {
		root = append(root[:0], limits.rootMoves...)
	}
	if len(root) == 0 {
		if limits.infinite {
			<-ctx.Done()
		}
		return move{}
	}
	workerContext, stopWorkers := context.WithCancel(ctx)
	var workers sync.WaitGroup
	var nodes atomic.Uint64
	if limits.table != nil {
		for i := 1; i < limits.threads; i++ {
			workers.Add(1)
			helperRoot := append([]move(nil), root...)
			go func(worker int, moves []move) {
				defer workers.Done()
				helper := newSearcher(workerContext, limits, history, &nodes)
				prior := moves[worker%len(moves)]
				for depth := 1 + worker%3; depth <= limits.depth; depth++ {
					helper.negamax(p, depth, 0, -mateScore, mateScore, moves, prior)
					if helper.stopped {
						return
					}
					if helper.pvEnd[0] > 0 {
						prior = helper.pv[0][0]
					}
				}
			}(i, helperRoot)
		}
	}
	s := newSearcher(ctx, limits, history, &nodes)
	best := root[0]
	searchBest := best
	completedDepth := false
	width := min(max(1, limits.multiPV), 8, len(root))
	var candidates [256]move
	var lines [8]searchInfo
	var variations [8][maxPly]move
	var published [8]searchInfo
	var publishedPV [8][maxPly]move
	lastUpdate := started
	var publishedNodes uint64
	publish := func() {
		lastUpdate = time.Now()
		publishedNodes = nodes.Load()
		elapsed := lastUpdate.Sub(started)
		for _, line := range published[:width] {
			line.nodes, line.elapsed = publishedNodes, elapsed
			report(line)
		}
	}
	s.onTick = func() {
		if completedDepth && time.Since(lastUpdate) >= time.Second {
			publish()
		}
	}
	for depth := 1; depth <= limits.depth; depth++ {
		remaining := append(candidates[:0], root...)
		for index := 0; index < width; index++ {
			preferred := move{}
			if index == 0 {
				preferred = searchBest
			}
			score := s.negamax(p, depth, 0, -mateScore, mateScore, remaining, preferred)
			if s.stopped {
				break
			}
			line := variations[index][:s.pvEnd[0]]
			copy(line, s.pv[0][:s.pvEnd[0]])
			lines[index] = searchInfo{depth: depth, score: score, pv: line, rank: index + 1}
			for j, m := range remaining {
				if m == line[0] {
					remaining = append(remaining[:j], remaining[j+1:]...)
					break
				}
			}
		}
		if s.stopped {
			break
		}
		searchBest = lines[0].pv[0]
		priorBest := best
		best = searchBest
		if knightVariation && limits.timedPlay && width == 1 && depth >= 4 {
			primary := lines[0]
			if candidate, ok := knightUnderpromotion(&p, best, primary.score, root); ok {
				// The alternative must retain a decisive advantage at this depth.
				floor := max(900, primary.score-750)
				score := s.negamax(p, depth, 0, floor-1, mateScore, []move{candidate}, candidate)
				if !s.stopped && score >= floor {
					best = candidate
					line := variations[0][:s.pvEnd[0]]
					copy(line, s.pv[0][:s.pvEnd[0]])
					lines[0] = searchInfo{depth: depth, score: score, pv: line, rank: 1}
				} else if s.stopped && priorBest == candidate {
					best = priorBest
					break
				}
			}
		}
		completedDepth = true
		for index, line := range lines[:width] {
			pv := publishedPV[index][:len(line.pv)]
			copy(pv, line.pv)
			line.pv = pv
			published[index] = line
		}
		publish()
		if s.stopped {
			break
		}
		if limits.mate && abs(lines[0].score) >= mateScore-maxPly {
			break
		}
	}
	if limits.infinite && !s.stopped {
		<-ctx.Done()
	}
	stopWorkers()
	workers.Wait()
	if !completedDepth {
		count, elapsed := nodes.Load(), time.Since(started)
		for index, m := range root[:width] {
			report(searchInfo{0, evaluate(&p), count, elapsed, []move{m}, index + 1})
		}
	} else if publishedNodes != nodes.Load() {
		publish()
	}
	return best
}
