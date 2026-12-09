package main

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
)

// ExtractHumbug2Solution decodes the real app's nine-bit move records. The
// link's board header is not decoded: candidate alignments and placements are
// accepted only when every move replays on the supplied puzzle and solves it.
func ExtractHumbug2Solution(p Puzzle) ([]Move, error) {
	if p.Humbug2Link == "" {
		return nil, fmt.Errorf("puzzle has no humbug2-link directive")
	}
	if p.MaxMoves <= 0 {
		return nil, fmt.Errorf("max-moves must give the link's positive solution length")
	}
	u, err := url.Parse(p.Humbug2Link)
	if err != nil || !strings.EqualFold(u.Hostname(), "humbug2.com") || u.Fragment == "" {
		return nil, fmt.Errorf("humbug2-link must be a humbug2.com URL with a fragment")
	}
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(u.Fragment, "="))
	if err != nil {
		return nil, fmt.Errorf("decode humbug2-link: %w", err)
	}
	bitLen := len(data) * 8
	moveBits := p.MaxMoves * 9
	if moveBits > bitLen {
		return nil, fmt.Errorf("link is too short for %d moves", p.MaxMoves)
	}
	startState := initialState(p)
	var result []Move
	resultRotation := 4
	for padding := 0; padding < 8; padding++ {
		startBit := bitLen - moveBits - padding
		if startBit < 0 || !zeroBits(data, startBit+moveBits, bitLen) {
			continue
		}
		codes := make([]int, p.MaxMoves)
		for i := range codes {
			codes[i] = readBits(data, startBit+i*9, 9)
		}
		firstTile := codes[0] >> 2
		for rotation := 0; rotation < 4; rotation++ {
			for _, bug := range startState.Bugs {
				if !canInitiateMove(bug) {
					continue
				}
				r, c := rotateGrid(bug.Pos.R, bug.Pos.C, rotation)
				origin := firstTile + 8*r + c
				moves, ok := replayLinkCodes(p, codes, origin, rotation)
				if !ok {
					continue
				}
				if rotation < resultRotation {
					result, resultRotation = moves, rotation
					continue
				}
				if rotation == resultRotation && !sameMoveSequence(result, moves) {
					return nil, fmt.Errorf("link has multiple valid decodings; provide a matching prefix to disambiguate")
				}
			}
		}
	}
	if result == nil {
		return nil, fmt.Errorf("link has no %d-move solution matching this board and its rules", p.MaxMoves)
	}
	return result, nil
}

func readBits(data []byte, start, width int) int {
	value := 0
	for i := 0; i < width; i++ {
		pos := start + i
		value = value<<1 | int((data[pos/8]>>uint(7-pos%8))&1)
	}
	return value
}

func zeroBits(data []byte, start, end int) bool {
	for pos := start; pos < end; pos++ {
		if (data[pos/8]>>uint(7-pos%8))&1 != 0 {
			return false
		}
	}
	return true
}

func rotateGrid(r, c, rotation int) (int, int) {
	switch rotation {
	case 1:
		return c, -r
	case 2:
		return -r, -c
	case 3:
		return -c, r
	default:
		return r, c
	}
}

func linkDirection(code, rotation int) Direction {
	app := []Direction{Left, Right, Down, Up}[code&3]
	step := deltas[app]
	for _, dir := range directions {
		d := deltas[dir]
		r, c := rotateGrid(d.R, d.C, rotation)
		if r == step.R && c == step.C {
			return dir
		}
	}
	return Up
}

func replayLinkCodes(p Puzzle, codes []int, origin, rotation int) ([]Move, bool) {
	state := initialState(p)
	moves := make([]Move, 0, len(codes))
	for i, code := range codes {
		tile := code >> 2
		index := -1
		for j, bug := range state.Bugs {
			r, c := rotateGrid(bug.Pos.R, bug.Pos.C, rotation)
			if origin-8*r-c == tile {
				if index >= 0 {
					return nil, false
				}
				index = j
			}
		}
		if index < 0 {
			return nil, false
		}
		outcome := applyMoveDetailed(p, state, index, linkDirection(code, rotation))
		if outcome.status != moveApplied {
			return nil, false
		}
		if i < len(p.Prefix) {
			prefixIndex, prefixDir, err := parseStateMove(p.Prefix[i], state)
			if err != nil || prefixIndex != index || prefixDir != outcome.move.Dir {
				return nil, false
			}
		}
		moves = append(moves, outcome.move)
		state = outcome.state
		if remainingBugCount(state) == 0 && i != len(codes)-1 {
			return nil, false
		}
	}
	return moves, remainingBugCount(state) == 0
}

func sameMoveSequence(a, b []Move) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Kind != b[i].Kind || a[i].From != b[i].From || a[i].Dir != b[i].Dir {
			return false
		}
	}
	return true
}
