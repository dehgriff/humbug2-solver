package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func puzzle(t *testing.T, text string) Puzzle {
	t.Helper()
	p, err := ParsePuzzle(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLadybirdShortestSolution(t *testing.T) {
	p := puzzle(t, "max-moves 3\n..........\n..........\n..lo*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	m, ok := Solve(p)
	if !ok || len(m) != 1 || m[0].Dir != Right {
		t.Fatalf("got ok=%v moves=%v", ok, m)
	}
}

func TestSolveReportsBreadthFirstDepths(t *testing.T) {
	p := puzzle(t, "max-moves 2\n..........\n..........\n..n*n*....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	start := State{Bugs: append([]Bug(nil), p.Bugs...), Stars: p.Stars, Walls: p.Walls}
	canonicalize(&start)
	var progress []SearchProgress
	moves, ok := solveBFS(p, start, func(update SearchProgress) {
		progress = append(progress, update)
	})
	if !ok || len(moves) != 2 {
		t.Fatalf("got ok=%v moves=%v", ok, moves)
	}
	if len(progress) != 2 || progress[0].Algorithm != "bfs" || progress[0].Depth != 0 || progress[0].States != 1 || progress[1].Depth != 1 {
		t.Fatalf("unexpected progress: %+v", progress)
	}
}

func TestSolveUsesAStarWhenBugCountIsSafeLowerBound(t *testing.T) {
	p := puzzle(t, "max-moves 2\n..........\n..........\n..n*n*....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	var progress []SearchProgress
	moves, ok := SolveWithProgress(p, func(update SearchProgress) { progress = append(progress, update) })
	if !ok || len(moves) != 2 || len(progress) == 0 || progress[0].Algorithm != "astar" || progress[0].Depth != 2 || !progress[0].LevelComplete || progress[0].WorkTotal == 0 {
		t.Fatalf("unexpected A* result: ok=%v moves=%v progress=%+v", ok, moves, progress)
	}
}

func TestSolveUsesAStarForEggPuzzle(t *testing.T) {
	p := puzzle(t, "max-moves 2\n..........\n..........\n.gn*......\n..*.......\n..........\n..........\n..........\n..........\n..........\n..........\negg 3 3\n")
	var progress []SearchProgress
	moves, ok := SolveWithProgress(p, func(update SearchProgress) { progress = append(progress, update) })
	if !ok || len(moves) != 2 || len(progress) == 0 || progress[0].Algorithm != "astar" {
		t.Fatalf("unexpected egg A* result: ok=%v moves=%v progress=%+v", ok, moves, progress)
	}
}

func TestEggOnStarContributesZeroToSearchLowerBound(t *testing.T) {
	state := State{Bugs: []Bug{
		{Kind: Snail, Pos: Pos{2, 2}, Egg: true},
		{Kind: Ladybird, Pos: Pos{3, 3}},
	}}
	state.Stars[2][2] = 1
	if got := searchLowerBound(state); got != 1 {
		t.Fatalf("got lower bound %d, want 1", got)
	}
	if got := remainingBugCount(state); got != 2 {
		t.Fatalf("egg on star must still count as an unsolved bug; got %d", got)
	}
}

func TestCaterpillarContributesZeroToSearchLowerBound(t *testing.T) {
	state := State{Bugs: []Bug{
		{Kind: Caterpillar, Pos: Pos{2, 2}},
		{Kind: Ladybird, Pos: Pos{3, 3}},
	}}
	if got := searchLowerBound(state); got != 1 {
		t.Fatalf("got lower bound %d, want 1", got)
	}
	if got := remainingBugCount(state); got != 2 {
		t.Fatalf("caterpillar must still count as an unsolved bug; got %d", got)
	}
}

func TestSearchLowerBoundUsesDistinctAlignedStars(t *testing.T) {
	state := State{Bugs: []Bug{
		{Kind: Snail, Pos: Pos{2, 0}},
		{Kind: Ladybird, Pos: Pos{2, 1}},
	}}
	state.Stars[2][4] = 1
	state.Stars[5][5] = 1
	// Only one bug can use the aligned star, so the relaxed costs are 1 + 2.
	if got := searchLowerBound(state); got != 3 {
		t.Fatalf("got lower bound %d, want 3", got)
	}

	state.Stars[2][4] = 2
	// Both bugs can now be assigned to a slot on the same row.
	if got := searchLowerBound(state); got != 2 {
		t.Fatalf("multi-star lower bound = %d, want 2", got)
	}
}

func TestSearchLowerBoundAccountsForRequiredTurn(t *testing.T) {
	state := State{Bugs: []Bug{{Kind: Snail, Pos: Pos{1, 1}}}}
	state.Stars[4][5] = 1
	if got := searchLowerBound(state); got != 2 {
		t.Fatalf("got lower bound %d, want 2", got)
	}
}

func TestSearchLowerBoundDoesNotAssignAntGroupsIndependently(t *testing.T) {
	state := State{Bugs: []Bug{
		{Kind: Ant, Pos: Pos{0, 0}},
		{Kind: Ant, Pos: Pos{1, 1}},
	}}
	state.Stars[4][5] = 1
	state.Stars[5][4] = 1
	if got := searchLowerBound(state); got != 2 {
		t.Fatalf("ant lower bound = %d, want conservative group count 2", got)
	}
}

func TestCountShortestSolutionsWithMergingAnts(t *testing.T) {
	p := puzzle(t, "max-moves 8\nboard:\naoaO\no.oX\no3oq1o\n...x.o\n...a.l\nwalls:\nwall 1 4 left\nwall 3 1 down\neggs:\negg 3 4\n")
	moves, count, ok := SolveAndCountShortest(p, SolveOptions{})
	if !ok || len(moves) != 8 || count.String() != "4" {
		t.Fatalf("merging-ant solutions: ok=%v moves=%d count=%s", ok, len(moves), count)
	}
}

func TestCountAllShortestSolutionOrders(t *testing.T) {
	p := puzzle(t, "max-moves 2\nboard:\nn*n*\n")
	moves, count, ok := SolveAndCountShortest(p, SolveOptions{})
	if !ok || len(moves) != 2 {
		t.Fatalf("got ok=%v moves=%v", ok, moves)
	}
	if got := count.String(); got != "2" {
		t.Fatalf("got %s shortest solutions, want 2", got)
	}
}

func TestCountShortestSolutionsDoesNotIncludeLongerSequences(t *testing.T) {
	p := puzzle(t, "max-moves 3\nboard:\nn*oo\n")
	moves, count, ok := SolveAndCountShortest(p, SolveOptions{})
	if !ok || len(moves) != 1 || count.String() != "1" {
		t.Fatalf("got ok=%v moves=%v count=%s", ok, moves, count)
	}
}

func TestAStarDoesNotMistakeEggOnStarForSolvedPuzzle(t *testing.T) {
	var p Puzzle
	p.MaxMoves = 1
	for c := 1; c <= 3; c++ {
		p.Terrain[2][c] = Low
	}
	start := State{Bugs: []Bug{
		{Kind: Grasshopper, Pos: Pos{2, 1}},
		{Kind: Snail, Pos: Pos{2, 2}, Egg: true},
	}}
	start.Stars[2][2], start.Stars[2][3] = 1, 1
	p.Stars = start.Stars
	canonicalize(&start)
	moves, ok := solveAStar(p, start, nil)
	if !ok || len(moves) != 1 || moves[0].Kind != Grasshopper || moves[0].Dir != Right {
		t.Fatalf("egg-on-star A* result: ok=%v moves=%v", ok, moves)
	}
}

func TestDefaultSolveUsesAStarForPushingBeetle(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..t*......\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	var progress []SearchProgress
	moves, ok := SolveWithProgress(p, func(update SearchProgress) { progress = append(progress, update) })
	if !ok || len(moves) != 1 || len(progress) == 0 || progress[0].Algorithm != "astar" {
		t.Fatalf("unexpected default Beetle search: ok=%v moves=%v progress=%+v", ok, moves, progress)
	}
}

func TestSafeSolveFallsBackToBFSForPushingBeetle(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..t*......\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	var progress []SearchProgress
	moves, ok := SolveWithOptions(p, SolveOptions{Safe: true, Progress: func(update SearchProgress) {
		progress = append(progress, update)
	}})
	if !ok || len(moves) != 1 || len(progress) == 0 || progress[0].Algorithm != "bfs" {
		t.Fatalf("unexpected safe BFS fallback: ok=%v moves=%v progress=%+v", ok, moves, progress)
	}
}

func TestSafeSolveStillUsesAStarWithoutPushingBeetle(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..n*......\n")
	var progress []SearchProgress
	moves, ok := SolveWithOptions(p, SolveOptions{Safe: true, Progress: func(update SearchProgress) {
		progress = append(progress, update)
	}})
	if !ok || len(moves) != 1 || len(progress) == 0 || progress[0].Algorithm != "astar" {
		t.Fatalf("unexpected safe non-Beetle search: ok=%v moves=%v progress=%+v", ok, moves, progress)
	}
}

func TestParseScorpionsInBoardOrder(t *testing.T) {
	p := puzzle(t, "max-moves 1\nqQn*\n")
	if len(p.Bugs) != 3 || p.Bugs[0].Kind != Scorpion || p.Bugs[0].ID != 0 || p.Bugs[0].Direction != Right || p.Bugs[1].Kind != Scorpion || p.Bugs[1].ID != 1 {
		t.Fatalf("unexpected scorpions: %+v", p.Bugs)
	}
}

func TestInitialScorpionsFaceAdjacentTargetBugs(t *testing.T) {
	p := puzzle(t, "max-moves 1\nboard:\nngq**\n.q.\n")
	state := initialState(p)
	for _, bug := range state.Bugs {
		if bug.Kind != Scorpion {
			continue
		}
		switch bug.ID {
		case 0:
			if bug.Direction != Left {
				t.Fatalf("scorpion 1 direction = %v, want left", bug.Direction)
			}
		case 1:
			if bug.Direction != Up {
				t.Fatalf("scorpion 2 direction = %v, want up", bug.Direction)
			}
		}
	}
}

func TestD33FirstMoveScorpionOrderAfterInitialFacing(t *testing.T) {
	p := puzzle(t, "max-moves 30\nboard:\noooo\nogqqo\noqooo\nooooo\n1oooo\n")
	state := initialState(p)
	grasshopper := bugAt(state.Bugs, Pos{1, 1})
	outcome := applyMoveDetailed(p, state, grasshopper, Left)
	if outcome.status != moveApplied {
		t.Fatalf("grasshopper move failed: %s", outcome.reason)
	}
	want := []uint8{0, 2, 1}
	if len(outcome.scorpionOrder) != len(want) {
		t.Fatalf("scorpion order = %v, want %v", outcome.scorpionOrder, want)
	}
	for i := range want {
		if outcome.scorpionOrder[i] != want[i] {
			t.Fatalf("scorpion order = %v, want %v", outcome.scorpionOrder, want)
		}
	}
}

func TestScorpionMovesTowardReachableBug(t *testing.T) {
	var p Puzzle
	for c := 0; c < 5; c++ {
		p.Terrain[2][c] = Low
	}
	s := State{Bugs: []Bug{{Kind: Scorpion, Pos: Pos{2, 0}, Direction: Right}, {Kind: Snail, Pos: Pos{2, 4}}}}
	if !moveScorpions(p, &s) || s.Bugs[0].Pos != (Pos{2, 1}) || s.Bugs[0].Direction != Right {
		t.Fatalf("scorpion did not move toward bug: %+v", s.Bugs)
	}
}

func TestScorpionsUseBoardPositionAfterEqualRouteDistanceAndTurn(t *testing.T) {
	var p Puzzle
	for r := 0; r < 5; r++ {
		for c := 0; c < 5; c++ {
			p.Terrain[r][c] = Low
		}
	}
	bugs := []Bug{
		{Kind: Scorpion, ID: 0, Pos: Pos{0, 2}, Direction: Down},
		{Kind: Scorpion, ID: 1, Pos: Pos{2, 1}, Direction: Right},
		{Kind: Scorpion, ID: 2, Pos: Pos{4, 2}, Direction: Up},
		{Kind: Snail, Pos: Pos{2, 2}},
	}
	order := scorpionTurnOrder(p, bugs)
	want := []byte{1, 2, 0}
	if len(order) != len(want) {
		t.Fatalf("turn order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("turn order = %v, want %v", order, want)
		}
	}
}

func TestScorpionTurnAdvantageOutranksBoardPosition(t *testing.T) {
	var p Puzzle
	for r := 0; r < 5; r++ {
		for c := 0; c < 5; c++ {
			p.Terrain[r][c] = Low
		}
	}
	bugs := []Bug{
		{Kind: Scorpion, ID: 0, Pos: Pos{0, 2}, Direction: Down},
		{Kind: Scorpion, ID: 1, Pos: Pos{4, 2}, Direction: Down},
		{Kind: Snail, Pos: Pos{2, 2}},
	}
	order := scorpionTurnOrder(p, bugs)
	if len(order) != 2 || order[0] != 0 || order[1] != 1 {
		t.Fatalf("turn order = %v, want [0 1] because facing direction outranks position", order)
	}
}

func TestS136ScorpionOnStarMovesFirstAfterMoveFive(t *testing.T) {
	data, err := os.ReadFile("puzzles/s136.puzzle")
	if err != nil {
		t.Fatal(err)
	}
	p := puzzle(t, string(data))
	state := initialState(p)
	steps := []struct {
		kind BugType
		from Pos
		dir  Direction
	}{
		{Butterfly, Pos{5, 2}, Up},
		{Beetle, Pos{3, 2}, Up},
		{Beetle, Pos{2, 2}, Down},
		{Beetle, Pos{3, 2}, Right},
		{Snail, Pos{6, 4}, Left},
	}
	for move, step := range steps {
		index := bugAt(state.Bugs, step.from)
		if index < 0 || state.Bugs[index].Kind != step.kind {
			t.Fatalf("move %d: no %s at %+v", move+1, step.kind, step.from)
		}
		outcome := applyMoveDetailed(p, state, index, step.dir)
		if outcome.status != moveApplied {
			t.Fatalf("move %d: %s", move+1, outcome.reason)
		}
		state = outcome.state
		if move == 4 && (len(outcome.scorpionOrder) == 0 || outcome.scorpionOrder[0] != 2) {
			t.Fatalf("move 5 scorpion order = %v, want scorpion 3 first", outcome.scorpionOrder)
		}
	}
	want := map[uint8]Pos{0: {4, 1}, 1: {4, 2}, 2: {3, 2}}
	for _, bug := range state.Bugs {
		if bug.Kind == Scorpion {
			if bug.Pos != want[bug.ID] {
				t.Fatalf("scorpion %d at %+v, want %+v", bug.ID+1, bug.Pos, want[bug.ID])
			}
		}
	}
}

func TestScorpionOrderUsesRemainingStars(t *testing.T) {
	var p Puzzle
	for r := 0; r < 5; r++ {
		for c := 0; c < 5; c++ {
			p.Terrain[r][c] = Low
		}
	}
	p.Stars[1][2] = 1 // This star has already been consumed in the state.
	state := State{Bugs: []Bug{
		{Kind: Scorpion, ID: 0, Pos: Pos{2, 1}, Direction: Right},
		{Kind: Scorpion, ID: 1, Pos: Pos{1, 2}, Direction: Right},
		{Kind: Snail, Pos: Pos{3, 2}},
	}}
	_, order, _ := moveScorpionsInOrder(p, &state)
	if len(order) != 2 || order[0] != 0 {
		t.Fatalf("scorpion order = %v; consumed star must not give scorpion 2 priority", order)
	}
}

func TestScorpionOrderIsRecalculatedAfterEachTurn(t *testing.T) {
	var p Puzzle
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			p.Terrain[r][c] = Low
		}
	}
	p.Trampolines[5][1] = true
	s := State{Bugs: []Bug{
		{Kind: Scorpion, ID: 0, Pos: Pos{5, 0}, Direction: Right},
		{Kind: Scorpion, ID: 1, Pos: Pos{1, 1}, Direction: Right},
		{Kind: Scorpion, ID: 2, Pos: Pos{0, 3}, Direction: Right},
		{Kind: Snail, Pos: Pos{5, 2}, Egg: true},
		{Kind: Snail, Pos: Pos{5, 3}},
	}}

	initial := scorpionTurnOrder(p, s.Bugs)
	if len(initial) != 3 || initial[0] != 2 || initial[1] != 0 || initial[2] != 1 {
		t.Fatalf("initial ranking = %v, want [2 0 1] when total route turning is considered", initial)
	}
	ok, actual, _ := moveScorpionsInOrder(p, &s)
	if !ok {
		t.Fatal("scorpion phase unexpectedly lost puzzle")
	}
	if len(actual) != 3 || actual[0] != 2 || actual[1] != 0 || actual[2] != 1 {
		t.Fatalf("dynamic order = %v, want [2 0 1] with total route turning", actual)
	}
}

func TestS36MiddleScorpionMovesAfterNearerScorpions(t *testing.T) {
	data, err := os.ReadFile("puzzles/s36.puzzle")
	if err != nil {
		t.Fatal(err)
	}
	p := puzzle(t, string(data))
	state := State{Bugs: append([]Bug(nil), p.Bugs...), Stars: p.Stars, Walls: p.Walls}
	canonicalize(&state)

	first := bugAt(state.Bugs, Pos{2, 4})
	state, _, ok := applyMove(p, state, first, Left)
	if !ok {
		t.Fatal("first cockroach move should be valid")
	}
	second := bugAt(state.Bugs, Pos{2, 2})
	state, _, ok = applyMove(p, state, second, Right)
	if !ok {
		t.Fatal("second cockroach move should be valid")
	}
	for _, bug := range state.Bugs {
		if bug.Kind == Scorpion && bug.ID == 1 {
			if bug.Pos != (Pos{4, 1}) {
				t.Fatalf("scorpion 2 should move left to (5,2), got %+v", bug)
			}
			return
		}
	}
	t.Fatal("scorpion 2 not found")
}

func TestS36ScorpionOrderIsRecalculatedUsingClearRoutes(t *testing.T) {
	data, err := os.ReadFile("puzzles/s36.puzzle")
	if err != nil {
		t.Fatal(err)
	}
	p := puzzle(t, string(data))
	state := initialState(p)
	cockroach := bugAt(state.Bugs, Pos{2, 0})
	outcome := applyMoveDetailed(p, state, cockroach, Right)
	if outcome.status != moveApplied {
		t.Fatalf("cockroach move failed: %s", outcome.reason)
	}
	want := []uint8{2, 0, 1}
	if len(outcome.scorpionOrder) != len(want) {
		t.Fatalf("scorpion order = %v, want %v", outcome.scorpionOrder, want)
	}
	for i := range want {
		if outcome.scorpionOrder[i] != want[i] {
			t.Fatalf("scorpion order = %v, want %v", outcome.scorpionOrder, want)
		}
	}
}

func TestS36ClearRouteOutranksShorterBlockedRouteOnMoveTwo(t *testing.T) {
	data, err := os.ReadFile("puzzles/s36.puzzle")
	if err != nil {
		t.Fatal(err)
	}
	p := puzzle(t, string(data))
	state := initialState(p)
	first := bugAt(state.Bugs, Pos{2, 0})
	firstOutcome := applyMoveDetailed(p, state, first, Right)
	if firstOutcome.status != moveApplied {
		t.Fatalf("first cockroach move failed: %s", firstOutcome.reason)
	}
	second := bugAt(firstOutcome.state.Bugs, Pos{2, 2})
	secondOutcome := applyMoveDetailed(p, firstOutcome.state, second, Down)
	if secondOutcome.status != moveApplied {
		t.Fatalf("second cockroach move failed: %s", secondOutcome.reason)
	}
	want := []uint8{2, 0, 1}
	if len(secondOutcome.scorpionOrder) != len(want) {
		t.Fatalf("scorpion order = %v, want %v", secondOutcome.scorpionOrder, want)
	}
	for i := range want {
		if secondOutcome.scorpionOrder[i] != want[i] {
			t.Fatalf("scorpion order = %v, want %v", secondOutcome.scorpionOrder, want)
		}
	}
}

func TestScorpionDirectionTieBreaking(t *testing.T) {
	var p Puzzle
	for r := 0; r < 5; r++ {
		for c := 0; c < 5; c++ {
			p.Terrain[r][c] = Low
		}
	}
	bugs := []Bug{
		{Kind: Scorpion, Pos: Pos{2, 2}, Direction: Down},
		{Kind: Snail, Pos: Pos{2, 0}},
		{Kind: Ladybird, Pos: Pos{0, 2}},
	}
	if dir, ok := scorpionDirection(p, bugs, 0); !ok || dir != Left {
		t.Fatalf("expected left/up tie to choose left, got %v, %v", dir, ok)
	}
	bugs[0].Direction = Up
	if dir, ok := scorpionDirection(p, bugs, 0); !ok || dir != Up {
		t.Fatalf("expected current direction to win tie, got %v, %v", dir, ok)
	}
}

func TestScorpionPrefersLeftTurnOverRightTurn(t *testing.T) {
	var p Puzzle
	for r := 0; r < 5; r++ {
		for c := 0; c < 5; c++ {
			p.Terrain[r][c] = Low
		}
	}
	bugs := []Bug{
		{Kind: Scorpion, Pos: Pos{2, 2}, Direction: Up},
		{Kind: Snail, Pos: Pos{2, 4}},
		{Kind: Ladybird, Pos: Pos{2, 0}},
	}
	if dir, ok := scorpionDirection(p, bugs, 0); !ok || dir != Left {
		t.Fatalf("expected left turn to win equal left/right paths, got %v, %v", dir, ok)
	}
}

func TestScorpionPrefersEquidistantRouteWithLessTurning(t *testing.T) {
	var p Puzzle
	for r := 0; r < 5; r++ {
		for c := 0; c < 5; c++ {
			p.Terrain[r][c] = Low
		}
	}
	bugs := []Bug{
		{Kind: Scorpion, Pos: Pos{2, 2}, Direction: Right},
		{Kind: Ladybird, Pos: Pos{1, 1}},
		{Kind: Grasshopper, Pos: Pos{4, 2}},
	}
	if dir, ok := scorpionDirection(p, bugs, 0); !ok || dir != Down {
		t.Fatalf("one-turn route should win over equally distant two-turn route, got %v, %v", dir, ok)
	}
}

func TestScorpionDoesNotReplaceBlockedPreferredRouteWithLongerRoute(t *testing.T) {
	var p Puzzle
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			p.Terrain[r][c] = Low
		}
	}
	bugs := []Bug{
		{Kind: Scorpion, ID: 0, Pos: Pos{0, 0}, Direction: Down},
		{Kind: Scorpion, ID: 1, Pos: Pos{1, 0}, Direction: Down},
		{Kind: Scorpion, ID: 2, Pos: Pos{2, 1}, Direction: Left},
		{Kind: Snail, Pos: Pos{2, 0}},
	}
	if dir, _, moves := scorpionMovePlan(p, bugs, 0); moves || dir != Down {
		t.Fatalf("preferred route should remain down but be blocked, got direction %v, moves=%v", dir, moves)
	}
}

func TestScorpionsCanFollowOneAnotherAlongOneLine(t *testing.T) {
	var p Puzzle
	for r := 0; r < 4; r++ {
		p.Terrain[r][0] = Low
	}
	state := State{Bugs: []Bug{
		{Kind: Scorpion, ID: 0, Pos: Pos{0, 0}, Direction: Down},
		{Kind: Scorpion, ID: 1, Pos: Pos{1, 0}, Direction: Down},
		{Kind: Snail, Pos: Pos{3, 0}},
	}}
	if ok, _, _ := moveScorpionsInOrder(p, &state); !ok {
		t.Fatal("scorpion phase unexpectedly lost puzzle")
	}
	for _, bug := range state.Bugs {
		if bug.Kind != Scorpion {
			continue
		}
		want := Pos{1, 0}
		if bug.ID == 1 {
			want = Pos{2, 0}
		}
		if bug.Pos != want {
			t.Fatalf("scorpion %d position = %+v, want %+v", bug.ID+1, bug.Pos, want)
		}
	}
}

func TestD41MoveFourScorpionChoosesLowerTurningRoute(t *testing.T) {
	data, err := os.ReadFile("puzzles/d41.puzzle")
	if err != nil {
		t.Fatal(err)
	}
	p := puzzle(t, string(data))
	state := initialState(p)
	steps := []struct {
		kind BugType
		from Pos
		dir  Direction
	}{
		{Grasshopper, Pos{2, 1}, Right},
		{Grasshopper, Pos{2, 2}, Right},
		{Grasshopper, Pos{2, 3}, Down},
		{Ladybird, Pos{1, 1}, Right},
	}
	var outcome moveOutcome
	for _, step := range steps {
		index := bugAt(state.Bugs, step.from)
		if index < 0 || state.Bugs[index].Kind != step.kind {
			t.Fatalf("missing %v at %+v", step.kind, step.from)
		}
		outcome = applyMoveDetailed(p, state, index, step.dir)
		if outcome.status != moveApplied {
			t.Fatalf("move from %+v failed: %s", step.from, outcome.reason)
		}
		state = outcome.state
	}
	if len(outcome.scorpionOrder) != 2 || outcome.scorpionOrder[0] != 1 || outcome.scorpionOrder[1] != 0 {
		t.Fatalf("move 4 scorpion order = %v, want [1 0]", outcome.scorpionOrder)
	}
	if index := bugAt(state.Bugs, Pos{1, 3}); index < 0 || state.Bugs[index].Kind != Scorpion || state.Bugs[index].ID != 0 || state.Bugs[index].Direction != Left {
		t.Fatalf("scorpion 1 should finish at (2,4) facing left: %+v", state.Bugs)
	}
	for _, bug := range state.Bugs {
		if bug.Kind == Scorpion && bug.ID == 1 {
			t.Fatalf("scorpion 2 should bounce toward the grasshopper and fall off: %+v", bug)
		}
	}
}

func TestScorpionTurnsToFaceTargetAfterMoving(t *testing.T) {
	var p Puzzle
	for r := 1; r <= 2; r++ {
		for c := 1; c <= 2; c++ {
			p.Terrain[r][c] = Low
		}
	}
	s := State{Bugs: []Bug{
		{Kind: Scorpion, Pos: Pos{1, 1}, Direction: Right},
		{Kind: Snail, Pos: Pos{2, 2}},
	}}
	if !moveScorpions(p, &s) {
		t.Fatal("scorpion move unexpectedly lost puzzle")
	}
	if s.Bugs[0].Pos != (Pos{1, 2}) || s.Bugs[0].Direction != Down {
		t.Fatalf("scorpion should move right then face target below: %+v", s.Bugs[0])
	}
}

func TestScorpionTurnsBackTowardTargetAfterBouncingPastIt(t *testing.T) {
	var p Puzzle
	for c := 0; c < 4; c++ {
		p.Terrain[2][c] = Low
	}
	p.Trampolines[2][1] = true
	s := State{Bugs: []Bug{
		{Kind: Scorpion, Pos: Pos{2, 0}, Direction: Right},
		{Kind: Snail, Pos: Pos{2, 2}},
	}}
	if !moveScorpions(p, &s) {
		t.Fatal("scorpion bounce unexpectedly lost puzzle")
	}
	if s.Bugs[0].Pos != (Pos{2, 3}) || s.Bugs[0].Direction != Left {
		t.Fatalf("scorpion should bounce past target then face left: %+v", s.Bugs[0])
	}
}

func TestS22ScorpionPrefersDownOverReverseTurn(t *testing.T) {
	data, err := os.ReadFile("puzzles/s22.puzzle")
	if err != nil {
		t.Fatal(err)
	}
	p := puzzle(t, string(data))
	state := State{Bugs: append([]Bug(nil), p.Bugs...), Stars: p.Stars, Walls: p.Walls}
	canonicalize(&state)
	grasshopper := bugAt(state.Bugs, Pos{5, 7})
	next, _, ok := applyMove(p, state, grasshopper, Left)
	if !ok {
		t.Fatal("grasshopper move should be valid")
	}
	for _, bug := range next.Bugs {
		if bug.Kind == Scorpion && bug.ID == 1 {
			if bug.Pos != (Pos{3, 5}) || bug.Direction != Down {
				t.Fatalf("scorpion 2 should turn down, got %+v", bug)
			}
			return
		}
	}
	t.Fatal("scorpion 2 not found")
}

func TestScorpionDirectionAndIdentityArePartOfSearchState(t *testing.T) {
	a := State{Bugs: []Bug{{Kind: Scorpion, Pos: Pos{2, 3}, Direction: Left, ID: 0}}}
	b := State{Bugs: []Bug{{Kind: Scorpion, Pos: Pos{2, 3}, Direction: Right, ID: 0}}}
	c := State{Bugs: []Bug{{Kind: Scorpion, Pos: Pos{2, 3}, Direction: Left, ID: 1}}}
	if stateKey(a) == stateKey(b) || stateKey(a) == stateKey(c) {
		t.Fatal("scorpion direction and identity must affect the search state")
	}
}

func TestScorpionKillsAdjacentBug(t *testing.T) {
	var p Puzzle
	p.Terrain[2][1], p.Terrain[2][2] = Low, Low
	s := State{Bugs: []Bug{{Kind: Scorpion, Pos: Pos{2, 1}, Direction: Right}, {Kind: Snail, Pos: Pos{2, 2}}}}
	if moveScorpions(p, &s) {
		t.Fatal("an unstunned scorpion should kill an adjacent bug")
	}
}

func TestScorpionCannotKillAdjacentBugOnDifferentLevel(t *testing.T) {
	var p Puzzle
	p.Terrain[2][1], p.Terrain[2][2] = Low, High
	s := State{Bugs: []Bug{{Kind: Scorpion, Pos: Pos{2, 1}, Direction: Right}, {Kind: Snail, Pos: Pos{2, 2}}}}
	if !moveScorpions(p, &s) {
		t.Fatal("scorpion must not kill an adjacent bug on another level")
	}
}

func TestScorpionCannotKillThroughWall(t *testing.T) {
	for _, test := range []struct {
		name     string
		scorpion Pos
		bug      Pos
	}{
		{name: "wall to right", scorpion: Pos{2, 1}, bug: Pos{2, 2}},
		{name: "wall to left", scorpion: Pos{2, 2}, bug: Pos{2, 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var p Puzzle
			p.Terrain[2][1], p.Terrain[2][2] = Low, Low
			p.Walls[2][1] = 1 << Right
			p.Walls[2][2] = 1 << Left
			s := State{Bugs: []Bug{{Kind: Scorpion, Pos: test.scorpion, Direction: Right}, {Kind: Snail, Pos: test.bug}}}
			if !moveScorpions(p, &s) {
				t.Fatal("scorpion must not kill a bug through a wall")
			}
		})
	}
}

func TestScorpionsDoNotTargetOrKillEachOther(t *testing.T) {
	var p Puzzle
	for c := 1; c <= 3; c++ {
		p.Terrain[2][c] = Low
	}
	s := State{Bugs: []Bug{
		{Kind: Scorpion, Pos: Pos{2, 1}, Direction: Right, ID: 0},
		{Kind: Scorpion, Pos: Pos{2, 2}, Direction: Left, ID: 1},
	}}
	if !moveScorpions(p, &s) || len(s.Bugs) != 2 || s.Bugs[0].Pos != (Pos{2, 1}) || s.Bugs[1].Pos != (Pos{2, 2}) {
		t.Fatalf("scorpions should ignore one another as targets: %+v", s.Bugs)
	}
}

func TestLandingOnScorpionStunsItForMove(t *testing.T) {
	var p Puzzle
	for c := 0; c < 4; c++ {
		p.Terrain[2][c] = Low
	}
	s := State{Bugs: []Bug{{Kind: Grasshopper, Pos: Pos{2, 0}}, {Kind: Scorpion, Pos: Pos{2, 1}, Direction: Right}}}
	next, _, ok := applyMove(p, s, 0, Right)
	if !ok {
		t.Fatal("landing bug should pass a stunned scorpion safely")
	}
	positions := occupancy(next.Bugs)
	if _, exists := positions[Pos{2, 1}]; !exists {
		t.Fatalf("stunned scorpion should remain in place: %+v", next.Bugs)
	}
	if _, exists := positions[Pos{2, 2}]; !exists {
		t.Fatalf("grasshopper should bounce past scorpion: %+v", next.Bugs)
	}
}

func TestHatchedScorpionActsDuringCurrentMove(t *testing.T) {
	var p Puzzle
	for c := 0; c < 4; c++ {
		p.Terrain[2][c] = Low
	}
	state := State{Bugs: []Bug{
		{Kind: Grasshopper, Pos: Pos{2, 0}},
		{Kind: Scorpion, Pos: Pos{2, 1}, Direction: Right, Egg: true},
		{Kind: Snail, Pos: Pos{2, 3}},
	}}
	outcome := applyMoveDetailed(p, state, 0, Right)
	if outcome.status != moveLost || outcome.reason != "a scorpion killed an adjacent bug" {
		t.Fatalf("newly hatched scorpion should act during the current move: %+v", outcome)
	}
}

func TestEggIsNotScorpionTarget(t *testing.T) {
	var p Puzzle
	for c := 0; c < 4; c++ {
		p.Terrain[2][c] = Low
	}
	s := State{Bugs: []Bug{{Kind: Scorpion, Pos: Pos{2, 0}, Direction: Right}, {Kind: Snail, Pos: Pos{2, 3}, Egg: true}}}
	if !moveScorpions(p, &s) || s.Bugs[0].Pos != (Pos{2, 0}) {
		t.Fatalf("scorpion should not pursue an egg: %+v", s.Bugs)
	}
}

func TestScorpionEggBlocksScorpionRoute(t *testing.T) {
	var p Puzzle
	for c := 0; c < 5; c++ {
		p.Terrain[2][c] = Low
	}
	bugs := []Bug{
		{Kind: Scorpion, Pos: Pos{2, 0}, Direction: Right},
		{Kind: Scorpion, Pos: Pos{2, 2}, Direction: Right, Egg: true},
		{Kind: Snail, Pos: Pos{2, 4}},
	}
	if dir, ok := scorpionDirection(p, bugs, 0); ok {
		t.Fatalf("scorpion egg should block the only route, got direction %v", dir)
	}
	if _, _, _, _, _, ok := scorpionTargetMetrics(p, bugs, 0); ok {
		t.Fatal("scorpion egg should also block target-distance calculation")
	}

	bugs[1].Egg = false
	if dir, ok := scorpionDirection(p, bugs, 0); !ok || dir != Right {
		t.Fatalf("hatched scorpion should permit fallback routing, got direction %v, ok=%v", dir, ok)
	}
	if _, clear, _, _, _, ok := scorpionTargetMetrics(p, bugs, 0); !ok || clear {
		t.Fatalf("route through hatched scorpion should be found as non-clear, clear=%v, ok=%v", clear, ok)
	}
}

func TestScorpionBouncesOnTrampolineAndHatchesEgg(t *testing.T) {
	var p Puzzle
	for r := 0; r < 3; r++ {
		for c := 0; c < 4; c++ {
			p.Terrain[r][c] = Low
		}
	}
	p.Trampolines[2][1] = true
	s := State{Bugs: []Bug{
		{Kind: Scorpion, Pos: Pos{2, 0}, Direction: Right},
		{Kind: Snail, Pos: Pos{2, 2}, Egg: true},
		{Kind: Ladybird, Pos: Pos{0, 1}},
	}}
	if !moveScorpions(p, &s) {
		t.Fatal("scorpion trampoline move unexpectedly lost puzzle")
	}
	if s.Bugs[0].Pos != (Pos{2, 3}) || s.Bugs[1].Egg {
		t.Fatalf("scorpion should bounce over and hatch egg: %+v", s.Bugs)
	}
}

func TestS17BeeMoveMakesScorpionApproachAcrossPerceivedTrampolinePath(t *testing.T) {
	var p Puzzle
	for c := 0; c < 4; c++ {
		p.Terrain[1][c] = Low
	}
	p.Trampolines[1][2] = true
	p.Bugs = []Bug{
		{Kind: Scorpion, Pos: Pos{1, 0}, Direction: Right},
		{Kind: Bee, Pos: Pos{1, 1}},
	}
	state := State{Bugs: append([]Bug(nil), p.Bugs...)}
	canonicalize(&state)
	bee := bugAt(state.Bugs, Pos{1, 1})
	next, _, ok := applyMove(p, state, bee, Right)
	if !ok {
		t.Fatal("bee move should be valid")
	}
	scorpion := bugAt(next.Bugs, Pos{1, 1})
	if scorpion < 0 || next.Bugs[scorpion].Kind != Scorpion {
		t.Fatalf("scorpion should move right into the bee's old square: %+v", next.Bugs)
	}
}

func TestS25FirstMoveUsesTotalRouteTurningForScorpionOrder(t *testing.T) {
	data, err := os.ReadFile("puzzles/s25.puzzle")
	if err != nil {
		t.Fatal(err)
	}
	p := puzzle(t, string(data))
	state := initialState(p)
	grasshopper := bugAt(state.Bugs, Pos{3, 4})
	outcome := applyMoveDetailed(p, state, grasshopper, Down)
	if outcome.status != moveApplied {
		t.Fatalf("grasshopper move failed: %s", outcome.reason)
	}
	wantMovingPrefix := []uint8{4, 1, 3, 2}
	if len(outcome.scorpionOrder) < len(wantMovingPrefix) {
		t.Fatalf("scorpion order = %v, want prefix %v", outcome.scorpionOrder, wantMovingPrefix)
	}
	for i, want := range wantMovingPrefix {
		if outcome.scorpionOrder[i] != want {
			t.Fatalf("scorpion order = %v, want moving prefix %v", outcome.scorpionOrder, wantMovingPrefix)
		}
	}
}

func TestS25BlockedPreferredRouteLeavesScorpionThreeStationary(t *testing.T) {
	data, err := os.ReadFile("puzzles/s25.puzzle")
	if err != nil {
		t.Fatal(err)
	}
	p := puzzle(t, string(data))
	state := initialState(p)
	butterfly := bugAt(state.Bugs, Pos{3, 6})
	first := applyMoveDetailed(p, state, butterfly, Left)
	if first.status != moveApplied {
		t.Fatalf("first butterfly move failed: %s", first.reason)
	}
	state = first.state
	before := make(map[uint8]Pos)
	for _, bug := range state.Bugs {
		if bug.Kind == Scorpion {
			before[bug.ID] = bug.Pos
		}
	}
	butterfly = bugAt(state.Bugs, Pos{3, 3})
	second := applyMoveDetailed(p, state, butterfly, Left)
	if second.status != moveApplied {
		t.Fatalf("second butterfly move failed: %s", second.reason)
	}
	state = second.state
	{
		order := second.scorpionOrder
		var moved []uint8
		for _, id := range order {
			for _, bug := range state.Bugs {
				if bug.Kind == Scorpion && bug.ID == id && bug.Pos != before[id] {
					moved = append(moved, id)
				}
			}
		}
		want := []uint8{4, 3, 1, 5, 0}
		if len(moved) != len(want) {
			t.Fatalf("moving scorpions = %v, want %v; full order %v", moved, want, order)
		}
		for i := range want {
			if moved[i] != want[i] {
				t.Fatalf("moving scorpions = %v, want %v; full order %v", moved, want, order)
			}
		}
	}
	for _, bug := range state.Bugs {
		if bug.Kind == Scorpion && bug.ID == 2 && bug.Pos != (Pos{2, 2}) {
			t.Fatalf("scorpion 3 moved to %+v, want it to remain at (3,3)", bug.Pos)
		}
	}
}

func TestPuzzleCanSolveWithScorpionRemaining(t *testing.T) {
	p := puzzle(t, "max-moves 1\nq.n*\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].Kind != Snail || moves[0].Dir != Right {
		t.Fatalf("scorpion should not count toward victory: ok=%v moves=%v", ok, moves)
	}
}

func TestSnailMovesOneSquare(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..n*......\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 {
		t.Fatalf("got ok=%v moves=%v", ok, moves)
	}
	if moves[0].Kind != Snail || moves[0].Dir != Right || moves[0].To != (Pos{2, 3}) {
		t.Fatalf("unexpected snail move: %+v", moves[0])
	}
}

func TestOneMoveConstraintPrunesBugThatDoesNotReachStar(t *testing.T) {
	unconstrained := puzzle(t, "max-moves 2\nboard:\nno*\n")
	if moves, ok := Solve(unconstrained); !ok || len(moves) != 2 {
		t.Fatalf("unconstrained puzzle should solve in two moves: ok=%v moves=%v", ok, moves)
	}

	constrained := puzzle(t, "max-moves 2\nboard:\nno*\nconstraints:\nonemove 1 1\n")
	if moves, ok := Solve(constrained); ok {
		t.Fatalf("onemove bug must reach its star on its first move: %v", moves)
	}
}

func TestOneMoveConstraintAllowsImmediateStar(t *testing.T) {
	p := puzzle(t, "max-moves 1\nboard:\nn*\nconstraints:\nonemove 1 1\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].Dir != Right {
		t.Fatalf("immediate scoring move should satisfy onemove: ok=%v moves=%v", ok, moves)
	}
}

func TestOneMoveConstraintFollowsPushedBug(t *testing.T) {
	p := puzzle(t, "max-moves 3\nboard:\ntno2\nconstraints:\nonemove 1 2\n")
	state := initialState(p)
	beetle := bugAt(state.Bugs, Pos{0, 0})
	next, _, ok := applyMove(p, state, beetle, Right)
	if !ok {
		t.Fatal("beetle push should be valid")
	}
	snail := bugAt(next.Bugs, Pos{0, 2})
	if snail < 0 || next.Bugs[snail].Kind != Snail || !next.Bugs[snail].OneMove {
		t.Fatalf("onemove constraint did not follow pushed snail: %+v", next.Bugs)
	}
	afterScore, _, ok := applyMove(p, next, snail, Right)
	if !ok || violatesMoveConstraints(p, next.Bugs[snail], afterScore) {
		t.Fatalf("pushed snail should satisfy constraint by scoring on its first own move: ok=%v bugs=%+v", ok, afterScore.Bugs)
	}
}

func TestNoLowConstraintPrunesMoveEndingOnLowPlatform(t *testing.T) {
	p := puzzle(t, "max-moves 2\nboard:\nno*\nconstraints:\nnolow 1 1\n")
	if moves, ok := Solve(p); ok {
		t.Fatalf("nolow bug must not survive a move on a low platform: %v", moves)
	}
}

func TestNoHighConstraintPrunesMoveEndingOnHighPlatform(t *testing.T) {
	p := puzzle(t, "max-moves 2\nboard:\nNO!\nconstraints:\nnohigh 1 1\n")
	if moves, ok := Solve(p); ok {
		t.Fatalf("nohigh bug must not survive a move on a high platform: %v", moves)
	}
}

func TestHeightConstraintAllowsBugToDisappearOnStar(t *testing.T) {
	for _, constraint := range []string{"nolow", "nohigh"} {
		t.Run(constraint, func(t *testing.T) {
			board := "n*"
			if constraint == "nohigh" {
				board = "N!"
			}
			p := puzzle(t, "max-moves 1\nboard:\n"+board+"\nconstraints:\n"+constraint+" 1 1\n")
			if moves, ok := Solve(p); !ok || len(moves) != 1 {
				t.Fatalf("scoring move should satisfy %s: ok=%v moves=%v", constraint, ok, moves)
			}
		})
	}
}

func TestMultipleConstraintsCanMarkSameBug(t *testing.T) {
	p := puzzle(t, "max-moves 1\nboard:\nn*\nconstraints:\nonemove 1 1\nnolow 1 1\nnohigh 1 1\n")
	bug := p.Bugs[0]
	if bug.ConstraintID == 0 || !bug.OneMove || !bug.NoLow || !bug.NoHigh {
		t.Fatalf("constraints were not combined on bug: %+v", bug)
	}
}

func TestParseOneMoveConstraintValidatesCoordinate(t *testing.T) {
	_, err := ParsePuzzle(strings.NewReader("max-moves 1\nboard:\nn*\nconstraints:\nonemove 1 2\n"))
	if err == nil || !strings.Contains(err.Error(), "does not contain a bug") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestScoreDeadline(t *testing.T) {
	base := "max-moves 2\nboard:\nno*\nconstraints:\nscore-by %d 1 1\n"
	for _, tc := range []struct {
		deadline int
		solved   bool
	}{{1, false}, {2, true}} {
		p := puzzle(t, fmt.Sprintf(base, tc.deadline))
		moves, ok := Solve(p)
		if ok != tc.solved {
			t.Fatalf("deadline %d: solved=%v moves=%v", tc.deadline, ok, moves)
		}
		if tc.solved && CountSolutionsAtDepth(p, 2, false).Sign() == 0 {
			t.Fatal("count omitted valid deadline solution")
		}
	}
}

func TestSuccessorCacheBudget(t *testing.T) {
	p := puzzle(t, "max-moves 2\nboard:\nno*\n")
	start := initialState(p)
	for _, budget := range []int64{-1, 1 << 20} {
		profile := &SearchProfile{}
		p.profile = profile
		moves, ok := solveAStar(p, start, nil, budget)
		if !ok || len(moves) != 2 {
			t.Fatalf("budget %d: ok=%v moves=%v", budget, ok, moves)
		}
		if budget < 0 && (profile.CacheEntries != 0 || profile.CacheHits != 0) {
			t.Fatalf("disabled cache was used: %+v", profile)
		}
		if budget > 0 && (profile.CacheEntries == 0 || profile.CacheHits == 0) {
			t.Fatalf("enabled cache was not reused: %+v", profile)
		}
	}
}

func TestFailureTableDominance(t *testing.T) {
	table := newFailureTable(1 << 20)
	table.add("board", 3, 5, nil)
	if !table.contains("board", 3, 5) || !table.contains("board", 4, 4) {
		t.Fatal("failed proof was not reused for a weaker request")
	}
	if table.contains("board", 2, 5) || table.contains("board", 3, 6) {
		t.Fatal("failed proof was reused for a stronger request")
	}
}

func TestFailureTablePreservesSearchResult(t *testing.T) {
	for _, input := range []string{
		"max-moves 3\nboard:\nno*\n",
		"max-moves 2\nboard:\nno*\nconstraints:\nscore-by 1 1 1\n",
		"max-moves 3\nboard:\nno*\nconstraints:\nscore-by 2 1 1\n",
		"max-moves 3\nboard:\nq.no*\nconstraints:\nscorpion-off-by 2 1 1\n",
	} {
		p := puzzle(t, input)
		start := initialState(p)
		with, withOK := solveAStar(p, start, nil, -1, 1<<20)
		without, withoutOK := solveAStar(p, start, nil, -1, -1)
		if withOK != withoutOK || len(with) != len(without) {
			t.Fatalf("failure table changed result: with=%v/%v without=%v/%v", withOK, with, withoutOK, without)
		}
	}
}

func TestKnownPrefixSearchAndCount(t *testing.T) {
	p := puzzle(t, "max-moves 2\nboard:\nno*\nprefix:\n1 n r\n")
	if len(p.Prefix) != 1 {
		t.Fatalf("parsed %d prefix moves", len(p.Prefix))
	}
	for _, safe := range []bool{false, true} {
		moves, ok := SolveWithOptions(p, SolveOptions{Safe: safe})
		if !ok || len(moves) != 2 || moves[0].From != (Pos{0, 0}) || moves[1].From != (Pos{0, 1}) {
			t.Fatalf("safe=%v: result %v/%v", safe, ok, moves)
		}
	}
	_, start, err := replayPrefix(p)
	if err != nil {
		t.Fatal(err)
	}
	if suffix, ok := solveBFSFromDepth(p, start, nil, 1); !ok || len(suffix) != 1 {
		t.Fatalf("BFS suffix: %v/%v", ok, suffix)
	}
	if count := CountSolutionsAtDepth(p, 2, false); count.Int64() != 1 {
		t.Fatalf("prefix solution count = %s", count)
	}
}

func TestKnownPrefixRejectsInvalidMove(t *testing.T) {
	_, err := ParsePuzzle(strings.NewReader("max-moves 2\nboard:\nno*\nprefix:\n1 n l\n"))
	if err == nil || !strings.Contains(err.Error(), "prefix move 1") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPushedScorpionEggKeepsInitialFacing(t *testing.T) {
	before := []Bug{{Kind: Scorpion, ID: 0, Pos: Pos{3, 3}, Direction: Right, Egg: true}}
	after := []Bug{{Kind: Scorpion, ID: 0, Pos: Pos{3, 2}, Direction: Right, Egg: true}}
	updatePushedScorpionDirections(before, after)
	if after[0].Direction != Right {
		t.Fatalf("pushed egg turned %v", after[0].Direction)
	}
	after[0].Egg = false
	updatePushedScorpionDirections(before, after)
	if after[0].Direction != Left {
		t.Fatalf("hatched scorpion did not turn with push: %v", after[0].Direction)
	}
}

func TestWritingSolutionKeepsKnownPrefix(t *testing.T) {
	content := "max-moves 2\nboard:\nno*\nprefix:\n1 n r\n"
	path := t.TempDir() + "/prefix.puzzle"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	p := puzzle(t, content)
	moves, ok := Solve(p)
	if !ok {
		t.Fatal("prefix puzzle did not solve")
	}
	if err := writePuzzleSolution(path, p, moves); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	parsed := puzzle(t, string(data))
	if len(parsed.Prefix) != 1 || len(parsed.Solution) != 2 {
		t.Fatalf("prefix or solution lost: %s", data)
	}
	if _, err := readSolution(parsed); err != nil {
		t.Fatal(err)
	}
}

func TestHatchAndScorpionDeadlinesFollowObjects(t *testing.T) {
	p := puzzle(t, "max-moves 3\nboard:\nqnof2\neggs:\negg 1 2\nconstraints:\nscorpion-off-by 2 1 1\nhatch-by 1 1 2\nscore-by 3 1 4\n")
	if len(p.Deadlines) != 3 {
		t.Fatalf("got %d deadlines", len(p.Deadlines))
	}
	start := initialState(p)
	if violatesDeadlines(p, start, 0) {
		t.Fatal("premature deadline")
	}
	if !violatesDeadlines(p, start, 1) {
		t.Fatal("egg deadline not applied")
	}
	if !violatesDeadlines(p, start, 2) {
		t.Fatal("scorpion deadline not applied")
	}
	for i := range start.Bugs {
		if start.Bugs[i].Kind == Snail {
			start.Bugs[i].Egg = false
		}
	}
	if violatesDeadlines(p, start, 1) {
		t.Fatal("hatched egg should satisfy deadline")
	}
	for i := range start.Bugs {
		if start.Bugs[i].Kind == Scorpion {
			start.Bugs = append(start.Bugs[:i], start.Bugs[i+1:]...)
			break
		}
	}
	if violatesDeadlines(p, start, 2) {
		t.Fatal("departed scorpion should satisfy deadline")
	}
}

func TestCaterpillarMovesLikeSnail(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..k*......\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].Kind != Caterpillar || moves[0].Dir != Right {
		t.Fatalf("unexpected caterpillar solution: ok=%v moves=%v", ok, moves)
	}
}

func TestBumpingCaterpillarIsValidWithoutInitiatorMoving(t *testing.T) {
	p := puzzle(t, "max-moves 2\n..........\n..........\n.nk**.....\n")
	state := State{Bugs: append([]Bug(nil), p.Bugs...), Stars: p.Stars, Walls: p.Walls}
	canonicalize(&state)
	snail := bugAt(state.Bugs, Pos{2, 1})
	next, move, ok := applyMove(p, state, snail, Right)
	if !ok || move.From != move.To {
		t.Fatalf("nudge should be valid while snail stays put: ok=%v move=%+v", ok, move)
	}
	positions := occupancy(next.Bugs)
	if _, exists := positions[Pos{2, 1}]; !exists {
		t.Fatalf("snail moved during nudge: %+v", next.Bugs)
	}
	if _, exists := positions[Pos{2, 2}]; exists || next.Stars[2][3] != 0 {
		t.Fatalf("caterpillar should move onto and consume star: bugs=%+v stars=%v", next.Bugs, next.Stars[2])
	}
}

func TestCaterpillarNudgeChainMovesOnlyLast(t *testing.T) {
	var p Puzzle
	for c := 0; c < 4; c++ {
		p.Terrain[2][c] = Low
	}
	state := State{Bugs: []Bug{
		{Kind: Snail, Pos: Pos{2, 0}},
		{Kind: Caterpillar, Pos: Pos{2, 1}},
		{Kind: Caterpillar, Pos: Pos{2, 2}},
	}}
	next, _, ok := applyMove(p, state, 0, Right)
	if !ok {
		t.Fatal("caterpillar chain nudge should be valid")
	}
	positions := occupancy(next.Bugs)
	for _, want := range []Pos{{2, 0}, {2, 1}, {2, 3}} {
		if _, exists := positions[want]; !exists {
			t.Fatalf("missing entity at %+v after chain nudge: %+v", want, next.Bugs)
		}
	}
	if _, exists := positions[Pos{2, 2}]; exists {
		t.Fatalf("middle square should be vacated: %+v", next.Bugs)
	}
}

func TestBlockedCaterpillarNudgeIsNullMove(t *testing.T) {
	var p Puzzle
	for c := 0; c < 4; c++ {
		p.Terrain[2][c] = Low
	}
	state := State{Bugs: []Bug{
		{Kind: Snail, Pos: Pos{2, 0}},
		{Kind: Caterpillar, Pos: Pos{2, 1}},
		{Kind: Caterpillar, Pos: Pos{2, 2}},
		{Kind: Puck, Pos: Pos{2, 3}},
	}}
	if _, _, ok := applyMove(p, state, 0, Right); ok {
		t.Fatal("blocked caterpillar chain should leave a null move")
	}
}

func TestLandingOnCaterpillarDoesNotNudgeIt(t *testing.T) {
	var p Puzzle
	for c := 0; c < 3; c++ {
		p.Terrain[2][c] = Low
	}
	state := State{Bugs: []Bug{{Kind: Grasshopper, Pos: Pos{2, 0}}, {Kind: Caterpillar, Pos: Pos{2, 1}}}}
	next, _, ok := applyMove(p, state, 0, Right)
	if !ok {
		t.Fatal("grasshopper should bounce on caterpillar")
	}
	positions := occupancy(next.Bugs)
	if i, exists := positions[Pos{2, 1}]; !exists || next.Bugs[i].Kind != Caterpillar {
		t.Fatalf("landed-on caterpillar was nudged: %+v", next.Bugs)
	}
	if i, exists := positions[Pos{2, 2}]; !exists || next.Bugs[i].Kind != Grasshopper {
		t.Fatalf("grasshopper did not bounce: %+v", next.Bugs)
	}
}

func TestBeetlePushTakesPrecedenceOverCaterpillarNudge(t *testing.T) {
	var p Puzzle
	for c := 0; c < 4; c++ {
		p.Terrain[2][c] = Low
	}
	state := State{Bugs: []Bug{
		{Kind: Beetle, Pos: Pos{2, 0}},
		{Kind: Caterpillar, Pos: Pos{2, 1}},
		{Kind: Caterpillar, Pos: Pos{2, 2}},
	}}
	next, _, ok := applyMove(p, state, 0, Right)
	if !ok {
		t.Fatal("beetle caterpillar push should be valid")
	}
	positions := occupancy(next.Bugs)
	for _, want := range []Pos{{2, 1}, {2, 2}, {2, 3}} {
		if _, exists := positions[want]; !exists {
			t.Fatalf("missing entity at %+v after beetle push: %+v", want, next.Bugs)
		}
	}
	if i := bugAt(next.Bugs, Pos{2, 1}); i < 0 || next.Bugs[i].Kind != Beetle {
		t.Fatalf("beetle did not move into the pushed caterpillar's square: %+v", next.Bugs)
	}
}

func TestD24BeetlePushesCaterpillarAfterFirstThreeMoves(t *testing.T) {
	data, err := os.ReadFile("puzzles/d24.puzzle")
	if err != nil {
		t.Fatal(err)
	}
	p := puzzle(t, string(data))
	state := initialState(p)
	for moveNumber, command := range []string{"n l", "k u", "t l"} {
		index, dir, err := parseStateMove(command, state)
		if err != nil {
			t.Fatalf("move %d (%s): %v", moveNumber+1, command, err)
		}
		outcome := applyMoveDetailed(p, state, index, dir)
		if outcome.status != moveApplied {
			t.Fatalf("move %d (%s) was not applied: %+v", moveNumber+1, command, outcome)
		}
		state = outcome.state
	}
	if i := bugAt(state.Bugs, Pos{0, 2}); i < 0 || state.Bugs[i].Kind != Beetle {
		t.Fatalf("beetle should finish at (1,3) after pushing left: %+v", state.Bugs)
	}
	if i := bugAt(state.Bugs, Pos{0, 3}); i >= 0 && state.Bugs[i].Kind == Beetle {
		t.Fatalf("beetle incorrectly remained at (1,4): %+v", state.Bugs)
	}
}

func TestNudgedCaterpillarCanFallAndLosePuzzle(t *testing.T) {
	var p Puzzle
	p.Terrain[2][0], p.Terrain[2][1] = Low, Low
	state := State{Bugs: []Bug{{Kind: Snail, Pos: Pos{2, 0}}, {Kind: Caterpillar, Pos: Pos{2, 1}}}}
	outcome := applyMoveDetailed(p, state, 0, Right)
	if outcome.status != moveLost || outcome.reason != "caterpillar fell off the board" {
		t.Fatalf("unexpected nudge fall: %+v", outcome)
	}
}

func TestSnailIsNonFlying(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..nO*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars}
	if _, _, ok := applyMove(p, s, 0, Right); ok {
		t.Fatal("low snail should not climb onto a high platform")
	}
}

func TestPinkLadybirdMovesThreeSquares(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..poo*....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 {
		t.Fatalf("got ok=%v moves=%v", ok, moves)
	}
	if moves[0].Kind != PinkLadybird || moves[0].Dir != Right || moves[0].To != (Pos{2, 5}) {
		t.Fatalf("unexpected Pink Ladybird move: %+v", moves[0])
	}
}

func TestGrasshopperFliesOneSquareAcrossWall(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..g*......\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 3 3 right\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 {
		t.Fatalf("got ok=%v moves=%v", ok, moves)
	}
	if moves[0].Kind != Grasshopper || moves[0].Dir != Right || moves[0].To != (Pos{2, 3}) {
		t.Fatalf("unexpected grasshopper move: %+v", moves[0])
	}
}

func TestButterflyFliesThreeSquaresAcrossWall(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n.f..*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 3 2 right\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].Kind != Butterfly || moves[0].To != (Pos{2, 4}) {
		t.Fatalf("unexpected butterfly solution: ok=%v moves=%v", ok, moves)
	}
}

