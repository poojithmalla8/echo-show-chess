package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

const (
	colText   = "#f1f1f0"
	colDim    = "#b9b6b2"
	colGreenT = "#a3d160"
	colAmberT = "#f0b429"
)

func text(s, size, align string, bold bool, maxLines int) addonapi.Block {
	return addonapi.Block{Type: addonapi.BlockText, Text: s, Size: size, Align: align, Bold: bold, MaxLines: maxLines}
}

func button(id, label, icon string) addonapi.Block {
	return addonapi.Block{Type: addonapi.BlockButton, ID: id, Label: label, Icon: icon}
}

func chip(id, label, icon string, sel bool) addonapi.Block {
	return addonapi.Block{Type: addonapi.BlockChip, ID: id, Label: label, Icon: icon, Selected: sel}
}

func fptr(f float64) *float64 { return &f }

func formatClock(t time.Time) (string, string) {
	return t.Format("3:04"), t.Format("PM")
}

func (a *app) nextAlarmText(now time.Time) string {
	al, t, ok := NextAlarm(a.store.Alarms, now)
	if !ok {
		return "No alarm set"
	}
	day := ""
	if t.Day() != now.Day() {
		if t.Day() == now.AddDate(0, 0, 1).Day() {
			day = "Tomorrow "
		} else {
			day = t.Format("Mon") + " "
		}
	}
	return "Alarm " + day + al.TimeText()
}

// build returns the scene, the background image name and key.
func (a *app) build(now time.Time) (addonapi.Block, string, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.view == viewSolved:
		return a.solvedScene(), "plain", "plain"
	case a.ringing && a.ring != nil:
		return a.puzzleScene(a.ring, true), "puzzle", a.puzzleImageKey(a.ring)
	case a.view == viewPuzzle && a.practice != nil:
		return a.puzzleScene(a.practice, false), "puzzle", a.puzzleImageKey(a.practice)
	case a.view == viewAlarms:
		return a.alarmsScene(now), "plain", "plain"
	case a.view == viewEdit:
		return a.editScene(), "plain", "plain"
	case a.view == viewPlay && a.play != nil:
		return a.playScene(), "puzzle", a.playImageKey()
	}
	return a.clockScene(now), "clock", a.clockImageKey()
}

func (a *app) clockImageKey() string {
	if len(a.replays) == 0 {
		return "clock|none"
	}
	return fmt.Sprintf("clock|%d|%d|%d", len(a.replays), a.replayIdx, a.replayPly)
}

func (a *app) puzzleImageKey(s *PuzzleSession) string {
	return fmt.Sprintf("puzzle|%s|%s|%s|%s|%s|%t", s.P.ID, s.Game.FEN(), s.Selected, s.LastFrom, s.LastTo, s.Solved)
}

func (a *app) clockScene(now time.Time) addonapi.Block {
	hm, ap := formatClock(now)
	sub := a.nextAlarmText(now)
	replay := ""
	if len(a.replays) > 0 {
		replay = a.replays[a.replayIdx%len(a.replays)].Label
	}
	src := "Famous games"
	if a.replayUser != "" {
		src = a.replayUser + "'s games"
	}
	enabled := false
	for _, al := range a.store.Alarms {
		enabled = enabled || al.Enabled
	}
	slots := []addonapi.Slot{
		addonapi.CanvasSlot("time", 0.20, 0.20, 0.60, 0.30, text(hm, "title", "center", true, 1), colText),
		addonapi.CanvasSlot("ampm", 0.70, 0.30, 0.12, 0.12, text(ap, "body", "start", true, 1), colDim),
		addonapi.CanvasSlot("date", 0.20, 0.50, 0.60, 0.08, text(now.Format("Monday, January 2"), "body", "center", false, 1), colText),
		addonapi.CanvasSlot("next", 0.20, 0.585, 0.60, 0.08, text(sub, "body", "center", true, 1), colGreenT),
		addonapi.CanvasSlot("replay", 0.10, 0.675, 0.80, 0.07, text(src+": "+replay, "small", "center", false, 1), colDim),
		addonapi.CanvasSlot("btn_puzzles", 0.02, 0.80, 0.23, 0.15, button("btn_puzzles", "Puzzles", "mdi:chess-knight")),
		addonapi.CanvasSlot("btn_play", 0.265, 0.80, 0.23, 0.15, button("btn_play", "Play chess", "mdi:chess-queen")),
		addonapi.CanvasSlot("btn_alarms", 0.51, 0.80, 0.23, 0.15, button("btn_alarms", "Alarms", "mdi:alarm")),
		addonapi.CanvasSlot("btn_set", 0.755, 0.80, 0.225, 0.15, chip("btn_set", "Set alarm", "mdi:alarm-plus", enabled)),
	}
	return addonapi.Canvas("clock", "opensans", slots...)
}

