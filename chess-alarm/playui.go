package main

import (
	"context"
	"fmt"
	"image"
	"log"
	"math/rand"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// openPlay shows the Play chess screen, starting a game the first time.
func (a *app) openPlay() {
	a.mu.Lock()
	if a.play == nil {
		a.play = NewPlayGame("computer", a.set.PlayLevel, 'w')
	}
	a.view = viewPlay
	need := a.play.ComputerTurn()
	a.mu.Unlock()
	if need {
		go a.computerMove(context.Background())
	}
}

func (a *app) onPlaySquare(ctx context.Context, n int) {
	a.mu.Lock()
	p := a.play
	if p == nil {
		a.mu.Unlock()
		return
	}
	moved := p.Tap(SquareName(n/8, n%8, p.Flipped()))
	need := moved && p.ComputerTurn()
	over := p.Over
	a.mu.Unlock()
	if moved && over {
		_ = a.c.PlaySound(ctx, "done")
	}
	a.push(ctx, true)
	if need {
		go a.computerMove(ctx)
	}
}

func (a *app) computerMove(ctx context.Context) {
	a.mu.Lock()
	p := a.play
	if p == nil || !p.ComputerTurn() || p.Thinking {
		a.mu.Unlock()
		return
	}
	p.Thinking = true
	p.updateMsg()
	level := p.Level
	a.mu.Unlock()
	a.push(ctx, true)
	start := time.Now()
	// think on a copy so taps during thinking cannot race the search
	a.mu.Lock()
	snapshot := p.Game.Clone()
	a.mu.Unlock()
	m := BestMove(snapshot, level, rand.New(rand.NewSource(time.Now().UnixNano())))
	if d := 600*time.Millisecond - time.Since(start); d > 0 {
		time.Sleep(d)
	}
	a.mu.Lock()
	if a.play != p {
		p.Thinking = false
		a.mu.Unlock()
		return
	}
	p.Thinking = false
	if m != "" && p.ComputerTurn() {
		p.play(m)
	} else {
		p.updateMsg()
	}
	over := p.Over
	log.Printf("play: computer (%s) played %s in %s", level, m, time.Since(start).Round(time.Millisecond))
	a.mu.Unlock()
	if over {
		_ = a.c.PlaySound(ctx, "done")
	}
	a.push(ctx, true)
}

func (a *app) onPlayButton(ctx context.Context, id string) bool {
	a.mu.Lock()
	p := a.play
	if p == nil || a.view != viewPlay {
		a.mu.Unlock()
		return false
	}
	need := false
	switch id {
	case "play_undo":
		p.Undo()
	case "play_new":
		a.play = NewPlayGame(p.Mode, p.Level, p.Human)
		need = a.play.ComputerTurn()
	case "play_mode_cpu":
		if p.Mode != "computer" {
			a.play = NewPlayGame("computer", p.Level, p.Human)
			need = a.play.ComputerTurn()
		}
	case "play_mode_two":
		if p.Mode != "two" {
			a.play = NewPlayGame("two", p.Level, 'w')
		}
	case "play_level":
		order := []string{"easy", "medium", "hard"}
		next := order[0]
		for i, l := range order {
			if l == p.Level {
				next = order[(i+1)%len(order)]
			}
		}
		p.Level = next
	case "play_side":
		if p.Mode == "computer" {
			h := byte('b')
			if p.Human == 'b' {
				h = 'w'
			}
			a.play = NewPlayGame("computer", p.Level, h)
			need = a.play.ComputerTurn()
		}
	default:
		a.mu.Unlock()
		return false
	}
	a.mu.Unlock()
	a.push(ctx, true)
	if need {
		go a.computerMove(ctx)
	}
	return true
}

func (a *app) playImageKey() string {
	p := a.play
	return fmt.Sprintf("play|%s|%s|%s|%s|%s|%t", p.Mode, p.Game.FEN(), p.Selected, p.LastFrom, p.LastTo, p.Flipped())
}

// playSquareLabel marks the selected piece with [ ] and legal destinations with +
// (empty) or x (capture), because the opaque square buttons hide the board colours.
func playSquareLabel(p *PlayGame, row, col int) string {
	sq := SquareName(row, col, p.Flipped())
	piece := p.Game.PieceAt(sq)
	label := "·"
	if piece != '.' {
		label = string(piece)
	}
	if sq == p.Selected {
		return "*"
	}
	if p.Selected != "" {
		for _, t := range p.Game.LegalFrom(p.Selected) {
			if t == sq {
				if piece == '.' {
					return "+"
				}
				return "x" + label
			}
		}
	}
	return label
}

func cap(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]-32) + s[1:]
}