func TestFlyTravelsToFirstPlatform(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n.y..*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 3 2 right\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].Kind != Fly || moves[0].To != (Pos{2, 4}) {
		t.Fatalf("unexpected fly solution: ok=%v moves=%v", ok, moves)
	}
}

func TestFlyStopsAtFirstPlatform(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n.y.o*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	next, move, ok := applyMove(p, s, 0, Right)
	if !ok || move.To != (Pos{2, 3}) || len(next.Bugs) != 1 {
		t.Fatalf("fly did not stop at first platform: ok=%v move=%+v bugs=%+v", ok, move, next.Bugs)
	}
}

func TestFlyBouncesWhenFirstPlatformIsOccupied(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n.y.u*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].To != (Pos{2, 4}) {
		t.Fatalf("fly should bounce from puck onto star: ok=%v moves=%v", ok, moves)
	}
}

func TestFlyFallsWhenNoPlatformAhead(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n.y........\n..........\n..........\n..........\n..........\n..........\n......*...\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	if _, _, ok := applyMove(p, s, 0, Right); ok {
		t.Fatal("fly should fall when no platform exists before the edge")
	}
}

func TestCockroachWalksTwoSquaresThroughWalls(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..co*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 3 3 right\nwall 3 4 right\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].Kind != Cockroach || moves[0].To != (Pos{2, 4}) {
		t.Fatalf("unexpected cockroach solution: ok=%v moves=%v", ok, moves)
	}
}