func (a *app) puzzleScene(s *PuzzleSession, ringing bool) addonapi.Block {
	var slots []addonapi.Slot
	cell := float64(PuzzleBoardSize) / 8
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			id := fmt.Sprintf("sq_%d", row*8+col)
			x := (float64(PuzzleBoardX) + float64(col)*cell) / ScreenW
			y := (float64(PuzzleBoardY) + float64(row)*cell) / ScreenH
			slots = append(slots, addonapi.CanvasSlot(id, x, y, cell/ScreenW, cell/ScreenH,
				addonapi.Block{Type: addonapi.BlockButton, ID: id, Label: squareLabel(s, row, col)}))
		}
	}
	const px, pw = 0.53, 0.44
	title := "Chess puzzle"
	titleCol := colGreenT
	if ringing {
		title = "ALARM - solve to stop"
		titleCol = colAmberT
	} else if s.Solved {
		title = "Solved!"
	}
	src := "Lichess puzzle"
	if s.P.Source == "chess.com daily" {
		src = "Chess.com daily puzzle"
	}
	if s.P.Rating > 0 {
		src += fmt.Sprintf(" - rating %d", s.P.Rating)
	}
	msg := s.Msg
	if s.Solved && !ringing {
		msg = "Solved! Tap Next for another."
	}
	slots = append(slots,
		addonapi.CanvasSlot("p_title", px, 0.15, pw, 0.12, text(title, "title", "start", true, 1), titleCol),
		addonapi.CanvasSlot("p_src", px, 0.28, pw, 0.08, text(src, "small", "start", false, 1), colDim),
		addonapi.CanvasSlot("p_msg", px, 0.37, pw, 0.12, text(msg, "body", "start", true, 2), colText),
	)
	if ringing {
		slots = append(slots,
			addonapi.CanvasSlot("p_hint", px, 0.50, pw, 0.24, text("Tap a piece, then where it goes. The alarm stops only when the puzzle is solved.", "small", "start", false, 4), colDim),
			addonapi.CanvasSlot("btn_retry", px, 0.78, 0.21, 0.15, button("btn_retry", "Retry", "mdi:refresh")),
			addonapi.CanvasSlot("p_mist", px+0.23, 0.80, 0.22, 0.10, text(fmt.Sprintf("Misses: %d", s.Mistakes), "small", "start", false, 1), colDim),
		)
	} else {
		slots = append(slots,
			addonapi.CanvasSlot("btn_next", px, 0.60, 0.21, 0.15, button("btn_next", "Next", "mdi:skip-next")),
			addonapi.CanvasSlot("btn_retry", px+0.23, 0.60, 0.21, 0.15, button("btn_retry", "Retry", "mdi:refresh")),
			addonapi.CanvasSlot("btn_solution", px, 0.78, 0.21, 0.15, button("btn_solution", "Solution", "mdi:lightbulb-outline")),
			addonapi.CanvasSlot("btn_home", px+0.23, 0.78, 0.21, 0.15, button("btn_home", "Clock", "mdi:clock-outline")),
		)
	}
	return addonapi.Canvas("puzzle", "opensans", slots...)
}

func (a *app) solvedScene() addonapi.Block {
	slots := []addonapi.Slot{
		addonapi.CanvasSlot("s_pawn", 0.42, 0.17, 0.16, 0.24, addonapi.Block{Type: addonapi.BlockImage, Name: "pawn", Fit: "contain"}),
		addonapi.CanvasSlot("s_title", 0.10, 0.42, 0.80, 0.16, text("Good morning!", "title", "center", true, 1), colText),
		addonapi.CanvasSlot("s_sub", 0.10, 0.60, 0.80, 0.10, text("Puzzle solved. Your alarm is off.", "body", "center", false, 1), colGreenT),
	}
	return addonapi.Canvas("plain", "opensans", slots...)
}

