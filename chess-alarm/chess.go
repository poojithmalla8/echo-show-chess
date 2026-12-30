package main

import (
	"fmt"
	"strings"

	"github.com/notnil/chess"
)

// Game wraps notnil/chess with UCI moves.
type Game struct {
	g *chess.Game
}

func newGame(opts ...func(*chess.Game)) *Game {
	opts = append([]func(*chess.Game){chess.UseNotation(chess.UCINotation{})}, opts...)
	return &Game{g: chess.NewGame(opts...)}
}

// NewGameFromFEN starts a game at a FEN position.
func NewGameFromFEN(fen string) (*Game, error) {
	opt, err := chess.FEN(strings.TrimSpace(fen))
	if err != nil {
		return nil, err
	}
	g := newGame(opt)
	if g.g.Position() == nil {
		return nil, fmt.Errorf("bad fen %q", fen)
	}
	return g, nil
}

// NewGameFromPGN loads a PGN (movetext with or without tags).
func NewGameFromPGN(pgn string) (*Game, error) {
	opt, err := chess.PGN(strings.NewReader(pgn))
	if err != nil {
		return nil, err
	}
	return newGame(opt), nil
}

// MoveUCI plays a UCI move ("e2e4", "e7e8q") if it is legal.
func (g *Game) MoveUCI(uci string) error {
	return g.g.MoveStr(strings.ToLower(strings.TrimSpace(uci)))
}

// MovesUCI returns the moves played so far, in UCI.
func (g *Game) MovesUCI() []string {
	var out []string
	pos := g.g.Positions()
	for i, m := range g.g.Moves() {
		out = append(out, chess.UCINotation{}.Encode(pos[i], m))
	}
	return out
}

// PositionsFEN returns the starting position and the position after each move.
func (g *Game) PositionsFEN() []string {
	var out []string
	for _, p := range g.g.Positions() {
		out = append(out, p.String())
	}
	return out
}

func (g *Game) FEN() string { return g.g.Position().String() }

// Turn returns 'w' or 'b'.
func (g *Game) Turn() byte {
	if g.g.Position().Turn() == chess.White {
		return 'w'
	}
	return 'b'
}

// Board returns 64 piece letters, index 0 = a8 ... 63 = h1, '.' for empty.
// Uppercase = white.
func (g *Game) Board() [64]byte {
	var b [64]byte
	bd := g.g.Position().Board()
	for i := 0; i < 64; i++ {
		// notnil square index: 0 = a1, 7 = h1, 56 = a8
		file := i % 8
		rank := i / 8
		sq := chess.Square((7-rank)*8 + file)
		p := bd.Piece(sq)
		b[i] = pieceLetter(p)
	}
	return b
}

// LegalFrom returns the destination squares of legal moves from a square ("e2").
func (g *Game) LegalFrom(from string) []string {
	var out []string
	for _, m := range g.g.ValidMoves() {
		if m.S1().String() == from {
			out = append(out, m.S2().String())
		}
	}
	return out
}

// FindMove returns the UCI move from->to, adding a promotion piece if needed
// (always a queen, as the reel's clock does not offer a choice).
func (g *Game) FindMove(from, to string) (string, bool) {
	var fallback string
	for _, m := range g.g.ValidMoves() {
		if m.S1().String() == from && m.S2().String() == to {
			u := chess.UCINotation{}.Encode(g.g.Position(), m)
			if len(u) == 4 || strings.HasSuffix(u, "q") {
				return u, true
			}
			fallback = u
		}
	}
	if fallback != "" {
		return fallback, true
	}
	return "", false
}

func (g *Game) IsCheckmate() bool {
	return g.g.Position().Status() == chess.Checkmate
}

func (g *Game) Over() bool { return g.g.Outcome() != chess.NoOutcome }

func (g *Game) Clone() *Game { return &Game{g: g.g.Clone()} }

// PieceAt returns the piece letter on a square name like "e4", '.' if empty.
func (g *Game) PieceAt(sq string) byte {
	if len(sq) != 2 {
		return '.'
	}
	f := int(sq[0] - 'a')
	r := int(sq[1] - '1')
	if f < 0 || f > 7 || r < 0 || r > 7 {
		return '.'
	}
	return g.Board()[(7-r)*8+f]
}

var fenLetters = map[chess.Piece]byte{
	chess.WhiteKing: 'K', chess.WhiteQueen: 'Q', chess.WhiteRook: 'R', chess.WhiteBishop: 'B', chess.WhiteKnight: 'N', chess.WhitePawn: 'P',
	chess.BlackKing: 'k', chess.BlackQueen: 'q', chess.BlackRook: 'r', chess.BlackBishop: 'b', chess.BlackKnight: 'n', chess.BlackPawn: 'p',
}

func pieceLetter(p chess.Piece) byte {
	if c, ok := fenLetters[p]; ok {
		return c
	}
	return '.'
}

func isWhitePiece(p byte) bool { return p >= 'A' && p <= 'Z' }

// SquareName converts display coordinates to a square name. row/col are 0..7 from the
// top-left of the screen; flipped puts black at the bottom.
func SquareName(row, col int, flipped bool) string {
	if flipped {
		row, col = 7-row, 7-col
	}
	return string(rune('a'+col)) + string(rune('8'-row))
}
