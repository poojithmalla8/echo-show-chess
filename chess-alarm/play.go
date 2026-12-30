package main

import (
	"fmt"
	"math/rand"
	"strings"

	"github.com/notnil/chess"
)

// PlayGame is a free chess game on the device: against the computer or two players
// taking turns on the same screen.
type PlayGame struct {
	Mode     string // "computer" or "two"
	Level    string // easy, medium, hard
	Human    byte   // 'w' or 'b': the side the person plays against the computer
	StartFEN string
	Moves    []string
	Game     *Game

	Selected string
	LastFrom string
	LastTo   string
	Msg      string
	Thinking bool
	Over     bool
	Result   string
}

func NewPlayGame(mode, level string, human byte) *PlayGame {
	p := &PlayGame{Mode: mode, Level: level, Human: human, StartFEN: chess.StartingPosition().String()}
	p.reset()
	return p
}

func (p *PlayGame) reset() {
	g, err := NewGameFromFEN(p.StartFEN)
	if err != nil {
		g = newGame()
	}
	p.Game = g
	p.Moves = nil
	p.Selected, p.LastFrom, p.LastTo = "", "", ""
	p.Over, p.Result, p.Thinking = false, "", false
	p.updateMsg()
}

// New restarts the game with the same mode and level.
func (p *PlayGame) New() { p.reset() }

func (p *PlayGame) Flipped() bool { return p.Mode == "computer" && p.Human == 'b' }

// ComputerTurn reports whether the computer should move now.
func (p *PlayGame) ComputerTurn() bool {
	return p.Mode == "computer" && !p.Over && p.Game.Turn() != p.Human
}

func sideName(s byte) string {
	if s == 'w' {
		return "White"
	}
	return "Black"
}

func (p *PlayGame) updateMsg() {
	if p.Over {
		p.Msg = p.Result
		return
	}
	t := p.Game.Turn()
	switch {
	case p.Thinking:
		p.Msg = "Computer is thinking..."
	case p.Mode == "computer":
		p.Msg = "Your move (" + sideName(t) + ")"
	default:
		p.Msg = sideName(t) + " to move"
	}
	if p.inCheck() {
		p.Msg += " - check!"
	}
}

func (p *PlayGame) inCheck() bool {
	pos := p.Game.g.Position()
	bd := pos.Board()
	turn := pos.Turn()
	for sq := chess.Square(0); sq < 64; sq++ {
		pc := bd.Piece(sq)
		if pc.Type() == chess.King && pc.Color() == turn {
			return kingAttacked(pos, sq, turn)
		}
	}
	return false
}

// kingAttacked reports whether sq is attacked by the other side. It works by seeing
// whether any pseudo-legal move of the opponent lands on sq; since the opponent is not
// to move, it checks from the position with the turn flipped via FEN.
func kingAttacked(pos *chess.Position, sq chess.Square, defender chess.Color) bool {
	parts := strings.Split(pos.String(), " ")
	if len(parts) < 4 {
		return false
	}
	if defender == chess.White {
		parts[1] = "b"
	} else {
		parts[1] = "w"
	}
	parts[3] = "-"
	opt, err := chess.FEN(strings.Join(parts, " "))
	if err != nil {
		return false
	}
	flipped := chess.NewGame(opt).Position()
	for _, m := range flipped.ValidMoves() {
		if m.S2() == sq {
			return true
		}
	}
	return false
}

func (p *PlayGame) play(uci string) bool {
	from, to := uci[:2], uci[2:4]
	if err := p.Game.MoveUCI(uci); err != nil {
		return false
	}
	p.Moves = append(p.Moves, uci)
	p.LastFrom, p.LastTo = from, to
	p.Selected = ""
	p.checkOver()
	p.updateMsg()
	return true
}

func (p *PlayGame) checkOver() {
	g := p.Game.g
	if g.Outcome() == chess.NoOutcome {
		return
	}
	p.Over = true
	mover := 'w'
	if p.Game.Turn() == 'w' {
		mover = 'b' // the side that just moved
	}
	switch g.Method() {
	case chess.Checkmate:
		p.Result = "Checkmate! " + sideName(byte(mover)) + " wins."
	case chess.Stalemate:
		p.Result = "Stalemate. Draw."
	case chess.InsufficientMaterial:
		p.Result = "Draw: not enough pieces to mate."
	case chess.FiftyMoveRule, chess.SeventyFiveMoveRule:
		p.Result = "Draw by the fifty-move rule."
	case chess.ThreefoldRepetition, chess.FivefoldRepetition:
		p.Result = "Draw by repetition."
	default:
		p.Result = "Game over: " + string(g.Outcome())
	}
}

// Tap handles a tap on a square. Returns true if a move was played.
func (p *PlayGame) Tap(sq string) bool {
	if p.Over {
		p.Msg = p.Result + " Tap New game."
		return false
	}
	if p.Thinking || p.ComputerTurn() {
		return false
	}
	turn := p.Game.Turn()
	piece := p.Game.PieceAt(sq)
	own := piece != '.' && ((turn == 'w') == isWhitePiece(piece))
	if p.Selected == "" {
		if own {
			p.Selected = sq
		}
		return false
	}
	if sq == p.Selected {
		p.Selected = ""
		return false
	}
	if uci, ok := p.Game.FindMove(p.Selected, sq); ok {
		return p.play(uci)
	}
	if own {
		p.Selected = sq
		return false
	}
	p.Selected = ""
	return false
}

// ComputerMove lets the computer play one move.
func (p *PlayGame) ComputerMove(rng *rand.Rand) string {
	if !p.ComputerTurn() {
		return ""
	}
	m := BestMove(p.Game, p.Level, rng)
	if m == "" {
		p.checkOver()
		p.updateMsg()
		return ""
	}
	p.play(m)
	return m
}

// Undo takes back the last move. Against the computer it goes back to the person's
// previous turn, taking back the computer's reply as well.
func (p *PlayGame) Undo() {
	if p.Thinking {
		return
	}
	if len(p.Moves) == 0 {
		p.Msg = "Nothing to undo."
		return
	}
	keep := p.Moves[:len(p.Moves)-1]
	if p.Mode == "computer" {
		for len(keep) > 0 && p.turnAfter(len(keep)) != p.Human {
			keep = keep[:len(keep)-1]
		}
	}
	p.replay(keep)
}

func (p *PlayGame) turnAfter(k int) byte {
	start := 'w'
	if strings.Contains(p.StartFEN, " b ") {
		start = 'b'
	}
	if k%2 == 1 {
		if start == 'w' {
			return 'b'
		}
		return 'w'
	}
	return byte(start)
}

func (p *PlayGame) replay(moves []string) {
	g, err := NewGameFromFEN(p.StartFEN)
	if err != nil {
		return
	}
	var done []string
	for _, m := range moves {
		if g.MoveUCI(m) != nil {
			break
		}
		done = append(done, m)
	}
	p.Game = g
	p.Moves = done
	p.Selected = ""
	p.LastFrom, p.LastTo = "", ""
	if len(done) > 0 {
		last := done[len(done)-1]
		p.LastFrom, p.LastTo = last[:2], last[2:4]
	}
	p.Over, p.Result, p.Thinking = false, "", false
	p.checkOver()
	p.updateMsg()
}

func (p *PlayGame) StatusLine() string {
	if p.Mode == "computer" {
		return fmt.Sprintf("You (%s) vs computer - %s", sideName(p.Human), p.Level)
	}
	return "Two players, same screen"
}
