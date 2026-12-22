package main

import "strings"

type bookPosition struct {
	cells  [128]int8
	side   int8
	castle uint8
	ep     int
}

func (p *position) bookKey() bookPosition {
	return bookPosition{p.cells, p.side, p.castle, p.relevantEP()}
}

// The first line listed for each position is the preferred continuation.
var repertoire = []string{
	"e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 b7b5 a4b3 d7d6",
	"e2e4 e7e5 g1f3 b8c6 f1c4 f8c5 c2c3 g8f6 d2d3 d7d6",
	"e2e4 e7e5 g1f3 g8f6 f3e5 d7d6 e5f3 f6e4 d2d4 d6d5",
	"e2e4 e7e5 g1f3 b8c6 d2d4 e5d4 f3d4 g8f6 b1c3 f8b4",
	"e2e4 c7c5 g1f3 d7d6 d2d4 c5d4 f3d4 g8f6 b1c3 a7a6",
	"e2e4 c7c5 g1f3 b8c6 d2d4 c5d4 f3d4 g8f6 b1c3 e7e5",
	"e2e4 c7c5 g1f3 e7e6 d2d4 c5d4 f3d4 a7a6 b1c3 d8c7",
	"e2e4 e7e6 d2d4 d7d5 b1c3 g8f6 e4e5 f6d7 f2f4 c7c5",
	"e2e4 c7c6 d2d4 d7d5 b1c3 d5e4 c3e4 c8f5 e4g3 f5g6",
	"e2e4 d7d5 e4d5 d8d5 b1c3 d5a5 d2d4 g8f6 g1f3",
	"e2e4 d7d6 d2d4 g8f6 b1c3 g7g6 f2f4 f8g7 g1f3",
	"d2d4 d7d5 c2c4 e7e6 b1c3 g8f6 c1g5 f8e7 e2e3 e8g8",
	"d2d4 d7d5 c2c4 c7c6 g1f3 g8f6 b1c3 d5c4 a2a4 c8f5",
	"d2d4 g8f6 c2c4 e7e6 b1c3 f8b4 e2e3 e8g8 f1d3 d7d5",
	"d2d4 g8f6 c2c4 g7g6 b1c3 f8g7 e2e4 d7d6 g1f3 e8g8",
	"d2d4 g8f6 c2c4 c7c5 d4d5 e7e6 b1c3 e6d5 c4d5 d7d6",
	"d2d4 d7d5 c1f4 g8f6 e2e3 c7c5 c2c3 b8c6",
	"c2c4 e7e5 b1c3 g8f6 g2g3 d7d5 c4d5 f6d5 f1g2",
	"g1f3 d7d5 d2d4 g8f6 c2c4 e7e6 b1c3 f8e7",
	"f2f4 d7d5 g1f3 g8f6 e2e3 g7g6 b2b3",
}

func buildBook() map[bookPosition]move {
	book := make(map[bookPosition]move)
	for _, line := range repertoire {
		p, _ := parseFEN(startFEN)
		for _, notation := range strings.Fields(line) {
			m, ok := p.findMove(notation)
			if !ok {
				panic("illegal move in opening repertoire: " + notation + " in " + line)
			}
			key := p.bookKey()
			if _, exists := book[key]; !exists {
				book[key] = m
			}
			p = p.play(m)
		}
	}
	return book
}
