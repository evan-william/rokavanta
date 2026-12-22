package main

import (
	"fmt"
	"strconv"
	"strings"
)

const startFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

const (
	pawn int8 = iota + 1
	knight
	bishop
	rook
	queen
	king
)

const (
	whiteKingSide uint8 = 1 << iota
	whiteQueenSide
	blackKingSide
	blackQueenSide
)

// The 0x88 board has eight unused cells after each rank. One mask tests bounds.
type position struct {
	cells    [128]int8
	key      uint64
	side     int8
	castle   uint8
	ep       int
	halfmove int
	kings    [2]int
}

type move struct {
	from, to int
	promote  int8
}

var knightSteps = [...]int{-33, -31, -18, -14, 14, 18, 31, 33}
var diagonalSteps = [...]int{-17, -15, 15, 17}
var straightSteps = [...]int{-16, -1, 1, 16}
var kingSteps = [...]int{-17, -16, -15, -1, 1, 15, 16, 17}

func onBoard(square int) bool { return square&0x88 == 0 }

func colorIndex(side int8) int { return int((1 - side) / 2) }

func abs[T ~int | ~int8](v T) T {
	if v < 0 {
		return -v
	}
	return v
}

func parseSquare(s string) int {
	if len(s) != 2 || s[0] < 'a' || s[0] > 'h' || s[1] < '1' || s[1] > '8' {
		return -1
	}
	return int(s[1]-'1')*16 + int(s[0]-'a')
}

func squareName(s int) string {
	return string([]byte{'a' + byte(s&7), '1' + byte(s>>4)})
}

func (m move) String() string {
	if m == (move{}) {
		return "0000"
	}
	s := squareName(m.from) + squareName(m.to)
	if m.promote != 0 {
		s += string(" pnbrqk"[m.promote])
	}
	return s
}

func parseFEN(fen string) (position, error) {
	p := position{side: 1, ep: -1, kings: [2]int{-1, -1}}
	fields := strings.Fields(fen)
	if len(fields) != 6 {
		return p, fmt.Errorf("FEN requires six fields")
	}
	ranks := strings.Split(fields[0], "/")
	if len(ranks) != 8 {
		return p, fmt.Errorf("FEN requires eight ranks")
	}
	for row, rank := range ranks {
		file := 0
		for _, symbol := range rank {
			if symbol >= '1' && symbol <= '8' {
				file += int(symbol - '0')
				continue
			}
			side := int8(1)
			if symbol >= 'a' && symbol <= 'z' {
				side = -1
				symbol -= 'a' - 'A'
			}
			kind := strings.IndexRune(" PNBRQK", symbol)
			if file >= 8 || kind < 1 || (kind == int(pawn) && (row == 0 || row == 7)) {
				return p, fmt.Errorf("invalid FEN piece placement")
			}
			square := (7-row)*16 + file
			p.cells[square] = side * int8(kind)
			if kind == int(king) {
				index := colorIndex(side)
				if p.kings[index] != -1 {
					return p, fmt.Errorf("duplicate king")
				}
				p.kings[index] = square
			}
			file++
		}
		if file != 8 {
			return p, fmt.Errorf("invalid FEN rank width")
		}
	}
	if p.kings[0] == -1 || p.kings[1] == -1 {
		return p, fmt.Errorf("missing king")
	}
	switch fields[1] {
	case "b":
		p.side = -1
	case "w":
	default:
		return p, fmt.Errorf("invalid active color")
	}
	if fields[2] != "-" {
		for _, symbol := range fields[2] {
			index := strings.IndexRune("KQkq", symbol)
			if index < 0 || p.castle&(1<<index) != 0 {
				return p, fmt.Errorf("invalid castling rights")
			}
			p.castle |= 1 << index
		}
	}
	if fields[3] != "-" {
		p.ep = parseSquare(fields[3])
		expectedRank := 5
		if p.side == -1 {
			expectedRank = 2
		}
		if !onBoard(p.ep) || p.ep>>4 != expectedRank || p.cells[p.ep] != 0 ||
			p.cells[p.ep-16*int(p.side)] != -p.side*pawn {
			return p, fmt.Errorf("invalid en passant square")
		}
	}
	halfmove, halfErr := strconv.Atoi(fields[4])
	fullmove, fullErr := strconv.Atoi(fields[5])
	if halfErr != nil || fullErr != nil || halfmove < 0 || fullmove < 1 {
		return p, fmt.Errorf("invalid move counters")
	}
	p.halfmove = halfmove
	if p.inCheck(-p.side) {
		return p, fmt.Errorf("side that just moved is in check")
	}
	p.key = p.rebuildKey()
	return p, nil
}

