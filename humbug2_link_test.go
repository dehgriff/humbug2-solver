package main

import (
	"testing"
)

func TestExtractHumbug2SnailLink(t *testing.T) {
	p := puzzle(t, "max-moves 3\nboard:\n.o.\non*\n.o.\nhumbug2-link https://humbug2.com/level/#AgAAAAAAAABIAlCYCQBIAAcDlcI\n")
	moves, err := ExtractHumbug2Solution(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(moves) != 3 || moves[0].Dir != Left || moves[1].Dir != Right || moves[2].Dir != Right {
		t.Fatalf("unexpected moves: %v", moves)
	}
}

func TestExtractHumbug2TwoSnailOrder(t *testing.T) {
	for _, tc := range []struct {
		url   string
		first Pos
	}{
		{"AgAAAAAAAAAEwEoSJEiUJgAAAHS0AA", Pos{0, 0}},
		{"AgAAAAAAAAAEwEoSJEiUJgAAAGg6QA", Pos{0, 6}},
	} {
		p := puzzle(t, "max-moves 2\nboard:\nn*ooo*n\nhumbug2-link https://humbug2.com/level/#"+tc.url+"\n")
		moves, err := ExtractHumbug2Solution(p)
		if err != nil {
			t.Fatal(err)
		}
		if len(moves) != 2 || moves[0].From != tc.first {
			t.Fatalf("unexpected moves: %v", moves)
		}
	}
}

func TestExtractHumbug2S146Link(t *testing.T) {
	input := "max-moves 22\nboard:\n..ooo\n.oot2o\no2xfxoo\notfqfto\nooxfx2o\n.o2too\n..ooo\neggs:\negg 3 4\negg 4 3\negg 4 5\negg 5 4\nhumbug2-link https://humbug2.com/level/#AgKAAkSJASJEzEpSCRKVidSxIkJEzE6k2E6kzEhIkWJ1LEpSCRKUzEiQEiRIAANpJqFZJBLFRcDtQlk8ldOptcGxLDdIJ9_A\n"
	p := puzzle(t, input)
	moves, err := ExtractHumbug2Solution(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(moves) != 22 || moves[7].From != (Pos{2, 3}) || moves[7].Dir != Left {
		t.Fatalf("unexpected moves: %v", moves)
	}
}

func TestExtractHumbug2S146OriginalLink(t *testing.T) {
	input := "max-moves 23\nboard:\n..ooo\n.oot2o\no2xfxoo\notfqfto\nooxfx2o\n.o2too\n..ooo\neggs:\negg 3 4\negg 4 3\negg 4 5\negg 5 4\nhumbug2-link https://humbug2.com/level/#AgKAAkSJASJEzEpSCRKVidSxIkJEzE6k2E6kzEhIkWJ1LEpSCRKUzEiQEiRIAANpJqFZJBLFRRLpMDstps8p9uoNQp4frhsmwA\n"
	p := puzzle(t, input)
	moves, err := ExtractHumbug2Solution(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(moves) != 23 || moves[7].From != (Pos{3, 1}) || moves[7].Dir != Down {
		t.Fatalf("unexpected moves: %v", moves)
	}
}

func TestExtractHumbug2S151Link(t *testing.T) {
	input := "max-moves 30\nboard:\n..s\n..o\nBxoO\no11qt\nS!.x\n.!.1\n...B\nwalls:\nwall 4 1 right\neggs:\negg 4 4\negg 7 4\nhumbug2-link https://humbug2.com/level/#AgQAAVoAJQUgCwpCogTMT4ShKMSUChIsVIAkAJiAACUYr-X7eXj-YqZXSUTCfbycQ7FXylXSfTC8YylTSFHaYLA\n"
	p := puzzle(t, input)
	moves, err := ExtractHumbug2Solution(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(moves) != 30 || moves[24].From != (Pos{3, 0}) || moves[24].Dir != Right || moves[24].To != (Pos{3, 3}) {
		t.Fatalf("unexpected move 25: %v", moves)
	}
}
