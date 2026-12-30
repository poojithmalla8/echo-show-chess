package main

import (
	"math/rand"
	"strings"
	"testing"
	"time"
)

func tapSq(t *testing.T, p *PlayGame, sq string) bool {
	t.Helper()
	return p.Tap(sq)
}

func TestPlayTwoPlayerFoolsMate(t *testing.T) {
	p := NewPlayGame("two", "medium", 'w')
	moves := [][2]string{{"f2", "f3"}, {"e7", "e5"}, {"g2", "g4"}, {"d8", "h4"}}
	for _, m := range moves {
		tapSq(t, p, m[0])
		if p.Selected != m[0] {
			t.Fatalf("select %s: selected %q", m[0], p.Selected)
		}
		if !tapSq(t, p, m[1]) {
			t.Fatalf("move %s%s not played", m[0], m[1])
		}
	}
	if !p.Over || !strings.HasPrefix(p.Result, "Checkmate! Black wins") {
		t.Fatalf("expected black mate, got over=%v result=%q", p.Over, p.Result)
	}
	if p.Tap("a2") || p.Selected != "" {
		t.Fatal("moves accepted after game over")
	}
	p.Undo()
	if p.Over || len(p.Moves) != 3 || p.Game.Turn() != 'b' {
		t.Fatalf("undo after mate failed: over=%v moves=%v", p.Over, p.Moves)
	}
}

func TestPlayIllegalAndReselect(t *testing.T) {
	p := NewPlayGame("two", "medium", 'w')
	p.Tap("e2")
	p.Tap("e5") // illegal
	if len(p.Moves) != 0 || p.Selected != "" {
		t.Fatalf("illegal move changed state: %v %q", p.Moves, p.Selected)
	}
	p.Tap("e2")
	p.Tap("d2") // reselect own piece
	if p.Selected != "d2" {
		t.Fatalf("reselect failed: %q", p.Selected)
	}
	p.Tap("d2") // deselect
	if p.Selected != "" {
		t.Fatal("deselect failed")
	}
	p.Tap("e7") // opponent piece
	if p.Selected != "" {
		t.Fatal("selected opponent piece")
	}
}

func TestPlayLabelsHighlight(t *testing.T) {
	p := NewPlayGame("two", "medium", 'w')
	p.Tap("e2")
	// e2 is row 6 col 4 from white's view; e4 is row 4 col 4; e3 row 5
	if got := playSquareLabel(p, 6, 4); got != "*" {
		t.Fatalf("selected label %q", got)
	}
	if got := playSquareLabel(p, 4, 4); got != "+" {
		t.Fatalf("target label %q", got)
	}
	p.Tap("e4")
	p.Tap("d7")
	p.Tap("d5")
	p.Tap("e4")
	if got := playSquareLabel(p, 3, 3); got != "xp" {
		t.Fatalf("capture label %q", got)
	}
}

func TestPlayVsComputerUndoAndBlack(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	p := NewPlayGame("computer", "easy", 'w')
	p.Tap("e2")
	p.Tap("e4")
	if !p.ComputerTurn() {
		t.Fatal("computer should move")
	}
	if m := p.ComputerMove(rng); m == "" {
		t.Fatal("computer made no move")
	}
	if len(p.Moves) != 2 || p.Game.Turn() != 'w' {
		t.Fatalf("after reply: %v", p.Moves)
	}
	p.Undo()
	if len(p.Moves) != 0 {
		t.Fatalf("undo vs computer left %v", p.Moves)
	}

	b := NewPlayGame("computer", "medium", 'b')
	if !b.ComputerTurn() || !b.Flipped() {
		t.Fatal("as black the computer starts and the board is flipped")
	}
	b.ComputerMove(rng)
	if len(b.Moves) != 1 || b.ComputerTurn() {
		t.Fatalf("black game: %v", b.Moves)
	}
	// tapping while it is the computer's turn does nothing
	b2 := NewPlayGame("computer", "medium", 'b')
	b2.Tap("e7")
	if b2.Selected != "" {
		t.Fatal("tap accepted on computer's turn")
	}
}

func TestEngineFindsMateAndLevels(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	// white to move, mate in one: Qh5xf7#? Use back rank: white rook a1, king g1; black king g8 pawns f7 g7 h7. Ra8#.
	g, err := NewGameFromFEN("6k1/5ppp/8/8/8/8/5PPP/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	for _, lvl := range []string{"medium", "hard"} {
		if m := BestMove(g, lvl, rng); m != "a1a8" {
			t.Fatalf("%s: expected Ra8#, got %s", lvl, m)
		}
	}
	start := newGame()
	for _, lvl := range []string{"easy", "medium", "hard"} {
		t0 := time.Now()
		m := BestMove(start, lvl, rng)
		d := time.Since(t0)
		if _, ok := start.FindMove(m[:2], m[2:4]); !ok {
			t.Fatalf("%s returned illegal move %q", lvl, m)
		}
		t.Logf("%s: %s in %s", lvl, m, d.Round(time.Millisecond))
		if d > 6*time.Second {
			t.Fatalf("%s too slow: %s", lvl, d)
		}
	}
}

func TestPlayStalemate(t *testing.T) {
	p := NewPlayGame("two", "medium", 'w')
	g, _ := NewGameFromFEN("7k/5Q2/6K1/8/8/8/8/8 b - - 0 1")
	p.Game = g
	p.checkOver()
	if !p.Over || !strings.HasPrefix(p.Result, "Stalemate") {
		t.Fatalf("stalemate not detected: %v %q", p.Over, p.Result)
	}
}

func TestSettingsPlayLevel(t *testing.T) {
	s := parseSettings(map[string]any{"play_level": "hard"})
	if s.PlayLevel != "hard" || defaultSettings().PlayLevel != "medium" {
		t.Fatalf("play level setting: %q", s.PlayLevel)
	}
}