func (p *position) rebuildKey() uint64 {
	key := castleKeys[p.castle] ^ epKeys[p.ep+1]
	if p.side == -1 {
		key ^= turnKey
	}
	for square, piece := range p.cells {
		key ^= pieceKeys[piece+6][square]
	}
	return key
}

func (p *position) attacked(square int, by int8) bool {
	for _, offset := range [...]int{15, 17} {
		from := square - int(by)*offset
		if onBoard(from) && p.cells[from] == by*pawn {
			return true
		}
	}
	for _, offset := range knightSteps {
		from := square + offset
		if onBoard(from) && p.cells[from] == by*knight {
			return true
		}
	}
	for _, offset := range kingSteps {
		slider := rook
		if abs(offset) == 15 || abs(offset) == 17 {
			slider = bishop
		}
		for from := square + offset; onBoard(from); from += offset {
			piece := p.cells[from]
			if piece == 0 {
				continue
			}
			if piece == by*slider || piece == by*queen || (piece == by*king && from == square+offset) {
				return true
			}
			break
		}
	}
	return false
}

func (p *position) inCheck(side int8) bool {
	return p.attacked(p.kings[colorIndex(side)], -side)
}

func appendPawn(moves []move, from, to int) []move {
	if to>>4 == 0 || to>>4 == 7 {
		for _, kind := range [...]int8{queen, rook, bishop, knight} {
			moves = append(moves, move{from, to, kind})
		}
		return moves
	}
	return append(moves, move{from, to, 0})
}

func (p *position) pseudoMoves(moves []move) []move {
	for from, piece := range p.cells {
		if piece*p.side <= 0 {
			continue
		}
		kind := abs(piece)
		if kind == pawn {
			step := 16 * int(p.side)
			to := from + step
			if onBoard(to) && p.cells[to] == 0 {
				moves = appendPawn(moves, from, to)
				if (p.side == 1 && from>>4 == 1 || p.side == -1 && from>>4 == 6) && p.cells[to+step] == 0 {
					moves = append(moves, move{from, to + step, 0})
				}
			}
			for _, fileStep := range [...]int{-1, 1} {
				target := to + fileStep
				if onBoard(target) && (target == p.ep || p.cells[target]*p.side < 0 && abs(p.cells[target]) != king) {
					moves = appendPawn(moves, from, target)
				}
			}
			continue
		}

		var steps []int
		switch kind {
		case knight:
			steps = knightSteps[:]
		case bishop:
			steps = diagonalSteps[:]
		case rook:
			steps = straightSteps[:]
		default:
			steps = kingSteps[:]
		}
		for _, step := range steps {
			for to := from + step; onBoard(to); to += step {
				target := p.cells[to]
				if target*p.side > 0 || abs(target) == king {
					break
				}
				moves = append(moves, move{from, to, 0})
				if target != 0 || kind == king || kind == knight {
					break
				}
			}
		}
		if kind == king {
			moves = p.castles(moves, from)
		}
	}
	return moves
}

