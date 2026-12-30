package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestBoardAndSquares(t *testing.T) {
	g, err := NewGameFromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if g.PieceAt("e1") != 'K' || g.PieceAt("e8") != 'k' || g.PieceAt("a8") != 'r' || g.PieceAt("e4") != '.' {
		t.Fatalf("bad board: %s", fmt.Sprint(g.Board()))
	}
	if SquareName(0, 0, false) != "a8" || SquareName(7, 7, false) != "h1" || SquareName(0, 0, true) != "h1" || SquareName(7, 0, true) != "h8" {
		t.Fatal("square mapping")
	}
	if _, ok := g.FindMove("e2", "e5"); ok {
		t.Fatal("illegal move accepted")
	}
	if m, ok := g.FindMove("e2", "e4"); !ok || m != "e2e4" {
		t.Fatalf("e2e4 not found: %s %v", m, ok)
	}
}

func TestPromotionIsQueen(t *testing.T) {
	g, err := NewGameFromFEN("8/P6k/8/8/8/8/8/K7 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := g.FindMove("a7", "a8"); !ok || m != "a7a8q" {
		t.Fatalf("promotion: %s %v", m, ok)
	}
}

// Lichess: first move is the opponent's setup move.
func TestLichessPuzzleFlow(t *testing.T) {
	if LichessCount() < 500 {
		t.Fatalf("bundled puzzles: %d", LichessCount())
	}
	for i := 0; i < LichessCount(); i++ {
		p, err := LichessByIndex(i)
		if err != nil {
			t.Fatalf("puzzle %d: %v", i, err)
		}
		s, err := NewPuzzleSession(p)
		if err != nil {
			t.Fatalf("session %d: %v", i, err)
		}
		// play the solution by tapping
		for !s.Solved {
			mv := p.Solution[s.Idx]
			s.Tap(mv[:2])
			s.Tap(mv[2:4])
			if s.Mistakes > 0 {
				t.Fatalf("puzzle %s: solution move %s rejected (%s)", p.ID, mv, s.Msg)
			}
		}
	}
}

func TestWrongMoveDoesNotAdvance(t *testing.T) {
	// mate in 1 for white: Ra8#? use a simple back rank: white rook a1, king h1; black king h8, pawns g7 h7
	p := Puzzle{ID: "t", Source: "lichess", FEN: "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1", Solution: []string{"a1a8"}}
	s, err := NewPuzzleSession(p)
	if err != nil {
		t.Fatal(err)
	}
	s.Tap("a1")
	s.Tap("a5")
	if s.Solved || s.Mistakes != 1 {
		t.Fatalf("wrong move: solved=%v mistakes=%d", s.Solved, s.Mistakes)
	}
	s.Tap("a1")
	solved := s.Tap("a8")
	if !solved || !s.Solved {
		t.Fatalf("mate not accepted: %s", s.Msg)
	}
}

func TestChessComDailyParse(t *testing.T) {
	b, err := os.ReadFile("testdata/chesscom_daily.json")
	if err != nil {
		t.Skip("no fixture")
	}
	p, err := ParseChessComDaily(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Solution) == 0 || p.Source != "chess.com daily" {
		t.Fatalf("bad puzzle %+v", p)
	}
	s, err := NewPuzzleSession(p)
	if err != nil {
		t.Fatal(err)
	}
	for !s.Solved {
		mv := p.Solution[s.Idx]
		s.Tap(mv[:2])
		s.Tap(mv[2:4])
		if s.Mistakes > 0 {
			t.Fatalf("solution rejected at %s: %s", mv, s.Msg)
		}
	}
	t.Logf("daily %q solution %v", p.Title, p.Solution)
}

