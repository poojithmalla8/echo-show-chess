package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// FetchChessComRating returns a short rating line for a Chess.com user, e.g.
// "Chess.com rapid 1234", preferring rapid, then blitz, then bullet.
func FetchChessComRating(ctx context.Context, user string) (string, error) {
	b, err := httpGet(ctx, "https://api.chess.com/pub/player/"+url.PathEscape(user)+"/stats")
	if err != nil {
		return "", err
	}
	type stat struct {
		Last struct {
			Rating int `json:"rating"`
		} `json:"last"`
	}
	var st map[string]json.RawMessage
	if err := json.Unmarshal(b, &st); err != nil {
		return "", err
	}
	for _, k := range []string{"chess_rapid", "chess_blitz", "chess_bullet", "chess_daily"} {
		raw, ok := st[k]
		if !ok {
			continue
		}
		var v stat
		if json.Unmarshal(raw, &v) == nil && v.Last.Rating > 0 {
			return fmt.Sprintf("Chess.com %s %d", strings.TrimPrefix(k, "chess_"), v.Last.Rating), nil
		}
	}
	return "", fmt.Errorf("no rating for %q", user)
}
