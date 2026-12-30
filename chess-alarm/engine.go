package main

import (
	"math/rand"
	"sort"
	"time"

	"github.com/notnil/chess"
)

// A small chess engine: negamax with alpha-beta pruning, capture ordering and a
// material + piece-square evaluation. Sized for the Echo Show's MT8163.

var pieceValue = map[chess.PieceType]int{
	chess.Pawn: 100, chess.Knight: 320, chess.Bishop: 330, chess.Rook: 500, chess.Queen: 900, chess.King: 20000,
}

// piece-square tables from White's point of view, a1 = index 0 ... h8 = 63 (rank 1 first)
var pst = map[chess.PieceType][64]int{
	chess.Pawn: {
		0, 0, 0, 0, 0, 0, 0, 0,
		5, 10, 10, -20, -20, 10, 10, 5,
		5, -5, -10, 0, 0, -10, -5, 5,
		0, 0, 0, 20, 20, 0, 0, 0,
		5, 5, 10, 25, 25, 10, 5, 5,
		10, 10, 20, 30, 30, 20, 10, 10,
		50, 50, 50, 50, 50, 50, 50, 50,
		0, 0, 0, 0, 0, 0, 0, 0,
	},
	chess.Knight: {
		-50, -40, -30, -30, -30, -30, -40, -50,
		-40, -20, 0, 5, 5, 0, -20, -40,
		-30, 5, 10, 15, 15, 10, 5, -30,
		-30, 0, 15, 20, 20, 15, 0, -30,
		-30, 5, 15, 20, 20, 15, 5, -30,
		-30, 0, 10, 15, 15, 10, 0, -30,
		-40, -20, 0, 0, 0, 0, -20, -40,
		-50, -40, -30, -30, -30, -30, -40, -50,
	},
	chess.Bishop: {
		-20, -10, -10, -10, -10, -10, -10, -20,
		-10, 5, 0, 0, 0, 0, 5, -10,
		-10, 10, 10, 10, 10, 10, 10, -10,
		-10, 0, 10, 10, 10, 10, 0, -10,
		-10, 5, 5, 10, 10, 5, 5, -10,
		-10, 0, 5, 10, 10, 5, 0, -10,
		-10, 0, 0, 0, 0, 0, 0, -10,
		-20, -10, -10, -10, -10, -10, -10, -20,
	},
	chess.Rook: {
		0, 0, 0, 5, 5, 0, 0, 0,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		5, 10, 10, 10, 10, 10, 10, 5,
		0, 0, 0, 0, 0, 0, 0, 0,
	},
	chess.Queen: {
		-20, -10, -10, -5, -5, -10, -10, -20,
		-10, 0, 5, 0, 0, 0, 0, -10,
		-10, 5, 5, 5, 5, 5, 0, -10,
		0, 0, 5, 5, 5, 5, 0, -5,
		-5, 0, 5, 5, 5, 5, 0, -5,
		-10, 0, 5, 5, 5, 5, 0, -10,
		-10, 0, 0, 0, 0, 0, 0, -10,
		-20, -10, -10, -5, -5, -10, -10, -20,
	},
	chess.King: {
		20, 30, 10, 0, 0, 10, 30, 20,
		20, 20, 0, 0, 0, 0, 20, 20,
		-10, -20, -20, -20, -20, -20, -20, -10,
		-20, -30, -30, -40, -40, -30, -30, -20,
		-30, -40, -40, -50, -50, -40, -40, -30,
		-30, -40, -40, -50, -50, -40, -40, -30,
		-30, -40, -40, -50, -50, -40, -40, -30,
		-30, -40, -40, -50, -50, -40, -40, -30,
	},
}

const mateScore = 1000000

// evaluate scores the position from the side to move's point of view.
func evaluate(p *chess.Position) int {
	score := 0
	bd := p.Board()
	for sq := chess.Square(0); sq < 64; sq++ {
		pc := bd.Piece(sq)
		if pc == chess.NoPiece {
			continue
		}
		v := pieceValue[pc.Type()]
		if pc.Color() == chess.White {
			v += pst[pc.Type()][sq]
			score += v
		} else {
			v += pst[pc.Type()][sq^56]
			score -= v
		}
	}
	if p.Turn() == chess.Black {
		score = -score
	}
	return score
}

