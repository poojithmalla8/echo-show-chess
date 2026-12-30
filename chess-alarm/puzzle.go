package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/notnil/chess"
)

//go:embed assets/lichess_puzzles.txt
var lichessData string

// Puzzle is one chess puzzle. FEN is the position shown to the solver (the side to
// move is the solver). Solution alternates solver moves and opponent replies, in UCI,
// starting with the solver's move.
type Puzzle struct {
	ID       string   `json:"id"`
	Source   string   `json:"source"` // "chess.com daily", "lichess", "practice"
	FEN      string   `json:"fen"`
	Solution []string `json:"solution"`
	Rating   int      `json:"rating,omitempty"`
	Title    string   `json:"title,omitempty"`
}

// PuzzleSession tracks one solving attempt.
type PuzzleSession struct {
	P        Puzzle
	Game     *Game
	Start    *Game // position as first shown
	Idx      int    // next expected solution move
	Solved   bool
	Mistakes int
	Selected string
	LastFrom string
	LastTo   string
	Msg      string
	Flipped  bool
}

// NewPuzzleSession sets up the board. For Lichess puzzles the stored FEN is the
// position before the opponent's move; callers pass an already-prepared puzzle whose
// FEN is the solver's position.
func NewPuzzleSession(p Puzzle) (*PuzzleSession, error) {
	g, err := NewGameFromFEN(p.FEN)
	if err != nil {
		return nil, err
	}
	if len(p.Solution) == 0 {
		return nil, fmt.Errorf("puzzle %s has no solution", p.ID)
	}
	s := &PuzzleSession{P: p, Game: g, Start: g.Clone(), Flipped: g.Turn() == 'b'}
	s.Msg = s.turnText()
	return s, nil
}

func (s *PuzzleSession) turnText() string {
	if s.Game.Turn() == 'w' {
		return "White to move"
	}
	return "Black to move"
}

// Tap handles a tap on a square. It returns true if the puzzle became solved.
func (s *PuzzleSession) Tap(sq string) bool {
	if s.Solved {
		return false
	}
	me := s.Game.Turn()
	pc := s.Game.PieceAt(sq)
	mine := pc != '.' && ((me == 'w') == isWhitePiece(pc))
	if s.Selected == "" {
		if mine {
			s.Selected = sq
		}
		return false
	}
	if sq == s.Selected {
		s.Selected = ""
		return false
	}
	if mine {
		s.Selected = sq
		return false
	}
	from := s.Selected
	s.Selected = ""
	uci, ok := s.Game.FindMove(from, sq)
	if !ok {
		s.Msg = "That move isn't legal"
		return false
	}
	return s.play(uci)
}

func (s *PuzzleSession) play(uci string) bool {
	expected := s.P.Solution[s.Idx]
	trial := s.Game.Clone()
	if err := trial.MoveUCI(uci); err != nil {
		s.Msg = "That move isn't legal"
		return false
	}
	last := s.Idx == len(s.P.Solution)-1
	correct := uci == expected
	// Any move that ends the puzzle with checkmate counts, as on Lichess.
	if !correct && last && trial.IsCheckmate() {
		correct = true
	}
	if !correct {
		s.Mistakes++
		s.Msg = "Not quite. Try again!"
		return false
	}
	_ = s.Game.MoveUCI(uci)
	s.LastFrom, s.LastTo = uci[:2], uci[2:4]
	s.Idx++
	if s.Idx >= len(s.P.Solution) {
		s.Solved = true
		s.Msg = "Solved!"
		return true
	}
	// opponent reply
	reply := s.P.Solution[s.Idx]
	if err := s.Game.MoveUCI(reply); err == nil {
		s.LastFrom, s.LastTo = reply[:2], reply[2:4]
	}
	s.Idx++
	if s.Idx >= len(s.P.Solution) {
		s.Solved = true
		s.Msg = "Solved!"
		return true
	}
	s.Msg = "Good! Keep going. " + s.turnText()
	return false
}

// Retry resets the board to the start of the puzzle.
func (s *PuzzleSession) Retry() {
	s.Game = s.Start.Clone()
	s.Idx = 0
	s.Selected = ""
	s.Solved = false
	s.LastFrom, s.LastTo = "", ""
	s.Msg = s.turnText()
}

// ShowSolution plays the solution through so the solver can see it.
func (s *PuzzleSession) ShowSolution() {
	s.Retry()
	for _, m := range s.P.Solution {
		_ = s.Game.MoveUCI(m)
	}
	last := s.P.Solution[len(s.P.Solution)-1]
	s.LastFrom, s.LastTo = last[:2], last[2:4]
	s.Idx = len(s.P.Solution)
	s.Msg = "Solution shown"
}

