package main

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"sync"
)

//go:embed assets/*.png
var assetFS embed.FS

const (
	ScreenW = 960
	ScreenH = 480
)

// Chess.com style palette.
var (
	colBG       = color.RGBA{0x26, 0x24, 0x21, 0xff}
	colLight    = color.RGBA{0xeb, 0xec, 0xd0, 0xff}
	colDark     = color.RGBA{0x77, 0x95, 0x56, 0xff}
	colPanel    = color.RGBA{0x31, 0x2e, 0x2b, 0xff}
	colGreen    = color.RGBA{0x81, 0xb6, 0x4c, 0xff}
	colSelLight = color.RGBA{0xf6, 0xf6, 0x96, 0xff}
	colSelDark  = color.RGBA{0xba, 0xca, 0x44, 0xff}
	colBad      = color.RGBA{0xe0, 0x5a, 0x47, 0xff}
)

var (
	pieceOnce sync.Once
	pieceImg  = map[byte]image.Image{}
	logoImg   image.Image
)

func loadPieces() {
	pieceOnce.Do(func() {
		for _, p := range []byte("kqrbnp") {
			for _, side := range []byte("wb") {
				name := fmt.Sprintf("assets/piece_%c%c.png", side, p)
				b, err := assetFS.ReadFile(name)
				if err != nil {
					continue
				}
				img, err := png.Decode(bytes.NewReader(b))
				if err == nil {
					k := p
					if side == 'w' {
						k = p - 32
					}
					pieceImg[k] = img
				}
			}
		}
		if b, err := assetFS.ReadFile("assets/logo_pawn.png"); err == nil {
			logoImg, _ = png.Decode(bytes.NewReader(b))
		}
	})
}

// scaleNearest draws src into dst rectangle.
func drawScaled(dst *image.RGBA, r image.Rectangle, src image.Image, alpha float64) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		sy := sb.Min.Y + (y-r.Min.Y)*sh/r.Dy()
		for x := r.Min.X; x < r.Max.X; x++ {
			sx := sb.Min.X + (x-r.Min.X)*sw/r.Dx()
			c := color.RGBAModel.Convert(src.At(sx, sy)).(color.RGBA)
			if c.A == 0 {
				continue
			}
			a := float64(c.A) / 255 * alpha
			d := dst.RGBAAt(x, y)
			blend := func(s, dd uint8) uint8 { return uint8(float64(s)*a + float64(dd)*(1-a)) }
			dst.SetRGBA(x, y, color.RGBA{blend(c.R, d.R), blend(c.G, d.G), blend(c.B, d.B), 0xff})
		}
	}
}

func fill(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(dst, r, &image.Uniform{c}, image.Point{}, draw.Src)
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	f := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.RGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 0xff}
}

// drawBoard draws a board with its top-left at (x0, y0), size px.
type BoardOpts struct {
	Board    [64]byte
	Flipped  bool
	Selected string
	Targets  []string // legal destinations of the selected piece
	LastFrom string
	LastTo   string
	Dim      float64 // 0 = normal, towards 1 = darker (background use)
	Wrong    string  // square flashed red
}

func drawBoard(dst *image.RGBA, x0, y0, size int, o BoardOpts) {
	loadPieces()
	cell := size / 8
	targets := map[string]bool{}
	for _, t := range o.Targets {
		targets[t] = true
	}
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			sq := SquareName(row, col, o.Flipped)
			dark := (row+col)%2 == 1
			c := colLight
			if dark {
				c = colDark
			}
			if sq == o.Selected || sq == o.LastFrom || sq == o.LastTo {
				if dark {
					c = colSelDark
				} else {
					c = colSelLight
				}
			}
			if sq == o.Wrong && o.Wrong != "" {
				c = colBad
			}
			if o.Dim > 0 {
				c = mix(c, colBG, o.Dim)
			}
			r := image.Rect(x0+col*cell, y0+row*cell, x0+(col+1)*cell, y0+(row+1)*cell)
			fill(dst, r, c)
			f := int(sq[0] - 'a')
			rk := int(sq[1] - '1')
			p := o.Board[(7-rk)*8+f]
			if p != '.' {
				if img, ok := pieceImg[p]; ok {
					pad := cell / 14
					drawScaled(dst, image.Rect(r.Min.X+pad, r.Min.Y+pad, r.Max.X-pad, r.Max.Y-pad), img, 1-o.Dim*0.8)
				}
			}
			if targets[sq] && o.Dim == 0 {
				// move hint dot
				cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
				rad := cell / 7
				if p != '.' {
					rad = cell / 2
				}
				dot := color.RGBA{0x40, 0x40, 0x40, 0xff}
				for y := -rad; y <= rad; y++ {
					for x := -rad; x <= rad; x++ {
						d2 := x*x + y*y
						if p != '.' {
							if d2 <= rad*rad && d2 >= (rad-cell/12)*(rad-cell/12) {
								dst.SetRGBA(cx+x, cy+y, mix(dst.RGBAAt(cx+x, cy+y), dot, 0.45))
							}
						} else if d2 <= rad*rad {
							dst.SetRGBA(cx+x, cy+y, mix(dst.RGBAAt(cx+x, cy+y), dot, 0.45))
						}
					}
				}
			}
		}
	}
}