func (a *app) playScene() addonapi.Block {
	p := a.play
	var slots []addonapi.Slot
	cell := float64(PuzzleBoardSize) / 8
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			id := fmt.Sprintf("sq_%d", row*8+col)
			x := (float64(PuzzleBoardX) + float64(col)*cell) / ScreenW
			y := (float64(PuzzleBoardY) + float64(row)*cell) / ScreenH
			slots = append(slots, addonapi.CanvasSlot(id, x, y, cell/ScreenW, cell/ScreenH,
				addonapi.Block{Type: addonapi.BlockButton, ID: id, Label: playSquareLabel(p, row, col)}))
		}
	}
	const px, pw = 0.49, 0.49
	title := "Play chess"
	titleCol := colGreenT
	msg := p.Msg
	if p.Over {
		title = "Game over"
		titleCol = colAmberT
	}
	status := p.StatusLine()
	if a.rating != "" {
		status += " - " + a.rating
	}
	slots = append(slots,
		addonapi.CanvasSlot("g_title", px, 0.14, pw, 0.11, text(title, "title", "start", true, 1), titleCol),
		addonapi.CanvasSlot("g_status", px, 0.26, pw, 0.07, text(status, "small", "start", false, 1), colDim),
		addonapi.CanvasSlot("g_msg", px, 0.335, pw, 0.15, text(msg, "body", "start", true, 2), colText),
		addonapi.CanvasSlot("g_mode_cpu", px, 0.475, 0.235, 0.115, chip("play_mode_cpu", "Computer", "mdi:robot-outline", p.Mode == "computer")),
		addonapi.CanvasSlot("g_mode_two", px+0.25, 0.475, 0.235, 0.115, chip("play_mode_two", "2 players", "mdi:account-multiple", p.Mode == "two")),
	)
	lvl := "Level: " + cap(p.Level)
	side := "You: " + sideName(p.Human)
	if p.Mode != "computer" {
		side = "White below"
	}
	slots = append(slots,
		addonapi.CanvasSlot("g_level", px, 0.575, 0.235, 0.12, chip("play_level", lvl, "", false)),
		addonapi.CanvasSlot("g_side", px+0.25, 0.575, 0.235, 0.12, chip("play_side", side, "", false)),
		addonapi.CanvasSlot("g_undo", px, 0.72, 0.155, 0.15, button("play_undo", "Undo", "mdi:undo")),
		addonapi.CanvasSlot("g_new", px+0.165, 0.72, 0.155, 0.15, button("play_new", "New", "mdi:refresh")),
		addonapi.CanvasSlot("g_clock", px+0.33, 0.72, 0.155, 0.15, button("btn_home", "Clock", "mdi:clock-outline")),
	)
	return addonapi.Canvas("puzzle", "opensans", slots...)
}

// RenderPlay draws the play board background with selection, legal moves and last move highlighted.
func RenderPlay(p *PlayGame) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, ScreenW, ScreenH))
	fill(img, img.Bounds(), colBG)
	var targets []string
	if p.Selected != "" {
		targets = p.Game.LegalFrom(p.Selected)
	}
	drawBoard(img, PuzzleBoardX, PuzzleBoardY, PuzzleBoardSize, BoardOpts{
		Board: p.Game.Board(), Flipped: p.Flipped(), Selected: p.Selected, Targets: targets,
		LastFrom: p.LastFrom, LastTo: p.LastTo,
	})
	fill(img, image.Rect(456, 0, ScreenW, ScreenH), colPanel)
	return encodeJPEG(img, 85)
}
