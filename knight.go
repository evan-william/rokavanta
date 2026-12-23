package main

// Set by the linker for the separately distributed Knight Variation build.
var engineEdition string

var knightVariation = engineEdition == "knight"

func engineName() string {
	if knightVariation {
		return "Rokavanta Knight Variation 1.2.1"
	}
	return "Rokavanta 1.2"
}

func knightFork(p *position, square int, side int8) bool {
	targets, major := 0, false
	for _, step := range knightSteps {
		target := square + step
		if !onBoard(target) {
			continue
		}
		kind := -side * p.cells[target]
		if kind >= knight {
			targets++
			major = major || kind >= rook
			if targets >= 2 && major {
				return true
			}
		}
	}
	return false
}

// A capped preference for keeping useful knights. Material and mate scores
// retain their normal values, so the search can still choose winning trades.
func knightActivity(p *position, square int, side int8, pawnRanks *[2][8]uint8) int {
	supported := false
	for _, offset := range [...]int{15, 17} {
		attacker := square + int(side)*offset
		if onBoard(attacker) && p.cells[attacker] == -side*pawn {
			return 0
		}
		defender := square - int(side)*offset
		supported = supported || onBoard(defender) && p.cells[defender] == side*pawn
	}

	bonus := 10
	file, rank := square%16, square/16
	advance := rank
	enemyAhead := uint8(0xff << (rank + 1))
	if side < 0 {
		advance = 7 - rank
		enemyAhead = uint8((1 << rank) - 1)
	}
	if supported && file >= 1 && file <= 6 && advance >= 3 {
		bonus += 12
		enemyPawns := &pawnRanks[colorIndex(-side)]
		if (enemyPawns[file-1]|enemyPawns[file+1])&enemyAhead == 0 {
			bonus += 16
		}
	}
	if knightFork(p, square, side) && !p.attacked(square, -side) {
		bonus += 18
	}
	return bonus
}

// Consider the matching underpromotion only when it can be searched with the
// same legal root restrictions and when the promoted knight is not en prise.
func knightUnderpromotion(p *position, best move, score int, root []move) (move, bool) {
	if best.promote != queen || score < 1000 || score >= mateScore-maxPly {
		return move{}, false
	}
	for _, candidate := range root {
		if candidate.from == best.from && candidate.to == best.to && candidate.promote == knight {
			child := p.play(candidate)
			if !child.attacked(candidate.to, child.side) {
				return candidate, true
			}
		}
	}
	return move{}, false
}