func (a *app) alarmsScene(now time.Time) addonapi.Block {
	var items []addonapi.Block
	for _, al := range a.store.Alarms {
		state := "on"
		if !al.Enabled {
			state = "off"
		}
		items = append(items, button(fmt.Sprintf("alarm_%d", al.ID), fmt.Sprintf("%s  %s  (%s)", al.TimeText(), al.DaysText(), state), "mdi:alarm"))
	}
	if len(items) == 0 {
		items = append(items, text("No alarms yet. Tap Set alarm.", "body", "center", false, 1))
	}
	slots := []addonapi.Slot{
		addonapi.CanvasSlot("a_title", 0.04, 0.15, 0.60, 0.12, text("Alarms", "title", "start", true, 1), colText),
		addonapi.CanvasSlot("a_next", 0.04, 0.27, 0.60, 0.08, text(a.nextAlarmText(now), "small", "start", false, 1), colGreenT),
		addonapi.CanvasSlot("a_list", 0.04, 0.36, 0.92, 0.41, addonapi.Block{Type: addonapi.BlockList, Sections: []addonapi.Section{{Items: items}}}),
		addonapi.CanvasSlot("btn_set", 0.04, 0.80, 0.28, 0.15, button("btn_set", "Set alarm", "mdi:alarm-plus")),
		addonapi.CanvasSlot("btn_home", 0.68, 0.80, 0.28, 0.15, button("btn_home", "Clock", "mdi:clock-outline")),
	}
	// toggles beside? list items are buttons that open the editor, where the alarm can be turned on/off.
	return addonapi.Canvas("plain", "opensans", slots...)
}

func (a *app) editScene() addonapi.Block {
	e := a.edit
	title := "Edit alarm"
	if a.editIsNew {
		title = "Set alarm"
	}
	days := e.DaysText()
	daily := len(e.Days) == 0
	wd := days == "Weekdays"
	we := days == "Weekends"
	step := func(id, label string, v, min, max float64) addonapi.Block {
		val := v
		return addonapi.Block{Type: addonapi.BlockStepper, ID: id, Label: label, Value: &val, Min: fptr(min), Max: fptr(max), Step: fptr(1)}
	}
	slots := []addonapi.Slot{
		addonapi.CanvasSlot("e_title", 0.04, 0.15, 0.50, 0.12, text(title+": "+e.TimeText(), "title", "start", true, 1), colText),
		addonapi.CanvasSlot("tog_enabled", 0.56, 0.15, 0.30, 0.12, chip("tog_enabled", map[bool]string{true: "Alarm on", false: "Alarm off"}[e.Enabled], "mdi:alarm", e.Enabled)),
		addonapi.CanvasSlot("step_hour", 0.04, 0.31, 0.44, 0.14, step("step_hour", "Hour (0-23)", float64(e.Hour), 0, 23)),
		addonapi.CanvasSlot("step_min", 0.52, 0.31, 0.44, 0.14, step("step_min", "Minute", float64(e.Minute), 0, 59)),
		addonapi.CanvasSlot("rep_daily", 0.04, 0.50, 0.28, 0.13, chip("rep_daily", "Every day", "", daily)),
		addonapi.CanvasSlot("rep_weekdays", 0.36, 0.50, 0.28, 0.13, chip("rep_weekdays", "Weekdays", "", wd)),
		addonapi.CanvasSlot("rep_weekends", 0.68, 0.50, 0.28, 0.13, chip("rep_weekends", "Weekends", "", we)),
		addonapi.CanvasSlot("btn_save", 0.04, 0.78, 0.28, 0.16, button("btn_save", "Save", "mdi:content-save")),
		addonapi.CanvasSlot("btn_cancel", 0.36, 0.78, 0.28, 0.16, button("btn_cancel", "Cancel", "mdi:close")),
	}
	if !a.editIsNew {
		slots = append(slots, addonapi.CanvasSlot("btn_delete", 0.68, 0.78, 0.28, 0.16, button("btn_delete", "Delete", "mdi:delete")))
	}
	return addonapi.Canvas("plain", "opensans", slots...)
}