func TestCockroachStillCannotClimb(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..cO*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars}
	if _, _, ok := applyMove(p, s, 0, Right); ok {
		t.Fatal("low cockroach should not climb onto a high platform")
	}
}

func TestPushedCockroachIsBlockedByWall(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..tc*.....\n..........\n..........\n..........\n..........\n..........\n......*...\n..........\nwall 3 4 right\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	canonicalize(&s)
	var beetleIndex int
	for i, b := range s.Bugs {
		if b.Kind == Beetle {
			beetleIndex = i
		}
	}
	if _, _, ok := applyMove(p, s, beetleIndex, Right); ok {
		t.Fatal("pushed cockroach must not pass under wall")
	}
}

func TestGoldBeetleMovesTwoSquaresAndKnocksDownWalls(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..do*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 3 3 right\nwall 3 4 right\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	next, move, ok := applyMove(p, s, 0, Right)
	if !ok || move.Kind != GoldBeetle || move.To != (Pos{2, 4}) || len(next.Bugs) != 0 {
		t.Fatalf("unexpected Gold Beetle move: ok=%v move=%+v bugs=%+v", ok, move, next.Bugs)
	}
	if next.Walls[2][2] != 0 || next.Walls[2][3] != 0 || next.Walls[2][4] != 0 {
		t.Fatalf("crossed walls were not removed: %+v", next.Walls[2])
	}
}

