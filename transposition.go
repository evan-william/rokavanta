package main

import "sync"

// Fixed Zobrist keys for incremental positions. The clock is mixed separately
// because equal boards can have different distances to the fifty-move draw.
var pieceKeys, castleKeys, epKeys, turnKey = makePositionKeys()

func makePositionKeys() ([13][128]uint64, [16]uint64, [129]uint64, uint64) {
	state := uint64(0xe90b05324c91ed09)
	next := func() uint64 {
		state += 0x9e3779b97f4a7c15
		x := state
		x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
		x = (x ^ (x >> 27)) * 0x94d049bb133111eb
		return x ^ (x >> 31)
	}
	var pieces [13][128]uint64
	var castle [16]uint64
	var ep [129]uint64
	for kind := range pieces {
		for square := range pieces[kind] {
			pieces[kind][square] = next()
		}
	}
	for i := range castle {
		castle[i] = next()
	}
	for i := range ep {
		ep[i] = next()
	}
	return pieces, castle, ep, next()
}

const (
	boundExact uint8 = iota + 1
	boundLower
	boundUpper
)

type tableEntry struct {
	key      uint64
	moveCode uint32
	score    int16
	depth    uint8
	bound    uint8
}

func encodeMove(m move) uint32 {
	return uint32(m.from | m.to<<7 | int(m.promote)<<14)
}

func (entry tableEntry) bestMove() move {
	return move{int(entry.moveCode & 127), int(entry.moveCode >> 7 & 127), int8(entry.moveCode >> 14)}
}

func (entry tableEntry) value(ply int) int {
	score := int(entry.score)
	if score >= mateScore-maxPly {
		return score - ply
	}
	if score <= -mateScore+maxPly {
		return score + ply
	}
	return score
}

type transpositionTable struct {
	entries []tableEntry
	locks   [256]sync.Mutex
}

func newTable(megabytes int) *transpositionTable {
	count := 1
	for count*2 <= megabytes*(1024*1024/16) {
		count *= 2
	}
	return &transpositionTable{entries: make([]tableEntry, count)}
}

func (t *transpositionTable) probe(key uint64) tableEntry {
	index := key & uint64(len(t.entries)-1)
	lock := &t.locks[index&255]
	lock.Lock()
	entry := t.entries[index]
	lock.Unlock()
	if entry.key != key {
		return tableEntry{}
	}
	return entry
}

func (t *transpositionTable) store(key uint64, depth, ply, score int, bound uint8, best move) {
	if score >= mateScore-maxPly {
		score += ply
	} else if score <= -mateScore+maxPly {
		score -= ply
	}
	index := key & uint64(len(t.entries)-1)
	lock := &t.locks[index&255]
	lock.Lock()
	old := t.entries[index]
	if old.key != key || old.depth <= uint8(depth) || bound == boundExact {
		t.entries[index] = tableEntry{key, encodeMove(best), int16(score), uint8(depth), bound}
	}
	lock.Unlock()
}