func TestChessComDailyLive(t *testing.T) {
	if os.Getenv("CHESS_LIVE") == "" {
		t.Skip("set CHESS_LIVE=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p, err := FetchChessComDaily(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := NewPuzzleSession(p)
	for !s.Solved {
		mv := p.Solution[s.Idx]
		s.Tap(mv[:2])
		s.Tap(mv[2:4])
		if s.Mistakes > 0 {
			t.Fatalf("live solution rejected at %s", mv)
		}
	}
}

func TestNextAlarm(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 12, 30, 8, 0, 0, 0, loc) // Wednesday
	alarms := []Alarm{
		{ID: 1, Hour: 7, Minute: 0, Enabled: true},
		{ID: 2, Hour: 9, Minute: 30, Enabled: true, Days: []int{1, 2, 3, 4, 5}},
		{ID: 3, Hour: 8, Minute: 30, Enabled: false},
	}
	al, at, ok := NextAlarm(alarms, now)
	if !ok || al.ID != 2 || at.Hour() != 9 || at.Minute() != 30 || at.Day() != 30 {
		t.Fatalf("next = %+v %v %v", al, at, ok)
	}
	// after 9:30 the daily 7:00 tomorrow
	al, at, ok = NextAlarm(alarms, time.Date(2026, 12, 30, 10, 0, 0, 0, loc))
	if !ok || al.ID != 1 || at.Day() != 31 {
		t.Fatalf("next2 = %+v %v %v", al, at, ok)
	}
	// weekend-only on Friday evening -> Saturday
	w := []Alarm{{ID: 4, Hour: 10, Minute: 0, Enabled: true, Days: []int{0, 6}}}
	_, at, ok = NextAlarm(w, time.Date(2027, 1, 1, 18, 0, 0, 0, loc)) // Friday
	if !ok || at.Weekday() != time.Saturday {
		t.Fatalf("weekend = %v %v", at, ok)
	}
	if _, _, ok := NextAlarm([]Alarm{{ID: 5, Hour: 1, Enabled: false}}, now); ok {
		t.Fatal("disabled alarm scheduled")
	}
	if got := (Alarm{Hour: 0, Minute: 5}).TimeText(); got != "12:05 AM" {
		t.Fatal(got)
	}
	if got := (Alarm{Hour: 19, Minute: 0}).TimeText(); got != "7:00 PM" {
		t.Fatal(got)
	}
	if got := (Alarm{Days: []int{1, 2, 3, 4, 5}}).DaysText(); got != "Weekdays" {
		t.Fatal(got)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TECHO5_ADDON_STATE", dir)
	s := loadStore()
	s.Alarms = append(s.Alarms, Alarm{ID: s.NextID, Hour: 6, Minute: 45, Enabled: true})
	s.NextID++
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	s2 := loadStore()
	if len(s2.Alarms) != 1 || s2.Alarms[0].Minute != 45 || s2.NextID != 2 {
		b, _ := json.Marshal(s2)
		t.Fatalf("reload: %s", b)
	}
}

func TestSettingsDefaults(t *testing.T) {
	s := parseSettings(map[string]any{})
	if s.Username != "" || !s.Sound || s.PuzzleLevel != "medium" {
		t.Fatalf("%+v", s)
	}
	s = parseSettings(map[string]any{"chesscom_username": " Hikaru ", "alarm_sound": false, "puzzle_level": "hard"})
	if s.Username != "Hikaru" || s.Sound || s.PuzzleLevel != "hard" {
		t.Fatalf("%+v", s)
	}
}

func TestRender(t *testing.T) {
	g, _ := NewGameFromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")
	b := g.Board()
	img, err := RenderClockBG(&b)
	if err != nil || len(img) < 1000 || len(img) > 256*1024 {
		t.Fatalf("clock bg: %d %v", len(img), err)
	}
	p, _ := LichessByIndex(3)
	s, _ := NewPuzzleSession(p)
	img, err = RenderPuzzle(s, "")
	if err != nil || len(img) > 256*1024 {
		t.Fatalf("puzzle: %d %v", len(img), err)
	}
}

func TestFamousGamesParse(t *testing.T) {
	if len(FamousReplays()) != len(famousGames) {
		t.Fatalf("some famous games failed to parse")
	}
}