func TestGoldBeetleDoesNotDestroyWallDuringBounce(t *testing.T) {
	p := Puzzle{}
	p.Terrain[3][2] = High
	p.Terrain[3][3] = Low
	p.Terrain[3][4] = Low
	p.Walls[3][3] |= 1 << Right
	p.Walls[3][4] |= 1 << Left
	s := State{
		Bugs:  []Bug{{Kind: GoldBeetle, Pos: Pos{3, 2}}, {Kind: Grasshopper, Pos: Pos{3, 3}}},
		Walls: p.Walls,
	}
	next, move, ok := applyMove(p, s, 0, Right)
	if !ok || move.To != (Pos{3, 4}) {
		t.Fatalf("Gold Beetle should bounce over grasshopper: ok=%v move=%+v", ok, move)
	}
	if next.Walls[3][3]&(1<<Right) == 0 || next.Walls[3][4]&(1<<Left) == 0 {
		t.Fatal("wall crossed during bounce was incorrectly destroyed")
	}
}

func TestGoldBeetleDestroysWallThenBouncesWhenDroppingOntoBug(t *testing.T) {
	p := Puzzle{}
	p.Terrain[3][2] = High
	p.Terrain[3][3] = Low
	p.Terrain[3][4] = Low
	// The first wall is crossed while walking off the high platform. The
	// second is crossed only after landing on the Grasshopper and must remain.
	p.Walls[3][2] |= 1 << Right
	p.Walls[3][3] |= 1 << Left
	p.Walls[3][3] |= 1 << Right
	p.Walls[3][4] |= 1 << Left
	s := State{
		Bugs:  []Bug{{Kind: GoldBeetle, Pos: Pos{3, 2}}, {Kind: Grasshopper, Pos: Pos{3, 3}}},
		Walls: p.Walls,
	}

	next, move, ok := applyMove(p, s, 0, Right)
	if !ok || move.To != (Pos{3, 4}) {
		t.Fatalf("Gold Beetle should destroy the wall, land on the Grasshopper, and bounce: ok=%v move=%+v", ok, move)
	}
	if hasWall(Puzzle{Walls: next.Walls}, Pos{3, 2}, Right) {
		t.Fatal("wall crossed during the walking high-to-low step was not destroyed")
	}
	if !hasWall(Puzzle{Walls: next.Walls}, Pos{3, 3}, Right) {
		t.Fatal("wall crossed during the resulting bounce was incorrectly destroyed")
	}
}