// push renders images if needed and sets the page scene.
func (a *app) push(ctx context.Context, force bool) {
	now := time.Now()
	scene, bg, key := a.build(now)
	sig := fmt.Sprintf("%v|%s|%s", sceneSignature(scene), bg, key)
	a.mu.Lock()
	same := sig == a.sceneSig && !force
	a.mu.Unlock()
	if same {
		return
	}
	if err := a.ensureImage(ctx, bg, key); err != nil {
		log.Printf("image %s: %v", bg, err)
	}
	cctx, cancel := rpcCtx(ctx)
	err := a.c.SetScene(cctx, addonapi.OnPage, scene)
	cancel()
	if err != nil {
		log.Printf("scene.set: %v", err)
		return
	}
	a.mu.Lock()
	a.sceneSig = sig
	a.mu.Unlock()
}

func sceneSignature(b addonapi.Block) string {
	s := fmt.Sprintf("%+v", b)
	return s
}

func (a *app) ensureImage(ctx context.Context, bg, key string) error {
	put := func(name string, b []byte) error {
		cctx, cancel := rpcCtx(ctx)
		defer cancel()
		_, err := a.c.PutImage(cctx, name, b)
		return err
	}
	a.mu.Lock()
	needStatic := a.bgName == ""
	a.mu.Unlock()
	if needStatic {
		if b, err := RenderPlainBG(); err == nil {
			_ = put("plain", b)
		}
		if b, err := assetFS.ReadFile("assets/logo_pawn.png"); err == nil {
			_ = put("pawn", b)
		}
		if b, err := assetFS.ReadFile("assets/clear.png"); err == nil {
			_ = put("clear", b)
		}
		a.mu.Lock()
		a.bgName = "ok"
		a.mu.Unlock()
	}
	switch bg {
	case "clock":
		a.mu.Lock()
		if a.bgKey == key {
			a.mu.Unlock()
			return nil
		}
		var board *[64]byte
		if len(a.replays) > 0 {
			r := a.replays[a.replayIdx%len(a.replays)]
			b := r.Boards[min(a.replayPly, len(r.Boards)-1)]
			board = &b
		}
		a.mu.Unlock()
		img, err := RenderClockBG(board)
		if err != nil {
			return err
		}
		if err := put("clock", img); err != nil {
			return err
		}
		a.mu.Lock()
		a.bgKey = key
		a.mu.Unlock()
	case "puzzle":
		a.mu.Lock()
		playView := a.view == viewPlay && !a.ringing && a.play != nil
		pg := a.play
		a.mu.Unlock()
		if playView {
			a.mu.Lock()
			same := a.puzzleKey == key
			a.mu.Unlock()
			if same {
				return nil
			}
			img, err := RenderPlay(pg)
			if err != nil {
				return err
			}
			if err := put("puzzle", img); err != nil {
				return err
			}
			a.mu.Lock()
			a.puzzleKey = key
			a.mu.Unlock()
			return nil
		}
		a.mu.Lock()
		if a.puzzleKey == key {
			a.mu.Unlock()
			return nil
		}
		var s *PuzzleSession
		if a.ringing {
			s = a.ring
		} else {
			s = a.practice
		}
		a.mu.Unlock()
		if s == nil {
			return nil
		}
		img, err := RenderPuzzle(s, "")
		if err != nil {
			return err
		}
		if err := put("puzzle", img); err != nil {
			return err
		}
		a.mu.Lock()
		a.puzzleKey = key
		a.mu.Unlock()
	}
	return nil
}

// squareLabel is what a board square's (invisible-looking) tap button says: the piece on it, or a
// middle dot for an empty square. Buttons need a label or an icon.
// squareLabel is what a board square's tap button says: the piece on it as a letter (uppercase =
// white, lowercase = black, N = knight), or a middle dot for an empty square. Buttons need a label
// or an icon, and the device's fonts have no chess piece glyphs.
func squareLabel(s *PuzzleSession, row, col int) string {
	sq := SquareName(row, col, s.Flipped)
	p := s.Game.PieceAt(sq)
	if p == '.' {
		return "·"
	}
	return string(p)
}
