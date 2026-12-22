<p align="center"><img src="assets/rokavanta-logo.png" width="108" alt="Rokavanta knight logo"></p>

<h1 align="center">Rokavanta</h1>

<p align="center">A chess engine I built from scratch in Go to see how far I could get with my own move generator, search, and evaluation.</p>

Rokavanta started as an experiment. I wanted a standalone engine I could play against in En Croissant and use to see how a change to search or evaluation affects an actual game. The engine speaks UCI and can play standard chess, analyze positions, or run in engine matches.

## Play on Windows

1. Download [Rokavanta-1.2.exe](Rokavanta-1.2.exe) from this repository.
2. In [En Croissant](https://encroissant.org/docs/getting-started), open **Engines → Add Engine → Local** and select the executable.
3. Set **Search Settings → Time** to **3,000 ms** for a casual game. Use **Infinite** for analysis you want to stop manually.
4. Open **Play Chess**, choose **Human** on one side and **Rokavanta** on the other, then start the game.

For an engine match without a chess clock, choose a finite search setting for both engines. To use the project icon in En Croissant, select the [PNG](assets/rokavanta-logo.png) from the engine's settings.

## What's inside

- **Move generation** uses a 0x88 board and handles castling, en passant, promotion, checkmate, and stalemate. The search also accounts for repetition, insufficient material, and the fifty-move rule.
- **Search** uses iterative deepening, principal variation search, late move reductions, quiescence search, and a shared transposition table.
- **Evaluation** scores material, piece placement, pawn structure, rook files, and king shelter. It adjusts weights between the middlegame and endgame.
- **Opening book** ships with 20 optional lines and looks up the board position, so different move orders can hit the same entry.

## Build and test

Go 1.22 or later. The engine uses the Go standard library.

```powershell
go test ./...
go build -trimpath -o Rokavanta-1.2.exe .
```

To talk to the engine directly, launch it in a terminal.

```powershell
.\Rokavanta-1.2.exe
```

Send these UCI commands one at a time. Wait for `bestmove` after sending `go`, then enter `quit`.

```text
uci
isready
position startpos moves e2e4
go movetime 1000
quit
```

## Engine options

| Option | Default | Purpose |
| --- | --- | --- |
| `Hash` | 16 MiB | Memory for cached search positions, up to 256 MiB |
| `Threads` | 1 | Search workers sharing the cache, up to 16 |
| `MultiPV` | 1 | Candidate lines to report, up to 8 |
| `Move Overhead` | 25 ms | Time reserve for GUI communication when playing on a chess clock |
| `Clear Hash` | Button | Drop the search cache before the next search |
| `Opening Book` | Off | Use the built-in repertoire in timed play with one variation |

The test suite covers reference perft positions, mate detection, repetition, position hashing, king shelter, opening transpositions, and UCI sessions. Rokavanta 1.2 does not yet have a measured Elo.
