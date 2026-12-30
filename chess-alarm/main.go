package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

const version = "0.2.0"

type view int

const (
	viewClock view = iota
	viewAlarms
	viewEdit
	viewPuzzle
	viewSolved
	viewPlay
)

type settings struct {
	Username    string
	PuzzleLevel string // easy, medium, hard, any
	Sound       bool
	PlayLevel   string // computer strength for Play chess: easy, medium, hard
}

type app struct {
	mu sync.Mutex
	c  *addonapi.Client

	store *Store
	set   settings

	view    view
	ringing bool
	ring    *PuzzleSession
	play    *PlayGame
	rating  string
	solvedT time.Time

	practice    *PuzzleSession
	practiceIdx int

	edit      Alarm // alarm being edited
	editIsNew bool

	replays    []Replay
	replayUser string
	replayIdx  int
	replayPly  int
	replayHold int

	bgName    string
	bgKey     string
	puzzleKey string
	sceneSig  string

	timerID  string
	timerFor time.Time

	soundStop chan struct{}
}

func defaultSettings() settings {
	return settings{PuzzleLevel: "medium", Sound: true, PlayLevel: "medium"}
}

func parseSettings(v map[string]any) settings {
	s := defaultSettings()
	if x, ok := v["chesscom_username"].(string); ok {
		s.Username = strings.TrimSpace(x)
	}
	if x, ok := v["puzzle_level"].(string); ok && x != "" {
		s.PuzzleLevel = x
	}
	if x, ok := v["alarm_sound"].(bool); ok {
		s.Sound = x
	}
	if x, ok := v["play_level"].(string); ok && x != "" {
		s.PlayLevel = x
	}
	return s
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	sock := os.Getenv("TECHO5_ADDON_API")
	if sock == "" {
		sock = os.Getenv("TECHO5_API")
	}
	if sock == "" {
		log.Fatal("TECHO5_ADDON_API not set")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if tz := os.Getenv("TZ"); tz == "" {
		if loc, err := time.LoadLocation("America/Los_Angeles"); err == nil {
			time.Local = loc
		}
	}
	log.Printf("chess-alarm %s starting", version)
	for {
		if err := run(ctx, sock); err != nil {
			log.Printf("session ended: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func rpcCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 8*time.Second)
}

func run(ctx context.Context, sock string) error {
	c, err := addonapi.Dial(ctx, sock)
	if err != nil {
		return fmt.Errorf("dial: %w", err)
	}
	defer c.Close()

	a := &app{c: c, store: loadStore(), set: defaultSettings()}
	if v, err := c.Settings(ctx); err == nil {
		a.set = parseSettings(v)
	} else {
		log.Printf("settings: %v", err)
	}
	a.replays = FamousReplays()
	log.Printf("loaded %d bundled famous games, %d bundled lichess puzzles", len(a.replays), LichessCount())

	// resume a ring interrupted by a restart
	if a.store.Ringing && a.store.RingPuzzle != nil {
		if s, err := NewPuzzleSession(*a.store.RingPuzzle); err == nil {
			a.ringing, a.ring, a.view = true, s, viewPuzzle
			a.startSound(ctx)
		}
	}

	screenCh := c.WatchScreen()
	a.syncTimer(ctx)
	a.push(ctx, true)

	go a.loadReplays(ctx)

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	lastMinute := ""
	secs := 0

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-c.Done():
			return c.Err()

		case <-tick.C:
			secs++
			now := time.Now()
			a.mu.Lock()
			ringing := a.ringing
			v := a.view
			a.mu.Unlock()
			if !ringing {
				a.checkDue(ctx, now)
			}
			if secs%30 == 0 {
				a.syncTimer(ctx)
			}
			minute := now.Format("15:04")
			switch {
			case v == viewClock && !ringing:
				a.advanceReplay()
				a.push(ctx, false)
			case minute != lastMinute:
				a.push(ctx, false)
			}
			lastMinute = minute

		case ev, ok := <-c.Events():
			if !ok {
				return c.Err()
			}
			switch ev.Event {
			case addonapi.EventTimer:
				var te addonapi.TimerEvent
				if err := ev.Decode(&te); err == nil {
					a.onTimer(ctx, te)
				}
			case addonapi.EventSettings:
				if v, err := c.Settings(ctx); err == nil {
					a.mu.Lock()
					a.set = parseSettings(v)
					a.mu.Unlock()
					go a.loadReplays(ctx)
					a.push(ctx, true)
				}
			case addonapi.EventCommand:
				var ce struct {
					Call    uint64         `json:"call"`
					Command string         `json:"command"`
					Args    map[string]any `json:"args"`
				}
				if err := ev.Decode(&ce); err == nil {
					a.onCommand(ctx, ce.Command, ce.Args)
					if ce.Call != 0 {
						_ = c.ReplyCommand(ctx, ce.Call, true, "ok")
					}
				}
			}

		case sev, ok := <-screenCh:
			if !ok {
				return c.Err()
			}
			switch sev.Event {
			case addonapi.EventTouch:
				a.onTouch(ctx, sev.Touch.ID)
			case addonapi.EventChange:
				a.onChange(ctx, sev.Change.ID, sev.Change.Value)
			case addonapi.EventBack:
				a.onTouch(ctx, "back")
			}
		}
	}
}

// ---------- replays ----------

func (a *app) loadReplays(ctx context.Context) {
	a.mu.Lock()
	user := a.set.Username
	a.mu.Unlock()
	var reps []Replay
	if user != "" {
		cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		r, err := FetchChessComGames(cctx, user, 15)
		cancel()
		if err != nil {
			log.Printf("chess.com games for %q: %v (using famous games)", user, err)
		} else {
			reps = r
		}
	}
	if len(reps) == 0 {
		reps = FamousReplays()
		user = ""
	}
	rating := ""
	if user != "" {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		if r, err := FetchChessComRating(cctx, user); err == nil {
			rating = r
		} else {
			log.Printf("chess.com rating for %q: %v", user, err)
		}
		cancel()
	}
	a.mu.Lock()
	a.rating = rating
	a.replays = reps
	a.replayUser = user
	a.replayIdx, a.replayPly = 0, 0
	a.mu.Unlock()
	log.Printf("background replays: %d games (user %q)", len(reps), user)
	a.push(ctx, true)
}

func (a *app) advanceReplay() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.replays) == 0 {
		return
	}
	r := a.replays[a.replayIdx%len(a.replays)]
	if a.replayPly >= len(r.Boards)-1 {
		a.replayHold++
		if a.replayHold >= 4 {
			a.replayHold = 0
			a.replayPly = 0
			a.replayIdx = (a.replayIdx + 1) % len(a.replays) // newest first, then backwards
		}
		return
	}
	a.replayPly++
}