func (p *position) castles(moves []move, from int) []move {
	rank := 112 * colorIndex(p.side)
	rights := p.castle >> (2 * colorIndex(p.side))
	if rights&3 == 0 || from != rank+4 || p.inCheck(p.side) {
		return moves
	}
	if rights&1 != 0 && p.cells[rank+7] == p.side*rook && p.cells[from+1] == 0 &&
		p.cells[from+2] == 0 && !p.attacked(from+1, -p.side) {
		moves = append(moves, move{from, from + 2, 0})
	}
	if rights&2 != 0 && p.cells[rank] == p.side*rook && p.cells[from-1] == 0 &&
		p.cells[from-2] == 0 && p.cells[from-3] == 0 && !p.attacked(from-1, -p.side) {
		moves = append(moves, move{from, from - 2, 0})
	}
	return moves
}

func (p *position) replace(square int, piece int8) {
	p.key ^= pieceKeys[p.cells[square]+6][square] ^ pieceKeys[piece+6][square]
	p.cells[square] = piece
}

func (p position) play(m move) position {
	piece := p.cells[m.from]
	captured := p.cells[m.to]
	p.key ^= castleKeys[p.castle] ^ epKeys[p.ep+1] ^ turnKey
	p.replace(m.from, 0)
	p.replace(m.to, piece)
	p.halfmove++
	if abs(piece) == pawn {
		if m.to == p.ep {
			p.replace(m.to-16*int(p.side), 0)
		}
		if m.promote != 0 {
			p.replace(m.to, p.side*m.promote)
		}
		p.halfmove = 0
	}
	p.ep = -1
	if abs(piece) == pawn && abs(m.to-m.from) == 32 {
		p.ep = (m.to + m.from) / 2
	}
	if captured != 0 {
		p.halfmove = 0
	}
	if abs(piece) == king {
		index := colorIndex(p.side)
		p.kings[index] = m.to
		p.castle &^= 3 << (2 * index)
		switch m.to - m.from {
		case 2:
			p.replace(m.from+1, p.side*rook)
			p.replace(m.from+3, 0)
		case -2:
			p.replace(m.from-1, p.side*rook)
			p.replace(m.from-4, 0)
		}
	}
	for _, square := range [...]int{m.from, m.to} {
		switch square {
		case 0:
			p.castle &^= whiteQueenSide
		case 7:
			p.castle &^= whiteKingSide
		case 112:
			p.castle &^= blackQueenSide
		case 119:
			p.castle &^= blackKingSide
		}
	}
	p.side = -p.side
	p.key ^= castleKeys[p.castle] ^ epKeys[p.ep+1]
	return p
}

func (p *position) legalMoves(moves []move) []move {
	moves = p.pseudoMoves(moves)
	legal := moves[:0]
	for _, m := range moves {
		next := p.play(m)
		if !next.inCheck(p.side) {
			legal = append(legal, m)
		}
	}
	return legal
}

func (p *position) findMove(s string) (move, bool) {
	var buffer [256]move
	for _, m := range p.legalMoves(buffer[:0]) {
		if m.String() == s {
			return m, true
		}
		// Some GUIs record standard castling as king-to-rook coordinates.
		if abs(p.cells[m.from]) == king && abs(m.to-m.from) == 2 {
			rookSquare := m.from &^ 7
			if m.to > m.from {
				rookSquare += 7
			}
			if s == squareName(m.from)+squareName(rookSquare) {
				return m, true
			}
		}
	}
	return move{}, false
}

func (p *position) relevantEP() int {
	if p.ep != -1 {
		for _, offset := range [...]int{15, 17} {
			from := p.ep - int(p.side)*offset
			if onBoard(from) && p.cells[from] == p.side*pawn {
				next := p.play(move{from, p.ep, 0})
				if !next.inCheck(p.side) {
					return p.ep
				}
			}
		}
	}
	return -1
}

func (p *position) insufficientMaterial() bool {
	minors := 0
	bishopColor := -1
	knights := 0
	for square, piece := range p.cells {
		switch abs(piece) {
		case 0, king:
		case knight:
			knights++
			minors++
		case bishop:
			color := (square/16 + square%16) % 2
			if bishopColor != -1 && bishopColor != color {
				return false
			}
			bishopColor = color
			minors++
		default:
			return false
		}
	}
	return minors <= 1 || knights == 0
}