type searcher struct {
	deadline time.Time
	nodes    int
	stopped  bool
}

func (s *searcher) timeUp() bool {
	s.nodes++
	if s.nodes%512 == 0 && time.Now().After(s.deadline) {
		s.stopped = true
	}
	return s.stopped
}

func ordered(p *chess.Position, moves []*chess.Move) []*chess.Move {
	bd := p.Board()
	score := func(m *chess.Move) int {
		s := 0
		if v := bd.Piece(m.S2()); v != chess.NoPiece {
			s += 10*pieceValue[v.Type()] - pieceValue[bd.Piece(m.S1()).Type()]
		}
		if m.HasTag(chess.EnPassant) {
			s += 1000
		}
		if m.Promo() != chess.NoPieceType {
			s += pieceValue[m.Promo()]
		}
		return s
	}
	out := append([]*chess.Move(nil), moves...)
	sort.SliceStable(out, func(i, j int) bool { return score(out[i]) > score(out[j]) })
	return out
}

func terminal(p *chess.Position, ply int) (int, bool) {
	switch p.Status() {
	case chess.Checkmate:
		return -mateScore + ply, true
	case chess.Stalemate:
		return 0, true
	}
	switch p.Status() {
	case chess.InsufficientMaterial, chess.FiftyMoveRule, chess.SeventyFiveMoveRule,
		chess.FivefoldRepetition, chess.ThreefoldRepetition:
		return 0, true
	}
	return 0, false
}

func (s *searcher) negamax(p *chess.Position, depth, alpha, beta, ply int) int {
	if v, done := terminal(p, ply); done {
		return v
	}
	if depth <= 0 {
		return evaluate(p)
	}
	if s.timeUp() {
		return evaluate(p)
	}
	best := -mateScore * 2
	for _, m := range ordered(p, p.ValidMoves()) {
		v := -s.negamax(p.Update(m), depth-1, -beta, -alpha, ply+1)
		if v > best {
			best = v
		}
		if best > alpha {
			alpha = best
		}
		if alpha >= beta {
			break
		}
	}
	return best
}

// Level describes a computer strength.
type Level struct {
	Name   string
	Depth  int
	Random float64 // chance of a random legal move
	Time   time.Duration
}

var Levels = map[string]Level{
	"easy":   {Name: "easy", Depth: 1, Random: 0.35, Time: 300 * time.Millisecond},
	"medium": {Name: "medium", Depth: 2, Random: 0.05, Time: 800 * time.Millisecond},
	"hard":   {Name: "hard", Depth: 3, Random: 0, Time: 2500 * time.Millisecond},
}

// BestMove picks a move for the side to move at the given level. Returns "" if there is none.
func BestMove(g *Game, level string, rng *rand.Rand) string {
	lv, ok := Levels[level]
	if !ok {
		lv = Levels["medium"]
	}
	p := g.g.Position()
	moves := p.ValidMoves()
	if len(moves) == 0 {
		return ""
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	enc := func(m *chess.Move) string { return chess.UCINotation{}.Encode(p, m) }
	if lv.Random > 0 && rng.Float64() < lv.Random {
		return enc(moves[rng.Intn(len(moves))])
	}
	s := &searcher{deadline: time.Now().Add(lv.Time)}
	bestScore := -mateScore * 2
	var best []*chess.Move
	alpha := -mateScore * 2
	for _, m := range ordered(p, moves) {
		v := -s.negamax(p.Update(m), lv.Depth-1, -mateScore*2, -alpha, 1)
		switch {
		case v > bestScore:
			bestScore = v
			best = []*chess.Move{m}
		case v == bestScore:
			best = append(best, m)
		}
		if bestScore > alpha {
			alpha = bestScore
		}
	}
	if s.stopped {
		// ran out of time mid-search: fall back to a shallow search
		s2 := &searcher{deadline: time.Now().Add(time.Second)}
		bestScore = -mateScore * 2
		best = nil
		for _, m := range ordered(p, moves) {
			v := -s2.negamax(p.Update(m), 0, -mateScore*2, mateScore*2, 1)
			if v > bestScore || len(best) == 0 {
				bestScore = v
				best = []*chess.Move{m}
			}
		}
	}
	return enc(best[rng.Intn(len(best))])
}