func encodeJPEG(img image.Image, q int) ([]byte, error) {
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q})
	return buf.Bytes(), err
}

// RenderClockBG draws the clock background: a dimmed chessboard pattern across the
// screen with a replayed position in the middle, darkened so the time is readable.
func RenderClockBG(board *[64]byte) ([]byte, error) {
	loadPieces()
	img := image.NewRGBA(image.Rect(0, 0, ScreenW, ScreenH))
	fill(img, img.Bounds(), colBG)
	// pattern of 8 rows across the full width
	cell := ScreenH / 8
	cols := ScreenW/cell + 1
	for r := 0; r < 8; r++ {
		for c := 0; c < cols; c++ {
			col := colLight
			if (r+c)%2 == 1 {
				col = colDark
			}
			fill(img, image.Rect(c*cell, r*cell, (c+1)*cell, (r+1)*cell), mix(col, colBG, 0.72))
		}
	}
	if board != nil {
		size := 384
		drawBoard(img, (ScreenW-size)/2, (ScreenH-size)/2, size, BoardOpts{Board: *board, Dim: 0.45})
	}
	// vignette: darken edges a little
	if logoImg != nil {
		drawScaled(img, image.Rect(ScreenW/2-26, 22, ScreenW/2+26, 74), logoImg, 0.95)
	}
	return encodeJPEG(img, 82)
}

// PuzzleLayout describes where the interactive board sits on the puzzle screen.
const (
	PuzzleBoardX    = 0
	PuzzleBoardY    = 40 // below the status pill zone at the top of a home face
	PuzzleBoardSize = 440
)

// RenderPuzzle draws the puzzle screen background with the board on the left and a
// panel on the right.
func RenderPuzzle(s *PuzzleSession, wrong string) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, ScreenW, ScreenH))
	fill(img, img.Bounds(), colBG)
	var targets []string
	if s.Selected != "" {
		targets = s.Game.LegalFrom(s.Selected)
	}
	drawBoard(img, PuzzleBoardX, PuzzleBoardY, PuzzleBoardSize, BoardOpts{
		Board: s.Game.Board(), Flipped: s.Flipped, Selected: s.Selected, Targets: targets,
		LastFrom: s.LastFrom, LastTo: s.LastTo, Wrong: wrong,
	})
	// right panel
	fill(img, image.Rect(456, 0, ScreenW, ScreenH), colPanel)
	return encodeJPEG(img, 85)
}

// RenderPlainBG is a flat Chess.com-dark background for list screens.
func RenderPlainBG() ([]byte, error) {
	loadPieces()
	img := image.NewRGBA(image.Rect(0, 0, ScreenW, ScreenH))
	fill(img, img.Bounds(), colBG)
	cell := ScreenH / 8
	cols := ScreenW/cell + 1
	for r := 0; r < 8; r++ {
		for c := 0; c < cols; c++ {
			col := colLight
			if (r+c)%2 == 1 {
				col = colDark
			}
			fill(img, image.Rect(c*cell, r*cell, (c+1)*cell, (r+1)*cell), mix(col, colBG, 0.86))
		}
	}
	return encodeJPEG(img, 82)
}