// ---------- Lichess bundled puzzles ----------

type lichessRow struct {
	id, fen, moves string
	rating         int
}

var lichessRows []lichessRow

func loadLichess() []lichessRow {
	if lichessRows != nil {
		return lichessRows
	}
	lichessRows = []lichessRow{}
	for _, line := range strings.Split(lichessData, "\n") {
		f := strings.Split(strings.TrimSpace(line), "|")
		if len(f) < 4 {
			continue
		}
		r, _ := strconv.Atoi(f[3])
		lichessRows = append(lichessRows, lichessRow{id: f[0], fen: f[1], moves: f[2], rating: r})
	}
	return lichessRows
}

// LichessPuzzle converts a Lichess row: the first move is the opponent's move that
// sets up the puzzle, so it is applied before the solver starts.
func lichessPuzzle(r lichessRow) (Puzzle, error) {
	mv := strings.Fields(r.moves)
	if len(mv) < 2 {
		return Puzzle{}, fmt.Errorf("short lichess line")
	}
	g, err := NewGameFromFEN(r.fen)
	if err != nil {
		return Puzzle{}, err
	}
	if err := g.MoveUCI(mv[0]); err != nil {
		return Puzzle{}, err
	}
	return Puzzle{ID: "lichess-" + r.id, Source: "lichess", FEN: g.FEN(), Solution: mv[1:], Rating: r.rating}, nil
}

// LichessByIndex returns one bundled puzzle.
func LichessByIndex(i int) (Puzzle, error) {
	rows := loadLichess()
	if len(rows) == 0 {
		return Puzzle{}, fmt.Errorf("no bundled puzzles")
	}
	i = ((i % len(rows)) + len(rows)) % len(rows)
	return lichessPuzzle(rows[i])
}

func LichessCount() int { return len(loadLichess()) }

// ---------- Chess.com daily puzzle ----------

type chessComPuzzle struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	FEN   string `json:"fen"`
	PGN   string `json:"pgn"`
}

var sanToken = regexp.MustCompile(`^(O-O(-O)?|[KQRBN]?[a-h]?[1-8]?x?[a-h][1-8](=[QRBN])?)[+#]?$`)
var moveNo = regexp.MustCompile(`^\d+\.(\.\.)?$`)

// ParseChessComDaily turns the api.chess.com/pub/puzzle answer into a Puzzle.
func ParseChessComDaily(b []byte) (Puzzle, error) {
	var c chessComPuzzle
	if err := json.Unmarshal(b, &c); err != nil {
		return Puzzle{}, err
	}
	if c.FEN == "" {
		return Puzzle{}, fmt.Errorf("chess.com puzzle has no fen")
	}
	g, err := NewGameFromFEN(c.FEN)
	if err != nil {
		return Puzzle{}, err
	}
	body := c.PGN
	if i := strings.LastIndex(body, "]"); i >= 0 {
		body = body[i+1:]
	}
	var sol []string
	san := chess.AlgebraicNotation{}
	for _, tok := range strings.Fields(body) {
		if strings.HasPrefix(tok, "{") || strings.HasPrefix(tok, "$") {
			continue
		}
		if moveNo.MatchString(tok) {
			continue
		}
		// "20." glued to a move
		if i := strings.Index(tok, "..."); i >= 0 && i < 4 {
			tok = tok[i+3:]
		} else if i := strings.Index(tok, "."); i >= 0 && i < 4 {
			tok = tok[i+1:]
		}
		if tok == "" {
			continue
		}
		if tok == "1-0" || tok == "0-1" || tok == "1/2-1/2" || tok == "*" {
			break
		}
		if !sanToken.MatchString(tok) {
			continue
		}
		m, err := san.Decode(g.g.Position(), tok)
		if err != nil {
			return Puzzle{}, fmt.Errorf("chess.com move %q: %w", tok, err)
		}
		sol = append(sol, chess.UCINotation{}.Encode(g.g.Position(), m))
		if err := g.g.Move(m); err != nil {
			return Puzzle{}, err
		}
	}
	if len(sol) == 0 {
		return Puzzle{}, fmt.Errorf("chess.com puzzle has no moves")
	}
	return Puzzle{ID: "chesscom-" + c.URL, Source: "chess.com daily", FEN: c.FEN, Solution: sol, Title: c.Title}, nil
}
