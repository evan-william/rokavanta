<p align="center"><img src="assets/rokavanta-knight-board.png" width="128" height="128" alt="Rokavanta knight on a chessboard"></p>

<h1 align="center">Rokavanta</h1>

<p align="center"><strong>A UCI chess engine built from scratch in Go.</strong></p>

<p align="center"><a href="#play-on-windows">Download</a> · <a href="#version-history">Version history</a> · <a href="#build-and-test">Build from source</a></p>

Rokavanta is my experiment in building a chess engine from legal move generation through to search and evaluation. Import it into En Croissant to play a game, analyze a position, or run an engine match. The Windows build runs as a single executable.

**Current version** 1.2 · **Estimated strength** ~2225 Elo, a provisional midrange estimate. Playing strength varies by time control, hardware, and opponent pool. The estimate has yet to be validated by a rated match series.

## Play on Windows

1. Download [Rokavanta-1.2.exe](Rokavanta-1.2.exe) from this repository.
2. In [En Croissant](https://encroissant.org/docs/getting-started), open **Engines → Add Engine → Local** and select the executable.
3. Set **Search Settings → Time** to **3,000 ms** for a casual game. Use **Infinite** for analysis you want to stop manually.
4. Open **Play Chess**, choose **Human** on one side and **Rokavanta** on the other, then start the game.

For an engine match without a chess clock, choose a finite search setting for both engines. To use the project icon in En Croissant, select the [Rokavanta icon](assets/rokavanta-knight-board.png) from the engine's settings.

## Version history

| Version | Changes | Windows build |
| --- | --- | --- |
| **1.2** | Evaluates king shelter, open files near the king, and advancing enemy pawns. | [Download 1.2](Rokavanta-1.2.exe) |
| 1.1 | Added a shared transposition table, parallel search, MultiPV, and configurable UCI search options. | [Download 1.1](Rokavanta-1.1.exe) |
| 1.0.1 | Improved UCI compatibility for castling input and book replies. | |
| 1.0 | First playable build with move generation, evaluation, search, and an optional opening book. | |

## What's inside

- **Move generation** uses a 0x88 board and handles castling, en passant, promotion, checkmate, and stalemate. The search also accounts for repetition, insufficient material, and the fifty-move rule.
- **Search** uses iterative deepening, principal variation search, late move reductions, quiescence search, and a shared transposition table.
- **Evaluation** scores material, piece placement, pawn structure, rook files, and king shelter. It adjusts weights between the middlegame and endgame.
- **Opening book** ships with 20 optional lines and looks up the board position, so different move orders can hit the same entry.

## Build and test

Requires Go 1.22 or later. Run these commands from the repository root. The engine uses the Go standard library.

```powershell
go test ./...
go build -trimpath -o Rokavanta-1.2.exe .
```

### Knight Variation

[Download Knight Variation 1.2.1](https://github.com/evan-william/rokavanta/releases/tag/v1.2.1-knight) and import it as a separate local engine. It values keeping knights early, protected outposts, and forks. In timed play, it can promote to a knight if search confirms a decisive lead remains. It keeps the regular promotion choice when it finds a forced mate.

In En Croissant's Analysis panel, drag Knight Variation into one of the first four engine slots to see its arrows.

```powershell
go build -trimpath -ldflags "-X main.engineEdition=knight" -o Rokavanta-Knight-Variation-1.2.1.exe .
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

The test suite covers reference perft positions, mate detection, repetition, position hashing, king shelter, opening transpositions, and UCI sessions.

## License

Rokavanta's source code is available under the [MIT License](LICENSE).