func TestGoldBeetleDestroysWallWhenBugBlocksDestination(t *testing.T) {
	for _, obstacle := range []BugType{Snail, Puck} {
		t.Run(obstacle.String(), func(t *testing.T) {
			p := Puzzle{}
			p.Terrain[2][2] = Low
			p.Terrain[2][3] = Low
			p.Walls[2][2] |= 1 << Right
			p.Walls[2][3] |= 1 << Left
			s := State{
				Bugs:  []Bug{{Kind: GoldBeetle, Pos: Pos{2, 2}}, {Kind: obstacle, Pos: Pos{2, 3}}},
				Walls: p.Walls,
			}
			next, move, ok := applyMove(p, s, 0, Right)
			if !ok || move.From != move.To || move.To != (Pos{2, 2}) {
				t.Fatalf("wall-only Gold Beetle move failed: ok=%v move=%+v", ok, move)
			}
			if hasWall(Puzzle{Walls: next.Walls}, Pos{2, 2}, Right) {
				t.Fatalf("Gold Beetle did not destroy wall in front of blocking %s", obstacle)
			}
			if len(next.Bugs) != 2 || next.Bugs[0].Pos != (Pos{2, 2}) {
				t.Fatalf("Gold Beetle should remain before obstacle: %+v", next.Bugs)
			}
		})
	}
}