// ---------- alarms and timers ----------

// syncTimer makes sure a device timer is set for the next alarm.
func (a *app) syncTimer(ctx context.Context) {
	a.mu.Lock()
	ringing := a.ringing
	_, next, ok := NextAlarm(a.store.Alarms, time.Now())
	have := a.timerID
	haveFor := a.timerFor
	a.mu.Unlock()
	if ringing {
		return
	}
	if !ok {
		if have != "" {
			_ = a.c.CancelTimer(ctx, have)
			a.mu.Lock()
			a.timerID = ""
			a.mu.Unlock()
		}
		return
	}
	if have != "" && haveFor.Equal(next) {
		// still listed?
		if ts, err := a.c.Timers(ctx); err == nil {
			for _, t := range ts {
				if t.ID == have {
					return
				}
			}
		} else {
			return
		}
	} else if have != "" {
		_ = a.c.CancelTimer(ctx, have)
	}
	d := time.Until(next)
	if d > 24*time.Hour {
		d = 24 * time.Hour
		next = time.Time{} // re-check later
	}
	if d < time.Second {
		d = time.Second
	}
	id, err := a.c.StartTimer(ctx, "Chess alarm", d.Round(time.Second))
	if err != nil {
		log.Printf("timer.start: %v", err)
		return
	}
	a.mu.Lock()
	a.timerID, a.timerFor = id, next
	a.mu.Unlock()
	log.Printf("chess alarm timer %s set for %s", id, next.Format(time.RFC3339))
}

