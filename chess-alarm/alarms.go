package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Alarm is one chess alarm. Days uses Go weekday numbers (0 = Sunday). Empty = every day.
type Alarm struct {
	ID      int    `json:"id"`
	Hour    int    `json:"hour"`
	Minute  int    `json:"minute"`
	Days    []int  `json:"days"`
	Enabled bool   `json:"enabled"`
	Label   string `json:"label,omitempty"`
}

type Store struct {
	Alarms      []Alarm `json:"alarms"`
	NextID      int     `json:"next_id"`
	LastDaily   string  `json:"last_daily"`   // date (YYYY-MM-DD) the Chess.com daily puzzle was used for an alarm
	LichessNext int     `json:"lichess_next"` // rotation through the bundled puzzles
	Solved      int     `json:"solved"`
	Ringing     bool    `json:"ringing"` // persisted so a restart while ringing resumes the puzzle
	RingPuzzle  *Puzzle `json:"ring_puzzle,omitempty"`
}

func (a Alarm) TimeText() string {
	h := a.Hour
	ap := "AM"
	if h >= 12 {
		ap = "PM"
		if h > 12 {
			h -= 12
		}
	}
	if h == 0 {
		h = 12
	}
	return fmt.Sprintf("%d:%02d %s", h, a.Minute, ap)
}

var dayNames = []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

func (a Alarm) DaysText() string {
	if len(a.Days) == 0 || len(a.Days) == 7 {
		return "Every day"
	}
	d := append([]int(nil), a.Days...)
	sort.Ints(d)
	if fmt.Sprint(d) == "[1 2 3 4 5]" {
		return "Weekdays"
	}
	if fmt.Sprint(d) == "[0 6]" {
		return "Weekends"
	}
	var s []string
	for _, x := range d {
		s = append(s, dayNames[x%7])
	}
	return strings.Join(s, " ")
}

func (a Alarm) onDay(w time.Weekday) bool {
	if len(a.Days) == 0 {
		return true
	}
	for _, d := range a.Days {
		if time.Weekday(d) == w {
			return true
		}
	}
	return false
}

// NextFire returns the next time this alarm rings after now.
func (a Alarm) NextFire(now time.Time) (time.Time, bool) {
	if !a.Enabled {
		return time.Time{}, false
	}
	for i := 0; i < 8; i++ {
		d := now.AddDate(0, 0, i)
		t := time.Date(d.Year(), d.Month(), d.Day(), a.Hour, a.Minute, 0, 0, now.Location())
		if t.After(now) && a.onDay(t.Weekday()) {
			return t, true
		}
	}
	return time.Time{}, false
}

// NextAlarm returns the soonest enabled alarm and when it rings.
func NextAlarm(alarms []Alarm, now time.Time) (*Alarm, time.Time, bool) {
	var best *Alarm
	var bestT time.Time
	for i := range alarms {
		t, ok := alarms[i].NextFire(now)
		if !ok {
			continue
		}
		if best == nil || t.Before(bestT) {
			a := alarms[i]
			best, bestT = &a, t
		}
	}
	return best, bestT, best != nil
}

func stateDir() string {
	if d := os.Getenv("TECHO5_ADDON_STATE"); d != "" {
		return d
	}
	return "."
}

func loadStore() *Store {
	s := &Store{NextID: 1}
	b, err := os.ReadFile(filepath.Join(stateDir(), "chess-alarm.json"))
	if err == nil {
		_ = json.Unmarshal(b, s)
	}
	if s.NextID == 0 {
		s.NextID = 1
	}
	return s
}

func (s *Store) save() error {
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	p := filepath.Join(stateDir(), "chess-alarm.json")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