func TestGoldBeetleDoesNotDestroyWallOnInaccessibleHighPlatform(t *testing.T) {
	p := Puzzle{}
	p.Terrain[2][2] = Low
	p.Terrain[2][3] = High
	p.Walls[2][2] |= 1 << Right
	p.Walls[2][3] |= 1 << Left
	s := State{Bugs: []Bug{{Kind: GoldBeetle, Pos: Pos{2, 2}}}, Walls: p.Walls}

	outcome := applyMoveDetailed(p, s, 0, Right)
	if outcome.status != moveInvalid {
		t.Fatalf("low Gold Beetle should not climb to the high platform: %+v", outcome)
	}
	if !hasWall(Puzzle{Walls: outcome.state.Walls}, Pos{2, 2}, Right) {
		t.Fatal("Gold Beetle destroyed the wall belonging to the inaccessible high platform")
	}
}

func TestGoldBeetleFallsWhenSecondSquareIsVoidAfterWall(t *testing.T) {
	p := Puzzle{}
	p.Terrain[4][2] = Low
	p.Terrain[5][2] = Low
	p.Walls[4][2] |= 1 << Down
	p.Walls[5][2] |= 1 << Up
	s := State{Bugs: []Bug{{Kind: GoldBeetle, Pos: Pos{4, 2}}}, Walls: p.Walls}
	outcome := applyMoveDetailed(p, s, 0, Down)
	if outcome.status != moveLost || outcome.reason != "gold beetle fell off the board" {
		t.Fatalf("Gold Beetle should cross the wall and fall on its second square: %+v", outcome)
	}
}

func TestGoldBeetleStaysPutWhenWallBeforeBlockedSecondSquare(t *testing.T) {
	p := Puzzle{}
	for c := 2; c <= 4; c++ {
		p.Terrain[2][c] = Low
	}
	p.Walls[2][3] |= 1 << Right
	p.Walls[2][4] |= 1 << Left
	s := State{
		Bugs:  []Bug{{Kind: GoldBeetle, Pos: Pos{2, 2}}, {Kind: Ant, Pos: Pos{2, 4}, Count: 1}},
		Walls: p.Walls,
	}
	next, move, ok := applyMove(p, s, 0, Right)
	if !ok || move.To != (Pos{2, 3}) {
		t.Fatalf("blocked two-square wall strike failed: ok=%v move=%+v", ok, move)
	}
	if hasWall(Puzzle{Walls: next.Walls}, Pos{2, 3}, Right) {
		t.Fatal("Gold Beetle did not destroy wall before blocked second square")
	}
}

func TestPushedGoldBeetleIsBlockedByWall(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..td*.....\n..........\n..........\n..........\n..........\n..........\n......*...\n..........\nwall 3 4 right\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	canonicalize(&s)
	var beetleIndex int
	for i, b := range s.Bugs {
		if b.Kind == Beetle {
			beetleIndex = i
		}
	}
	if _, _, ok := applyMove(p, s, beetleIndex, Right); ok {
		t.Fatal("pushed Gold Beetle must not pass through or destroy wall")
	}
}

func TestWallLayoutIsPartOfSearchState(t *testing.T) {
	a := State{}
	b := State{}
	b.Walls[2][3] = 1 << Right
	if stateKey(a) == stateKey(b) {
		t.Fatal("states with different remaining walls must have different keys")
	}
}

func TestLandingOnEggHatchesIt(t *testing.T) {
	p := puzzle(t, "max-moves 2\n..........\n..........\n.gn*......\n..*.......\n..........\n..........\n..........\n..........\n..........\n..........\neggs:\negg 3 3\n")
	if !p.Bugs[1].Egg {
		t.Fatal("snail was not parsed as an egg")
	}
	moves, ok := Solve(p)
	if !ok || len(moves) != 2 {
		t.Fatalf("egg puzzle: ok=%v moves=%v", ok, moves)
	}
	if moves[0].Kind != Grasshopper || moves[0].Dir != Right || moves[1].Kind != Snail || moves[1].Dir != Down {
		t.Fatalf("unexpected egg solution: %+v", moves)
	}
}

func TestEggCannotMoveBeforeHatching(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..n*......\n..........\n..........\n..........\n..........\n..........\n..........\n..........\negg 3 3\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	if _, _, ok := applyMove(p, s, 0, Right); ok {
		t.Fatal("egg initiated a move")
	}
	if _, ok := Solve(p); ok {
		t.Fatal("egg-only puzzle should not be solvable")
	}
}

func TestPushedEggRemainsAnEgg(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..tno*....\n..........\n..........\n..........\n..........\n..........\n......*...\n..........\negg 3 4\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	canonicalize(&s)
	var beetleIndex int
	for i, b := range s.Bugs {
		if b.Kind == Beetle {
			beetleIndex = i
		}
	}
	next, _, ok := applyMove(p, s, beetleIndex, Right)
	if !ok {
		t.Fatal("beetle should be able to push an egg")
	}
	found := false
	for _, b := range next.Bugs {
		if b.Kind == Snail {
			found = true
			if !b.Egg || b.Pos != (Pos{2, 4}) {
				t.Fatalf("pushed egg changed unexpectedly: %+v", b)
			}
		}
	}
	if !found {
		t.Fatal("pushed egg disappeared")
	}
}

func TestPushedEggDoesNotConsumeStar(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..tn*.....\n..........\n..........\n..........\n..........\n..........\n......*...\n..........\negg 3 4\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	canonicalize(&s)
	var beetleIndex int
	for i, b := range s.Bugs {
		if b.Kind == Beetle {
			beetleIndex = i
		}
	}
	next, _, ok := applyMove(p, s, beetleIndex, Right)
	if !ok {
		t.Fatal("beetle should push egg onto star")
	}
	star := Pos{2, 4}
	if next.Stars[star.R][star.C] != 1 {
		t.Fatal("unhatched egg consumed star")
	}
	found := false
	for _, b := range next.Bugs {
		if b.Kind == Snail && b.Pos == star && b.Egg {
			found = true
		}
	}
	if !found {
		t.Fatalf("egg did not remain on star: %+v", next.Bugs)
	}
}

func TestEggOnStarDisappearsWhenLandedOn(t *testing.T) {
	p := Puzzle{}
	for c := 1; c <= 3; c++ {
		p.Terrain[2][c] = Low
	}
	p.Stars[2][2] = 1
	s := State{Bugs: []Bug{
		{Kind: Grasshopper, Pos: Pos{2, 1}},
		{Kind: Snail, Pos: Pos{2, 2}, Egg: true},
	}, Stars: p.Stars}
	next, _, ok := applyMove(p, s, 0, Right)
	if !ok {
		t.Fatal("grasshopper should land on egg and bounce")
	}
	if next.Stars[2][2] != 0 {
		t.Fatal("hatched egg did not consume star")
	}
	if len(next.Bugs) != 1 || next.Bugs[0].Kind != Grasshopper || next.Bugs[0].Pos != (Pos{2, 3}) {
		t.Fatalf("hatched egg should disappear while landing bug continues: %+v", next.Bugs)
	}
}

func TestEggStatusIsPartOfSearchState(t *testing.T) {
	a := State{Bugs: []Bug{{Kind: Snail, Pos: Pos{2, 3}, Egg: true}}}
	b := State{Bugs: []Bug{{Kind: Snail, Pos: Pos{2, 3}}}}
	if stateKey(a) == stateKey(b) {
		t.Fatal("egg and hatched states must have different keys")
	}
}

func TestRejectEggWithoutBug(t *testing.T) {
	_, err := ParsePuzzle(strings.NewReader("max-moves 1\n..........\n..........\n..n*......\n..........\n..........\n..........\n..........\n..........\n..........\n..........\negg 1 1\n"))
	if err == nil {
		t.Fatal("expected egg-position validation error")
	}
}

func TestPuckDoesNotNeedToFinishOrConsumeStar(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..n*u.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].Kind != Snail {
		t.Fatalf("puck should not prevent victory: ok=%v moves=%v", ok, moves)
	}
}

func TestFlyingBugBouncesOnPuck(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..gu*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].To != (Pos{2, 4}) {
		t.Fatalf("grasshopper should bounce on puck: ok=%v moves=%v", ok, moves)
	}
}

func TestPuckBouncesFromTrampolineWithoutConsumingStar(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..tux*....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	canonicalize(&s)
	var beetleIndex int
	for i, b := range s.Bugs {
		if b.Kind == Beetle {
			beetleIndex = i
		}
	}
	next, _, ok := applyMove(p, s, beetleIndex, Right)
	if !ok || len(next.Bugs) != 2 {
		t.Fatalf("puck trampoline push failed: ok=%v bugs=%+v", ok, next.Bugs)
	}
	star := Pos{2, 5}
	if next.Stars[star.R][star.C] != 1 {
		t.Fatal("puck consumed a star")
	}
	found := false
	for _, b := range next.Bugs {
		if b.Kind == Puck && b.Pos == star {
			found = true
		}
	}
	if !found {
		t.Fatalf("puck did not bounce onto star: %+v", next.Bugs)
	}
}