func (a *app) onTimer(ctx context.Context, te addonapi.TimerEvent) {
	a.mu.Lock()
	mine := te.ID == a.timerID
	forAt := a.timerFor
	a.mu.Unlock()
	if !mine {
		return
	}
	log.Printf("timer %s: %s", te.ID, te.State)
	switch te.State {
	case "ringing":
		a.mu.Lock()
		a.timerID = ""
		a.mu.Unlock()
		if forAt.IsZero() || time.Now().After(forAt.Add(-90*time.Second)) {
			a.startRing(ctx, "timer")
		} else {
			a.syncTimer(ctx)
		}
	case "stopped", "canceled":
		a.mu.Lock()
		a.timerID = ""
		ringing := a.ringing
		a.mu.Unlock()
		if ringing {
			// The device's ring was stopped without solving: keep the chess alarm going.
			a.startSound(ctx)
			a.openPage(ctx)
		} else {
			a.syncTimer(ctx)
		}
	}
}

// checkDue is a fallback in case the device timer event is missed (e.g. after a daemon restart).
func (a *app) checkDue(ctx context.Context, now time.Time) {
	a.mu.Lock()
	due := false
	for _, al := range a.store.Alarms {
		if !al.Enabled || !al.onDay(now.Weekday()) {
			continue
		}
		t := time.Date(now.Year(), now.Month(), now.Day(), al.Hour, al.Minute, 0, 0, now.Location())
		if d := now.Sub(t); d >= 0 && d < 60*time.Second {
			due = true
		}
	}
	a.mu.Unlock()
	if due {
		a.startRing(ctx, "clock")
	}
}

func (a *app) choosePuzzle(ctx context.Context) Puzzle {
	today := time.Now().Format("2006-01-02")
	a.mu.Lock()
	first := a.store.LastDaily != today
	idx := a.store.LichessNext
	level := a.set.PuzzleLevel
	a.mu.Unlock()
	if first {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		p, err := FetchChessComDaily(cctx)
		cancel()
		if err == nil {
			a.mu.Lock()
			a.store.LastDaily = today
			a.mu.Unlock()
			return p
		}
		log.Printf("chess.com daily puzzle: %v (using lichess)", err)
	}
	n := LichessCount()
	for k := 0; k < n; k++ {
		p, err := LichessByIndex(idx + k)
		if err != nil {
			continue
		}
		if levelOK(level, p.Rating) || k == n-1 {
			a.mu.Lock()
			a.store.LichessNext = idx + k + 1
			a.mu.Unlock()
			return p
		}
	}
	return Puzzle{}
}

func levelOK(level string, rating int) bool {
	switch level {
	case "easy":
		return rating < 1100
	case "medium":
		return rating >= 1000 && rating < 1450
	case "hard":
		return rating >= 1400
	}
	return true
}

