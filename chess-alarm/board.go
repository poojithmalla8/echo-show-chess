package main

import "github.com/notnil/chess"

func boardOfPosition(p *chess.Position) [64]byte {
	var b [64]byte
	bd := p.Board()
	for i := 0; i < 64; i++ {
		file := i % 8
		rank := i / 8
		sq := chess.Square((7-rank)*8 + file)
		b[i] = pieceLetter(bd.Piece(sq))
	}
	return b
}
