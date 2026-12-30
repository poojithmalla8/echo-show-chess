package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Replay is one finished game, as positions to animate.
type Replay struct {
	Label  string
	Boards [][64]byte
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

const userAgent = "echo-show-chess/0.1 (https://github.com/poojithmalla8/echo-show-chess)"

func httpGet(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

func replayFromPGN(pgn, label string) (Replay, bool) {
	g, err := NewGameFromPGN(pgn)
	if err != nil {
		return Replay{}, false
	}
	var boards [][64]byte
	tmp := &Game{}
	for _, p := range g.g.Positions() {
		tmp.g = nil
		boards = append(boards, boardOfPosition(p))
	}
	if len(boards) < 6 {
		return Replay{}, false
	}
	if len(boards) > 160 {
		boards = boards[:160]
	}
	return Replay{Label: label, Boards: boards}, true
}

// FetchChessComGames returns the user's latest games, newest first (up to max).
func FetchChessComGames(ctx context.Context, user string, max int) ([]Replay, error) {
	user = strings.ToLower(strings.TrimSpace(user))
	if user == "" {
		return nil, fmt.Errorf("no username")
	}
	b, err := httpGet(ctx, "https://api.chess.com/pub/player/"+user+"/games/archives")
	if err != nil {
		return nil, err
	}
	var arch struct {
		Archives []string `json:"archives"`
	}
	if err := json.Unmarshal(b, &arch); err != nil {
		return nil, err
	}
	var out []Replay
	for i := len(arch.Archives) - 1; i >= 0 && len(out) < max && i >= len(arch.Archives)-4; i-- {
		mb, err := httpGet(ctx, arch.Archives[i])
		if err != nil {
			continue
		}
		var month struct {
			Games []struct {
				PGN   string `json:"pgn"`
				Rules string `json:"rules"`
				White struct {
					Username string `json:"username"`
				} `json:"white"`
				Black struct {
					Username string `json:"username"`
				} `json:"black"`
				EndTime int64 `json:"end_time"`
			} `json:"games"`
		}
		if err := json.Unmarshal(mb, &month); err != nil {
			continue
		}
		for j := len(month.Games) - 1; j >= 0 && len(out) < max; j-- {
			gm := month.Games[j]
			if gm.Rules != "" && gm.Rules != "chess" {
				continue
			}
			label := fmt.Sprintf("%s vs %s", gm.White.Username, gm.Black.Username)
			if gm.EndTime > 0 {
				label += " - " + time.Unix(gm.EndTime, 0).Local().Format("Jan 2")
			}
			if r, ok := replayFromPGN(gm.PGN, label); ok {
				out = append(out, r)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no games found for %s", user)
	}
	return out, nil
}

// FetchChessComDaily fetches today's Chess.com daily puzzle.
func FetchChessComDaily(ctx context.Context) (Puzzle, error) {
	b, err := httpGet(ctx, "https://api.chess.com/pub/puzzle")
	if err != nil {
		return Puzzle{}, err
	}
	return ParseChessComDaily(b)
}

// Famous games used for the background when no Chess.com username is set (or it
// cannot be reached). Well-known public games.
var famousGames = []struct{ label, moves string }{
	{"Anderssen vs Kieseritzky, 1851 (Immortal Game)", "e4 e5 f4 exf4 Bc4 Qh4+ Kf1 b5 Bxb5 Nf6 Nf3 Qh6 d3 Nh5 Nh4 Qg5 Nf5 c6 g4 Nf6 Rg1 cxb5 h4 Qg6 h5 Qg5 Qf3 Ng8 Bxf4 Qf6 Nc3 Bc5 Nd5 Qxb2 Bd6 Bxg1 e5 Qxa1+ Ke2 Na6 Nxg7+ Kd8 Qf6+ Nxf6 Be7#"},
	{"Anderssen vs Dufresne, 1852 (Evergreen Game)", "e4 e5 Nf3 Nc6 Bc4 Bc5 b4 Bxb4 c3 Ba5 d4 exd4 O-O d3 Qb3 Qf6 e5 Qg6 Re1 Nge7 Ba3 b5 Qxb5 Rb8 Qa4 Bb6 Nbd2 Bb7 Ne4 Qf5 Bxd3 Qh5 Nf6+ gxf6 exf6 Rg8 Rad1 Qxf3 Rxe7+ Nxe7 Qxd7+ Kxd7 Bf5+ Ke8 Bd7+ Kf8 Bxe7#"},
	{"Morphy vs Duke Karl / Count Isouard, 1858 (Opera Game)", "e4 e5 Nf3 d6 d4 Bg4 dxe5 Bxf3 Qxf3 dxe5 Bc4 Nf6 Qb3 Qe7 Nc3 c6 Bg5 b5 Nxb5 cxb5 Bxb5+ Nbd7 O-O-O Rd8 Rxd7 Rxd7 Rd1 Qe6 Bxd7+ Nxd7 Qb8+ Nxb8 Rd8#"},
}

func FamousReplays() []Replay {
	var out []Replay
	for _, f := range famousGames {
		pgn := "1. " + f.moves
		if r, ok := replayFromPGN(pgn, f.label); ok {
			out = append(out, r)
		}
	}
	return out
}