func (a *app) startRing(ctx context.Context, why string) {
	a.mu.Lock()
	if a.ringing {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	p := a.choosePuzzle(ctx)
	s, err := NewPuzzleSession(p)
	if err != nil {
		log.Printf("puzzle: %v", err)
		return
	}
	a.mu.Lock()
	a.ringing, a.ring, a.view = true, s, viewPuzzle
	a.store.Ringing, a.store.RingPuzzle = true, &p
	_ = a.store.save()
	a.mu.Unlock()
	log.Printf("chess alarm ringing (%s), puzzle %s (%s)", why, p.ID, p.Source)
	a.startSound(ctx)
	a.openPage(ctx)
	a.push(ctx, true)
}

func (a *app) openPage(ctx context.Context) {
	if err := a.c.OpenScreen(ctx); err != nil {
		log.Printf("screen.open: %v (the puzzle is on the clock face if Chess Alarm is the clock style, or on the Add-ons tile)", err)
	}
}

func (a *app) stopRing(ctx context.Context) {
	a.mu.Lock()
	a.ringing = false
	a.store.Ringing, a.store.RingPuzzle = false, nil
	a.store.Solved++
	_ = a.store.save()
	a.view = viewSolved
	a.solvedT = time.Now()
	a.mu.Unlock()
	a.stopSound()
	log.Printf("chess alarm solved and stopped")
	go func() {
		time.Sleep(6 * time.Second)
		a.mu.Lock()
		if a.view == viewSolved {
			a.view = viewClock
		}
		a.mu.Unlock()
		a.syncTimer(ctx)
		a.push(ctx, true)
	}()
}

func (a *app) startSound(ctx context.Context) {
	a.mu.Lock()
	if a.soundStop != nil || !a.set.Sound {
		a.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	a.soundStop = stop
	a.mu.Unlock()
	go func() {
		t := time.NewTicker(1100 * time.Millisecond)
		defer t.Stop()
		names := []string{"chime", "chime", "tick"}
		i := 0
		for {
			a.mu.Lock()
			ringing := a.ringing
			a.mu.Unlock()
			if !ringing {
				return
			}
			if err := a.c.PlaySound(ctx, names[i%len(names)]); err != nil {
				log.Printf("sound.play: %v", err)
			}
			i++
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-a.c.Done():
				return
			case <-t.C:
			}
		}
	}()
}

func (a *app) stopSound() {
	a.mu.Lock()
	if a.soundStop != nil {
		close(a.soundStop)
		a.soundStop = nil
	}
	a.mu.Unlock()
}

// ---------- commands ----------

func (a *app) onCommand(ctx context.Context, name string, args map[string]any) {
	switch name {
	case "ring":
		a.startRing(ctx, "command")
		a.openPage(ctx)
	case "show":
		a.openPage(ctx)
	case "play":
		a.openPage(ctx)
		a.mu.Lock()
		ringing := a.ringing
		a.mu.Unlock()
		if !ringing {
			a.openPlay()
		}
	}
	a.push(ctx, true)
}

// ---------- touch ----------

func (a *app) onTouch(ctx context.Context, id string) {
	log.Printf("touch %s", id)
	a.mu.Lock()
	ringing := a.ringing
	v := a.view
	a.mu.Unlock()

	if strings.HasPrefix(id, "sq_") {
		n, err := strconv.Atoi(strings.TrimPrefix(id, "sq_"))
		if err != nil || n < 0 || n > 63 {
			return
		}
		if v == viewPlay && !ringing {
			a.onPlaySquare(ctx, n)
			return
		}
		a.mu.Lock()
		var s *PuzzleSession
		if ringing {
			s = a.ring
		} else if v == viewPuzzle {
			s = a.practice
		}
		solved := false
		if s != nil {
			sq := SquareName(n/8, n%8, s.Flipped)
			solved = s.Tap(sq)
		}
		a.mu.Unlock()
		if solved {
			if ringing {
				a.stopRing(ctx)
			} else {
				a.mu.Lock()
				a.store.Solved++
				_ = a.store.save()
				a.mu.Unlock()
				_ = a.c.PlaySound(ctx, "done")
			}
		}
		a.push(ctx, true)
		return
	}

	if strings.HasPrefix(id, "play_") && !ringing {
		if a.onPlayButton(ctx, id) {
			return
		}
	}

	switch id {
	case "btn_play":
		if ringing {
			return
		}
		a.openPlay()
	case "btn_home":
		a.mu.Lock()
		if !ringing {
			a.view = viewClock
		}
		a.mu.Unlock()
	case "btn_puzzles":
		if ringing {
			return
		}
		a.nextPractice(ctx, false)
	case "btn_next":
		a.nextPractice(ctx, true)
	case "btn_retry":
		a.mu.Lock()
		if ringing && a.ring != nil {
			a.ring.Retry()
		} else if a.practice != nil {
			a.practice.Retry()
		}
		a.mu.Unlock()
	case "btn_solution":
		if ringing {
			return
		}
		a.mu.Lock()
		if a.practice != nil {
			a.practice.ShowSolution()
		}
		a.mu.Unlock()
	case "btn_alarms", "btn_clock_alarm":
		if ringing {
			return
		}
		a.mu.Lock()
		a.view = viewAlarms
		a.mu.Unlock()
	case "btn_set":
		if ringing {
			return
		}
		a.mu.Lock()
		next := time.Now().Add(8 * time.Hour)
		a.edit = Alarm{Hour: 7, Minute: 0, Enabled: true}
		_ = next
		a.editIsNew = true
		a.view = viewEdit
		a.mu.Unlock()
	case "btn_save":
		a.mu.Lock()
		if a.editIsNew {
			a.edit.ID = a.store.NextID
			a.store.NextID++
			a.store.Alarms = append(a.store.Alarms, a.edit)
		} else {
			for i := range a.store.Alarms {
				if a.store.Alarms[i].ID == a.edit.ID {
					a.store.Alarms[i] = a.edit
				}
			}
		}
		_ = a.store.save()
		a.view = viewAlarms
		a.mu.Unlock()
		a.resync(ctx)
	case "btn_delete":
		a.mu.Lock()
		if !a.editIsNew {
			var keep []Alarm
			for _, al := range a.store.Alarms {
				if al.ID != a.edit.ID {
					keep = append(keep, al)
				}
			}
			a.store.Alarms = keep
			_ = a.store.save()
		}
		a.view = viewAlarms
		a.mu.Unlock()
		a.resync(ctx)
	case "btn_cancel", "back":
		a.mu.Lock()
		if !ringing {
			if a.view == viewEdit {
				a.view = viewAlarms
			} else {
				a.view = viewClock
			}
		}
		a.mu.Unlock()
	case "tog_enabled":
		a.mu.Lock()
		a.edit.Enabled = !a.edit.Enabled
		a.mu.Unlock()
	case "rep_daily":
		a.mu.Lock()
		a.edit.Days = nil
		a.mu.Unlock()
	case "rep_weekdays":
		a.mu.Lock()
		a.edit.Days = []int{1, 2, 3, 4, 5}
		a.mu.Unlock()
	case "rep_weekends":
		a.mu.Lock()
		a.edit.Days = []int{0, 6}
		a.mu.Unlock()
	case "btn_test_alarm":
		// practice the alarm flow without waiting
	default:
		if strings.HasPrefix(id, "alarm_") {
			n, err := strconv.Atoi(strings.TrimPrefix(id, "alarm_"))
			if err == nil {
				a.mu.Lock()
				for _, al := range a.store.Alarms {
					if al.ID == n {
						a.edit = al
						a.editIsNew = false
						a.view = viewEdit
					}
				}
				a.mu.Unlock()
			}
		} else if strings.HasPrefix(id, "toggle_") {
			n, err := strconv.Atoi(strings.TrimPrefix(id, "toggle_"))
			if err == nil {
				a.mu.Lock()
				for i := range a.store.Alarms {
					if a.store.Alarms[i].ID == n {
						a.store.Alarms[i].Enabled = !a.store.Alarms[i].Enabled
					}
				}
				_ = a.store.save()
				a.mu.Unlock()
				a.resync(ctx)
			}
		}
	}
	a.push(ctx, true)
}

func (a *app) resync(ctx context.Context) {
	a.mu.Lock()
	id := a.timerID
	a.timerID = ""
	a.mu.Unlock()
	if id != "" {
		_ = a.c.CancelTimer(ctx, id)
	}
	a.syncTimer(ctx)
}

func (a *app) nextPractice(ctx context.Context, advance bool) {
	a.mu.Lock()
	if a.practice == nil || advance || a.practice.Solved {
		a.practiceIdx++
	}
	idx := a.practiceIdx
	level := a.set.PuzzleLevel
	a.mu.Unlock()
	n := LichessCount()
	var p Puzzle
	for k := 0; k < n; k++ {
		q, err := LichessByIndex(idx*7 + k)
		if err == nil && (levelOK(level, q.Rating) || k == n-1) {
			p = q
			break
		}
	}
	s, err := NewPuzzleSession(p)
	if err != nil {
		return
	}
	a.mu.Lock()
	a.practice = s
	a.view = viewPuzzle
	a.mu.Unlock()
}

func (a *app) onChange(ctx context.Context, id string, val any) {
	num := func() int {
		switch x := val.(type) {
		case float64:
			return int(x)
		case int:
			return x
		}
		return 0
	}
	a.mu.Lock()
	switch id {
	case "step_hour":
		a.edit.Hour = ((num() % 24) + 24) % 24
	case "step_min":
		a.edit.Minute = ((num() % 60) + 60) % 60
	}
	a.mu.Unlock()
	a.push(ctx, true)
}