func TestPushedPuckCanFallOffBoard(t *testing.T) {
	p := puzzle(t, "max-moves 2\n.*.....tu\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	canonicalize(&s)
	var beetleIndex int
	for i, b := range s.Bugs {
		if b.Kind == Beetle {
			beetleIndex = i
		}
	}
	next, _, ok := applyMove(p, s, beetleIndex, Right)
	if !ok || len(next.Bugs) != 1 || next.Bugs[0].Kind != Beetle || next.Bugs[0].Pos != (Pos{0, 8}) {
		t.Fatalf("puck fall should leave beetle in play: ok=%v bugs=%+v", ok, next.Bugs)
	}
}

func TestPuckCannotInitiateMove(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..n*u.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	var puckIndex int
	for i, b := range s.Bugs {
		if b.Kind == Puck {
			puckIndex = i
		}
	}
	if _, _, ok := applyMove(p, s, puckIndex, Right); ok {
		t.Fatal("puck initiated a move")
	}
}

func TestAntsCombineThenMoveAsOneGroup(t *testing.T) {
	p := puzzle(t, "max-moves 2\n..........\n..........\n..aao2\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 3 6 right\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 2 {
		t.Fatalf("combined-ant puzzle: ok=%v moves=%v", ok, moves)
	}
	if moves[0].Kind != Ant || moves[0].Count != 1 || moves[0].To != (Pos{2, 3}) {
		t.Fatalf("unexpected combining move: %+v", moves[0])
	}
	if moves[1].Kind != Ant || moves[1].Count != 2 || moves[1].To != (Pos{2, 5}) {
		t.Fatalf("combined ants did not move as one: %+v", moves[1])
	}
}

func TestThreeAntsHittingOneLeaveOneBehind(t *testing.T) {
	p := Puzzle{}
	for c := 2; c <= 4; c++ {
		p.Terrain[2][c] = Low
	}
	s := State{Bugs: []Bug{{Kind: Ant, Pos: Pos{2, 2}, Count: 3}, {Kind: Ant, Pos: Pos{2, 4}, Count: 1}}}
	next, _, ok := applyMove(p, s, 0, Right)
	if !ok || len(next.Bugs) != 2 {
		t.Fatalf("partial ant merge failed: ok=%v bugs=%+v", ok, next.Bugs)
	}
	want := map[Pos]uint8{{2, 3}: 1, {2, 4}: 3}
	for _, b := range next.Bugs {
		if want[b.Pos] != b.Count {
			t.Fatalf("unexpected ant group after merge: %+v", next.Bugs)
		}
	}
}

func TestThreeAntsHittingTwoLeaveTwoBehind(t *testing.T) {
	p := Puzzle{}
	for c := 2; c <= 4; c++ {
		p.Terrain[2][c] = Low
	}
	s := State{Bugs: []Bug{{Kind: Ant, Pos: Pos{2, 2}, Count: 3}, {Kind: Ant, Pos: Pos{2, 4}, Count: 2}}}
	next, _, ok := applyMove(p, s, 0, Right)
	if !ok || len(next.Bugs) != 2 {
		t.Fatalf("partial ant merge failed: ok=%v bugs=%+v", ok, next.Bugs)
	}
	want := map[Pos]uint8{{2, 3}: 2, {2, 4}: 3}
	for _, b := range next.Bugs {
		if want[b.Pos] != b.Count {
			t.Fatalf("unexpected ant group after merge: %+v", next.Bugs)
		}
	}
}

func TestLandingAntsBounceWithoutCombining(t *testing.T) {
	p := Puzzle{}
	p.Terrain[2][2] = High
	p.Terrain[2][3] = Low
	p.Terrain[2][4] = Low
	s := State{Bugs: []Bug{{Kind: Ant, Pos: Pos{2, 2}, Count: 2}, {Kind: Ant, Pos: Pos{2, 3}, Count: 1}}}
	next, _, ok := applyMove(p, s, 0, Right)
	if !ok || len(next.Bugs) != 2 {
		t.Fatalf("landing ant bounce failed: ok=%v bugs=%+v", ok, next.Bugs)
	}
	want := map[Pos]uint8{{2, 3}: 1, {2, 4}: 2}
	for _, b := range next.Bugs {
		if want[b.Pos] != b.Count {
			t.Fatalf("landing ants combined unexpectedly: %+v", next.Bugs)
		}
	}
}

func TestStarsConsumeIndividualAntsFromGroup(t *testing.T) {
	s := State{Bugs: []Bug{{Kind: Ant, Pos: Pos{2, 3}, Count: 3}}}
	s.Stars[2][3] = 2
	_ = consumeStars(&s)
	if len(s.Bugs) != 1 || s.Bugs[0].Count != 1 || s.Stars[2][3] != 0 {
		t.Fatalf("partial ant consumption failed: bugs=%+v stars=%d", s.Bugs, s.Stars[2][3])
	}
	s.Stars[2][3] = 1
	_ = consumeStars(&s)
	if len(s.Bugs) != 0 || s.Stars[2][3] != 0 {
		t.Fatalf("final ant consumption failed: bugs=%+v stars=%d", s.Bugs, s.Stars[2][3])
	}
}

func TestAntCountIsPartOfSearchState(t *testing.T) {
	a := State{Bugs: []Bug{{Kind: Ant, Pos: Pos{2, 3}, Count: 1}}}
	b := State{Bugs: []Bug{{Kind: Ant, Pos: Pos{2, 3}, Count: 2}}}
	if stateKey(a) == stateKey(b) {
		t.Fatal("ant groups of different sizes must have different keys")
	}
}

func TestWalkingBugBouncesAsSoonAsItCrossesTrampoline(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n.px*......\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].To != (Pos{2, 3}) {
		t.Fatalf("Pink Ladybird should bounce early onto star: ok=%v moves=%v", ok, moves)
	}
}

func TestFlyingBugLandsOnTrampolineAndBouncesAcrossWall(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..gx!.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 3 4 right\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].To != (Pos{2, 4}) {
		t.Fatalf("grasshopper should bounce from trampoline across wall: ok=%v moves=%v", ok, moves)
	}
}

func TestPushedBugBouncesFromTrampoline(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..tlx*....\n..........\n..........\n..........\n..........\n..........\n......*...\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars}
	canonicalize(&s)
	var beetleIndex int
	for i, b := range s.Bugs {
		if b.Kind == Beetle {
			beetleIndex = i
		}
	}
	next, _, ok := applyMove(p, s, beetleIndex, Right)
	if !ok || len(next.Bugs) != 1 || next.Bugs[0].Kind != Beetle {
		t.Fatalf("pushed bug should bounce from trampoline onto star: ok=%v bugs=%+v", ok, next.Bugs)
	}
}

func TestMultipleStarsOnOnePlatformAreConsumedIndividually(t *testing.T) {
	p := puzzle(t, "max-moves 6\n..........\n..........\nnnn3\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	star := Pos{2, 3}
	if p.Stars[star.R][star.C] != 3 {
		t.Fatalf("parsed star count = %d, want 3", p.Stars[star.R][star.C])
	}
	s := State{Stars: p.Stars}
	for want := uint8(2); ; want-- {
		s.Bugs = []Bug{{Kind: Snail, Pos: star}}
		_ = consumeStars(&s)
		if len(s.Bugs) != 0 || s.Stars[star.R][star.C] != want {
			t.Fatalf("after consumption: bugs=%v stars=%d, want 0 bugs and %d stars", s.Bugs, s.Stars[star.R][star.C], want)
		}
		if want == 0 {
			break
		}
	}
	moves, ok := Solve(p)
	if !ok || len(moves) != 6 {
		t.Fatalf("stacked-star puzzle: ok=%v moves=%v", ok, moves)
	}
}

func TestWallStopsLadybirdOnStar(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..l*o.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwalls:\nwall 3 4 right\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 {
		t.Fatalf("wall-stopped puzzle: ok=%v moves=%v", ok, moves)
	}
	if moves[0].To != (Pos{2, 3}) {
		t.Fatalf("ladybird crossed wall: %+v", moves[0])
	}
	if !hasWall(p, Pos{2, 3}, Right) || !hasWall(p, Pos{2, 4}, Left) {
		t.Fatal("wall was not stored on both sides of its boundary")
	}
}

func TestFlyingBugCrossesWall(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..bo*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 3 3 right\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].To != (Pos{2, 4}) {
		t.Fatalf("bee should fly through wall: ok=%v moves=%v", ok, moves)
	}
}

func TestFlyingBugBouncesAcrossWall(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..b.l!....\n..........\n..........\n..........\n..........\n..........\n......*...\n..........\nwall 3 5 right\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars}
	canonicalize(&s)
	var beeIndex int
	for i, b := range s.Bugs {
		if b.Kind == Bee {
			beeIndex = i
		}
	}
	next, _, ok := applyMove(p, s, beeIndex, Right)
	if !ok || len(next.Bugs) != 1 || next.Bugs[0].Kind != Ladybird {
		t.Fatalf("bee should bounce across wall onto star: ok=%v bugs=%+v", ok, next.Bugs)
	}
}

func TestNonFlyingBugBouncesAcrossWall(t *testing.T) {
	p := puzzle(t, "max-moves 2\npxC2\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 1 3 right\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars, Walls: p.Walls}
	canonicalize(&s)
	var pinkIndex int
	for i, b := range s.Bugs {
		if b.Kind == PinkLadybird {
			pinkIndex = i
		}
	}
	next, move, ok := applyMove(p, s, pinkIndex, Right)
	if !ok || move.To != (Pos{0, 3}) || len(next.Bugs) != 1 || next.Bugs[0].Kind != Cockroach {
		t.Fatalf("Pink Ladybird should bounce over wall onto one star: ok=%v move=%+v bugs=%+v", ok, move, next.Bugs)
	}
	if next.Stars[0][3] != 1 {
		t.Fatalf("stacked star count after bounce = %d, want 1", next.Stars[0][3])
	}
}

func TestRejectWallBetweenTwoVoidSquares(t *testing.T) {
	_, err := ParsePuzzle(strings.NewReader("max-moves 1\n..........\n..........\n..n*......\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 1 1 right\n"))
	if err == nil {
		t.Fatal("expected wall validation error")
	}
}

func TestWallAtBoardEdgeStopsBugFromFalling(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n*l........\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 3 1 left\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].To != (Pos{2, 0}) {
		t.Fatalf("edge wall should stop ladybird on star: ok=%v moves=%v", ok, moves)
	}
}

func TestRejectEdgeWallBesideVoid(t *testing.T) {
	_, err := ParsePuzzle(strings.NewReader("max-moves 1\n..........\n..........\n..n*......\n..........\n..........\n..........\n..........\n..........\n..........\n..........\nwall 1 1 up\n"))
	if err == nil {
		t.Fatal("expected edge-wall validation error")
	}
}

func TestBeeFliesOverVoid(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..b.*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	m, ok := Solve(p)
	if !ok || len(m) != 1 {
		t.Fatalf("got ok=%v moves=%v", ok, m)
	}
}

func TestBounceCanLandOnHighPlatform(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n.b.l!.....\n..........\n..........\n..........\n..........\n..........\n......*...\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars}
	canonicalize(&s)
	var beeIndex int
	for i, b := range s.Bugs {
		if b.Kind == Bee {
			beeIndex = i
		}
	}
	next, _, ok := applyMove(p, s, beeIndex, Right)
	if !ok {
		t.Fatal("bee should bounce from the occupied low platform onto the high platform")
	}
	if len(next.Bugs) != 1 {
		t.Fatalf("bee should disappear on the high-platform star: %+v", next.Bugs)
	}
	if next.Bugs[0].Kind != Ladybird || next.Bugs[0].Pos != (Pos{2, 3}) {
		t.Fatalf("the bug that caused the bounce should not move: %+v", next.Bugs)
	}
}

func TestWalkingBugDropsOntoBugAndBouncesToHighPlatform(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..........\n..LlO*....\n..........\n..........\n..........\n..........\n......*...\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars}
	canonicalize(&s)
	var highLadybird int
	for i, b := range s.Bugs {
		if b.Kind == Ladybird && p.Terrain[b.Pos.R][b.Pos.C] == High {
			highLadybird = i
		}
	}
	next, _, ok := applyMove(p, s, highLadybird, Right)
	if !ok {
		t.Fatal("high ladybird should enter landing mode, bounce, and land high")
	}
	positions := occupancy(next.Bugs)
	if _, ok := positions[Pos{3, 4}]; !ok {
		t.Fatalf("ladybird did not bounce onto high platform: %+v", next.Bugs)
	}
}

func TestSpiderStopsAtBug(t *testing.T) {
	p := puzzle(t, "max-moves 2\n..........\n..........\n.toos*....\n..........\n..........\n..........\n..........\n..........\n..........\n.....*....\n")
	// The parser validation is what matters here; use direct movement to avoid
	// asserting a full-puzzle solution for a movement-unit test.
	s := State{Bugs: p.Bugs, Stars: p.Stars}
	canonicalize(&s)
	var spiderIndex int
	for i, b := range s.Bugs {
		if b.Kind == Spider {
			spiderIndex = i
		}
	}
	next, _, ok := applyMove(p, s, spiderIndex, Left)
	if !ok {
		t.Fatal("spider move should be valid")
	}
	for _, b := range next.Bugs {
		if b.Kind == Spider && b.Pos != (Pos{2, 2}) {
			t.Fatalf("spider stopped at %+v", b.Pos)
		}
	}
}

func TestNoSolutionAtMoveLimit(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..looo*...\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	if _, ok := Solve(p); ok {
		t.Fatal("unexpected solution")
	}
}

func TestBeetlePushesChainOntoStar(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..tll*....\n..........\n..........\n..........\n..........\n..........\n......**..\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars}
	canonicalize(&s)
	var beetleIndex int
	for i, b := range s.Bugs {
		if b.Kind == Beetle {
			beetleIndex = i
		}
	}
	next, _, ok := applyMove(p, s, beetleIndex, Right)
	if !ok {
		t.Fatal("push should be valid")
	}
	if len(next.Bugs) != 2 {
		t.Fatalf("pushed bug on star was not removed: %+v", next.Bugs)
	}
}

func TestHighBeetlePushDropsLastBugIntoLandingMode(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..TLl*....\n..........\n..........\n..........\n..........\n..........\n......**..\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars}
	canonicalize(&s)
	var beetleIndex int
	for i, b := range s.Bugs {
		if b.Kind == Beetle {
			beetleIndex = i
		}
	}
	next, _, ok := applyMove(p, s, beetleIndex, Right)
	if !ok {
		t.Fatal("high push and landing bounce should be valid")
	}
	if len(next.Bugs) != 2 {
		t.Fatalf("high bug should bounce over low bug and disappear on star: %+v", next.Bugs)
	}
	positions := occupancy(next.Bugs)
	if _, ok := positions[Pos{2, 3}]; !ok {
		t.Fatalf("beetle did not move into vacated high platform: %+v", next.Bugs)
	}
	if _, ok := positions[Pos{2, 4}]; !ok {
		t.Fatalf("low-level bug should not have been pushed: %+v", next.Bugs)
	}
}

func TestHighBeetleBouncesOverRatherThanPushesLowBug(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..Tl*.....\n..........\n..........\n..........\n..........\n..........\n......*...\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars}
	canonicalize(&s)
	var beetleIndex int
	for i, b := range s.Bugs {
		if b.Kind == Beetle {
			beetleIndex = i
		}
	}
	next, _, ok := applyMove(p, s, beetleIndex, Right)
	if !ok {
		t.Fatal("high beetle should enter landing mode")
	}
	if len(next.Bugs) != 1 || next.Bugs[0].Kind != Ladybird || next.Bugs[0].Pos != (Pos{2, 3}) {
		t.Fatalf("high beetle should bounce over, not push, the low bug: %+v", next.Bugs)
	}
}

func TestLowBugCannotClimb(t *testing.T) {
	p := puzzle(t, "max-moves 1\n..........\n..........\n..lO*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	s := State{Bugs: p.Bugs, Stars: p.Stars}
	if _, _, ok := applyMove(p, s, 0, Right); ok {
		t.Fatal("low ladybird should not climb onto a high platform")
	}
}

func TestZeroMoveLimitIsValid(t *testing.T) {
	p := puzzle(t, "max-moves 0\n..........\n..........\n..l.*.....\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n")
	if _, ok := Solve(p); ok {
		t.Fatal("unexpected solution")
	}
}

func TestRejectMismatchedStars(t *testing.T) {
	_, err := ParsePuzzle(strings.NewReader("max-moves 2\nl*........\n*.........\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n..........\n"))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParserPadsOmittedTrailingCellsAndRows(t *testing.T) {
	p := puzzle(t, "max-moves 3\nnn2\n")
	if len(p.Bugs) != 2 || p.Stars[0][2] != 2 {
		t.Fatalf("short compact row parsed incorrectly: bugs=%+v stars=%d", p.Bugs, p.Stars[0][2])
	}
	for r := 1; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			if p.Terrain[r][c] != Void {
				t.Fatalf("omitted row %d column %d was not void", r+1, c+1)
			}
		}
	}
}

func TestParserAcceptsThirteenColumnsAndBoundaryDirectives(t *testing.T) {
	p := puzzle(t, "max-moves 1\nboard:\n...........n*\nwalls:\nwall 1 13 right\n")
	if p.Bugs[0].Pos != (Pos{0, 11}) || p.Terrain[0][12] != Low || p.Stars[0][12] != 1 {
		t.Fatalf("13-column board parsed incorrectly: %+v", p)
	}
	if p.Walls[0][12]&(1<<Right) == 0 {
		t.Fatal("wall on column 13 was not parsed")
	}
}

func TestParserAcceptsThirteenRows(t *testing.T) {
	rows := make([]string, BoardSize)
	for i := range rows {
		rows[i] = "."
	}
	rows[0] = "n"
	rows[BoardSize-1] = "....*"
	p := puzzle(t, "max-moves 1\nboard:\n"+strings.Join(rows, "\n")+"\n")
	if p.Terrain[12][4] != Low || p.Stars[12][4] != 1 {
		t.Fatalf("13th row parsed incorrectly: %+v", p.Stars[12])
	}
}

func TestPuzzleSolvesOnThirteenthColumn(t *testing.T) {
	p := puzzle(t, "max-moves 1\nboard:\n...........n*\n")
	moves, ok := Solve(p)
	if !ok || len(moves) != 1 || moves[0].From != (Pos{0, 11}) || moves[0].To != (Pos{0, 12}) {
		t.Fatalf("13-column solution: ok=%v moves=%v", ok, moves)
	}
}

func TestParserRejectsFourteenColumns(t *testing.T) {
	_, err := ParsePuzzle(strings.NewReader("max-moves 1\nboard:\nn............*\n"))
	if err == nil || !strings.Contains(err.Error(), "more than 13 cells") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParserRejectsMoreThanTenBugs(t *testing.T) {
	_, err := ParsePuzzle(strings.NewReader("max-moves 1\nboard:\nnnnnn3322\n.nnnnnn..*\n"))
	if err == nil || !strings.Contains(err.Error(), "bugs") || !strings.Contains(err.Error(), "at most 10") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAppBugLimitDoesNotCountPucks(t *testing.T) {
	var p Puzzle
	positions := make([]Pos, 0, 13)
	for r, row := range appBoardMask {
		for c, cell := range row {
			if cell == 'o' && len(positions) < 13 {
				positions = append(positions, Pos{r, c})
			}
		}
	}
	for i, pos := range positions[:12] {
		p.Terrain[pos.R][pos.C] = Low
		kind := Snail
		if i >= 10 {
			kind = Puck
		}
		p.Bugs = append(p.Bugs, Bug{Kind: kind, Pos: pos})
	}
	if err := validateAppCompatibility(p); err != nil {
		t.Fatalf("10 bugs plus pucks should be compatible: %v", err)
	}
	p.Terrain[positions[12].R][positions[12].C] = Low
	p.Bugs = append(p.Bugs, Bug{Kind: Scorpion, Pos: positions[12]})
	if err := validateAppCompatibility(p); err == nil || !strings.Contains(err.Error(), "11 bugs") {
		t.Fatalf("11 bugs plus pucks should exceed the limit: %v", err)
	}
}

func TestParserRejectsMoreThanFortyPlatforms(t *testing.T) {
	rows := appBoardMask
	rows[0] = strings.Replace(rows[0], "o", "n", 1)
	rows[1] = strings.Replace(rows[1], "o", "*", 1)
	_, err := ParsePuzzle(strings.NewReader("max-moves 1\nboard:\n" + strings.Join(rows[:], "\n") + "\n"))
	if err == nil || !strings.Contains(err.Error(), "77 platforms") || !strings.Contains(err.Error(), "at most 40") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParserRejectsLayoutOutsideTranslatedAppMask(t *testing.T) {
	_, err := ParsePuzzle(strings.NewReader("max-moves 1\nboard:\nnoooooooo*\n"))
	if err == nil || !strings.Contains(err.Error(), "does not fit the app board mask") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAppMaskAllowsQuarterTurnRotation(t *testing.T) {
	p := puzzle(t, "max-moves 1\nboard:\n...oooo2\n...o\n.OOo\n.xOo\nDpoO\neggs:\negg 5 2\n")
	var platforms []Pos
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			if p.Terrain[r][c] != Void {
				platforms = append(platforms, Pos{r, c})
			}
		}
	}
	if platformsFitTranslatedAppMask(platforms) {
		t.Fatal("test layout unexpectedly fits without rotation")
	}
	if !platformsFitAppMask(platforms) {
		t.Fatal("test layout did not fit after a quarter-turn rotation")
	}
}

func TestAppWallLimitCountsSharedWallsOnce(t *testing.T) {
	var p Puzzle
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			p.Terrain[r][c] = Low
		}
	}
	addWall := func(from Pos, dir Direction) {
		p.Walls[from.R][from.C] |= 1 << dir
		to := add(from, deltas[dir])
		if inside(to) {
			p.Walls[to.R][to.C] |= 1 << Direction((int(dir)+2)%4)
		}
	}
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			if c < 3 {
				addWall(Pos{r, c}, Right)
			}
			if r < 3 {
				addWall(Pos{r, c}, Down)
			}
		}
	}
	for i := 0; i < 4; i++ {
		addWall(Pos{0, i}, Up)
		addWall(Pos{3, i}, Down)
		addWall(Pos{i, 0}, Left)
		addWall(Pos{i, 3}, Right)
	}
	if got := uniqueWallCount(p.Walls); got != 40 {
		t.Fatalf("unique wall count = %d, want 40", got)
	}
	if err := validateAppCompatibility(p); err == nil || !strings.Contains(err.Error(), "40 walls") {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestCompactStarCharacters(t *testing.T) {
	low := puzzle(t, "max-moves 6\nboard:\nnnnnnn*23\n")
	for column, want := range map[int]uint8{6: 1, 7: 2, 8: 3} {
		if low.Terrain[0][column] != Low || low.Stars[0][column] != want {
			t.Fatalf("low star at column %d: terrain=%v stars=%d", column+1, low.Terrain[0][column], low.Stars[0][column])
		}
	}

	high := puzzle(t, "max-moves 6\nboard:\nNNNNNN!@#\n")
	for column, want := range map[int]uint8{6: 1, 7: 2, 8: 3} {
		if high.Terrain[0][column] != High || high.Stars[0][column] != want {
			t.Fatalf("high star at column %d: terrain=%v stars=%d", column+1, high.Terrain[0][column], high.Stars[0][column])
		}
	}
	highStartsWithHash := puzzle(t, "max-moves 3\nboard:\n#NNN\n")
	if highStartsWithHash.Stars[0][0] != 3 || highStartsWithHash.Terrain[0][0] != High {
		t.Fatalf("hash-prefixed board row was treated as a comment: %+v", highStartsWithHash)
	}

	alias := puzzle(t, "max-moves 1\nboard:\nn1\n")
	if alias.Stars[0][1] != 1 || alias.Terrain[0][1] != Low {
		t.Fatalf("low one-star alias was not parsed: %+v", alias)
	}
}

func TestBoardRowsRejectSpaces(t *testing.T) {
	_, err := ParsePuzzle(strings.NewReader("max-moves 2\nboard:\nn n 2\n"))
	if err == nil || !strings.Contains(err.Error(), "must not contain spaces") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSectionEndsShortenedBoard(t *testing.T) {
	p := puzzle(t, "max-moves 2\nn*\neggs:\negg 1 1\n")
	if len(p.Bugs) != 1 || !p.Bugs[0].Egg || p.Terrain[0][2] != Void || p.Terrain[1][0] != Void {
		t.Fatalf("short board with section parsed incorrectly: %+v", p)
	}
}
