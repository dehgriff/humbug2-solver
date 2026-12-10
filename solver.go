package main

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
	"unsafe"
)

type Direction byte

const (
	Up Direction = iota
	Right
	Down
	Left
)

var directions = []Direction{Up, Right, Down, Left}
var deltas = map[Direction]Pos{Up: {-1, 0}, Right: {0, 1}, Down: {1, 0}, Left: {0, -1}}

func (d Direction) String() string { return []string{"up", "right", "down", "left"}[d] }

type Move struct {
	Kind  BugType
	Count uint8
	From  Pos
	Dir   Direction
	To    Pos
}

func (m Move) String() string {
	if m.Kind == Ant && m.Count > 1 {
		return fmt.Sprintf("%d ants at (%d,%d) %s -> (%d,%d)", m.Count, m.From.R+1, m.From.C+1, m.Dir, m.To.R+1, m.To.C+1)
	}
	return fmt.Sprintf("%s at (%d,%d) %s -> (%d,%d)", m.Kind, m.From.R+1, m.From.C+1, m.Dir, m.To.R+1, m.To.C+1)
}

type State struct {
	Bugs  []Bug
	Stars [BoardSize][BoardSize]uint8
	Walls [BoardSize][BoardSize]uint8
}

type searchNode struct {
	state  State
	parent int
	move   Move
	depth  int
}

// SearchProgress describes a search frontier as it is reached.
type SearchProgress struct {
	Algorithm       string
	Depth           int
	States          int
	TotalStates     int
	WorkDone        int
	WorkTotal       int
	LevelElapsed    time.Duration
	TotalElapsed    time.Duration
	StatesPerSec    float64
	EstimatedStates int
	LevelComplete   bool
}

type SolveOptions struct {
	// Safe falls back to BFS when a pushing Beetle makes the A* bug-count
	// estimate potentially overstate the number of moves still required.
	Safe     bool
	Progress func(SearchProgress)
	Profile  *SearchProfile
	// CacheBytes caps the approximate memory used to retain generated moves
	// across A* bounds. Zero selects the default; negative disables caching.
	CacheBytes int64
	// FailCacheBytes caps remembered, fully explored failed subtrees.
	// Zero selects the default; negative disables the table.
	FailCacheBytes int64
}

// SearchProfile records work done by a solve. Timings are cumulative and can
// overlap: scorpion path time is part of move simulation time.
type SearchProfile struct {
	Generated, Legal, DuplicatePrunes, HeuristicPrunes, DeadlinePrunes int64
	CacheHits, CacheMisses                                             int64
	CacheEntries, CacheBytes, CacheSkipped                             int64
	FailHits, FailEntries, FailBytes, FailSkipped                      int64
	MoveTime, ScorpionPathTime, HeuristicTime, KeyTime                 time.Duration
}

func Solve(p Puzzle) ([]Move, bool) {
	return SolveWithOptions(p, SolveOptions{})
}

// SolveWithProgress uses the default optimized search and reports progress.
func SolveWithProgress(p Puzzle, progress func(SearchProgress)) ([]Move, bool) {
	return SolveWithOptions(p, SolveOptions{Progress: progress})
}

// SolveWithOptions searches the puzzle. By default it assumes a pushing
// Beetle clears at most one goal bug per move and uses A*. Safe mode uses BFS
// for Beetle puzzles, preserving the shortest-solution guarantee without that
// assumption.
func SolveWithOptions(p Puzzle, options SolveOptions) ([]Move, bool) {
	p.profile = options.Profile
	prefix, start, err := replayPrefix(p)
	if err != nil || violatesDeadlines(p, start, len(prefix)) {
		return nil, false
	}
	if remainingBugCount(start) == 0 {
		return prefix, true
	}
	var suffix []Move
	var ok bool
	if !options.Safe || !hasPushingBeetle(p) {
		suffix, ok = solveAStarFromDepth(p, start, options.Progress, len(prefix), options.CacheBytes, options.FailCacheBytes)
	} else {
		suffix, ok = solveBFSFromDepth(p, start, options.Progress, len(prefix))
	}
	if !ok {
		return nil, false
	}
	return append(prefix, suffix...), true
}

// SolveAndCountShortest finds one shortest solution and counts every distinct
// move sequence of that same length. The count is arbitrary precision because
// puzzles with many independent moves can have more solutions than fit in an
// integer type.
func SolveAndCountShortest(p Puzzle, options SolveOptions) ([]Move, *big.Int, bool) {
	moves, solved := SolveWithOptions(p, options)
	if !solved {
		return nil, new(big.Int), false
	}
	if options.Progress != nil {
		options.Progress(SearchProgress{Algorithm: "count", Depth: len(moves)})
	}
	return moves, CountSolutionsAtDepth(p, len(moves), options.Safe), true
}

// CountSolutionsAtDepth counts distinct winning move sequences of exactly the
// requested length. Callers normally pass the length of a shortest solution.
func CountSolutionsAtDepth(p Puzzle, depth int, safe bool) *big.Int {
	prefix, start, err := replayPrefix(p)
	if err != nil || depth < len(prefix) {
		return new(big.Int)
	}
	if violatesDeadlines(p, start, len(prefix)) {
		return new(big.Int)
	}
	includeWalls := hasGoldBeetle(p)
	cache := make(map[string][]successor)
	memo := make(map[solutionCountKey]*big.Int)
	useHeuristic := !safe || !hasPushingBeetle(p)
	return countSolutionsAtDepth(p, start, searchStateKey(start, includeWalls), depth-len(prefix), depth, includeWalls, useHeuristic, cache, memo)
}

func solveBFS(p Puzzle, start State, progress func(SearchProgress)) ([]Move, bool) {
	return solveBFSFromDepth(p, start, progress, 0)
}

func solveBFSFromDepth(p Puzzle, start State, progress func(SearchProgress), startDepth int) ([]Move, bool) {
	searchStarted := time.Now()
	nodes := []searchNode{{state: start, parent: -1}}
	includeWalls := hasGoldBeetle(p)
	seen := map[string]struct{}{searchStateKey(start, includeWalls): {}}
	frontier := []int{0}
	for depth := startDepth; depth <= p.MaxMoves && len(frontier) > 0; depth++ {
		if progress != nil {
			progress(SearchProgress{Algorithm: "bfs", Depth: depth, States: len(frontier), TotalStates: len(nodes)})
		}
		if depth == p.MaxMoves {
			break
		}
		nextFrontier := make([]int, 0)
		levelStarted := time.Now()
		lastReport := levelStarted
		for frontierIndex, head := range frontier {
			cur := nodes[head]
			for i := range cur.state.Bugs {
				if !canInitiateMove(cur.state.Bugs[i]) {
					continue
				}
				for _, dir := range directions {
					if p.profile != nil {
						p.profile.Generated++
					}
					var started time.Time
					if p.profile != nil {
						started = time.Now()
					}
					next, move, ok := applyMove(p, cur.state, i, dir)
					if p.profile != nil {
						p.profile.MoveTime += time.Since(started)
					}
					if !ok { // includes blocked/no-op and falling branches
						continue
					}
					if violatesMoveConstraints(p, cur.state.Bugs[i], next) {
						continue
					}
					if p.profile != nil {
						p.profile.Legal++
					}
					if violatesDeadlines(p, next, depth+1) {
						if p.profile != nil {
							p.profile.DeadlinePrunes++
						}
						continue
					}
					if remainingBugCount(next) == 0 {
						return buildPath(nodes, head, move), true
					}
					if p.profile != nil {
						started = time.Now()
					}
					key := searchStateKey(next, includeWalls)
					if p.profile != nil {
						p.profile.KeyTime += time.Since(started)
					}
					if _, exists := seen[key]; exists {
						if p.profile != nil {
							p.profile.DuplicatePrunes++
						}
						continue
					}
					seen[key] = struct{}{}
					nodes = append(nodes, searchNode{state: next, parent: head, move: move, depth: depth - startDepth + 1})
					nextFrontier = append(nextFrontier, len(nodes)-1)
				}
			}
			if progress != nil && (frontierIndex+1)%256 == 0 {
				now := time.Now()
				levelElapsed := now.Sub(levelStarted)
				if levelElapsed >= progressFirstReport && now.Sub(lastReport) >= progressInterval {
					rate := float64(frontierIndex+1) / levelElapsed.Seconds()
					progress(SearchProgress{
						Algorithm: "bfs-progress", Depth: depth, States: len(frontier),
						TotalStates: len(nodes), WorkDone: frontierIndex + 1, WorkTotal: len(frontier),
						LevelElapsed: levelElapsed, TotalElapsed: now.Sub(searchStarted), StatesPerSec: rate,
					})
					lastReport = now
				}
			}
		}
		frontier = nextFrontier
	}
	return nil, false
}

func solveAStar(p Puzzle, start State, progress func(SearchProgress), cacheBytes ...int64) ([]Move, bool) {
	return solveAStarFromDepth(p, start, progress, 0, cacheBytes...)
}

func solveAStarFromDepth(p Puzzle, start State, progress func(SearchProgress), startDepth int, cacheBytes ...int64) ([]Move, bool) {
	budget := &successorCacheBudget{limit: defaultSuccessorCacheBytes}
	if len(cacheBytes) > 0 && cacheBytes[0] != 0 {
		budget.limit = cacheBytes[0]
	}
	failures := newFailureTable(defaultFailureCacheBytes)
	if len(cacheBytes) > 1 && cacheBytes[1] != 0 {
		failures.limit = cacheBytes[1]
	}
	includeWalls := hasGoldBeetle(p)
	startKey := searchStateKey(start, includeWalls)
	successorCache := make(map[string][]successor)
	totalExpanded := 0
	previousExpanded, previousPreviousExpanded := 0, 0
	searchStarted := time.Now()
	for bound := startDepth + searchLowerBound(start); bound <= p.MaxMoves; bound++ {
		bestDepth := map[string]int{startKey: startDepth}
		path := make([]Move, 0, bound)
		rootSuccessors := cachedSuccessors(p, start, startKey, includeWalls, successorCache, budget)
		eligible := make([]successor, 0, len(rootSuccessors))
		for _, next := range rootSuccessors {
			if violatesDeadlines(p, next.state, startDepth+1) {
				if p.profile != nil {
					p.profile.DeadlinePrunes++
				}
				continue
			}
			if startDepth+1+next.h <= bound {
				eligible = append(eligible, next)
			} else if p.profile != nil {
				p.profile.HeuristicPrunes++
			}
		}
		estimatedStates := 0
		if previousExpanded > 0 && previousPreviousExpanded > 0 {
			estimatedStates = int(float64(previousExpanded) * float64(previousExpanded) / float64(previousPreviousExpanded))
			if estimatedStates <= previousExpanded {
				estimatedStates = previousExpanded + 1
			}
		}
		tracker := newAStarProgress(bound, totalExpanded, len(eligible), estimatedStates, searchStarted, progress)
		tracker.visit()
		for _, next := range eligible {
			path = append(path, next.move)
			if remainingBugCount(next.state) == 0 {
				tracker.finish()
				return path, true
			}
			if oldDepth, exists := bestDepth[next.key]; !exists || oldDepth > startDepth+1 {
				bestDepth[next.key] = startDepth + 1
				if idaSearch(p, next.state, next.key, startDepth+1, bound, includeWalls, bestDepth, successorCache, &path, tracker, budget, failures) {
					tracker.finish()
					return path, true
				}
			}
			path = path[:len(path)-1]
			tracker.branchComplete()
		}
		tracker.finish()
		// Once the complete bound fails, every reached state has been proved
		// unable to solve with the remaining moves at its reached depth.
		if failures.limit > 0 {
			for key, depth := range bestDepth {
				failures.add(key, depth, bound-depth, p.profile)
			}
		}
		totalExpanded += tracker.expanded
		previousPreviousExpanded, previousExpanded = previousExpanded, tracker.expanded
	}
	return nil, false
}

const (
	progressCheckStates = 4096
	progressFirstReport = 2 * time.Second
	progressInterval    = time.Second
)

type astarProgress struct {
	bound           int
	totalBefore     int
	branchesDone    int
	branchesTotal   int
	estimatedStates int
	expanded        int
	searchStarted   time.Time
	levelStarted    time.Time
	lastReport      time.Time
	callback        func(SearchProgress)
}

func newAStarProgress(bound, totalBefore, branches, estimatedStates int, searchStarted time.Time, callback func(SearchProgress)) *astarProgress {
	now := time.Now()
	return &astarProgress{
		bound: bound, totalBefore: totalBefore, branchesTotal: branches, estimatedStates: estimatedStates,
		searchStarted: searchStarted, levelStarted: now, lastReport: now,
		callback: callback,
	}
}

func (p *astarProgress) visit() {
	p.expanded++
	if p.callback != nil && p.expanded%progressCheckStates == 0 {
		p.report(false)
	}
}

func (p *astarProgress) branchComplete() {
	p.branchesDone++
	p.report(false)
}

func (p *astarProgress) finish() {
	p.report(true)
}

func (p *astarProgress) report(complete bool) {
	if p.callback == nil {
		return
	}
	now := time.Now()
	levelElapsed := now.Sub(p.levelStarted)
	if !complete && (levelElapsed < progressFirstReport || now.Sub(p.lastReport) < progressInterval) {
		return
	}
	rate := float64(p.expanded)
	if seconds := levelElapsed.Seconds(); seconds > 0 {
		rate /= seconds
	}
	p.callback(SearchProgress{
		Algorithm: "astar", Depth: p.bound, States: p.expanded,
		TotalStates: p.totalBefore + p.expanded, WorkDone: p.branchesDone,
		WorkTotal: p.branchesTotal, LevelElapsed: levelElapsed,
		TotalElapsed: now.Sub(p.searchStarted), StatesPerSec: rate,
		EstimatedStates: p.estimatedStates,
		LevelComplete:   complete,
	})
	p.lastReport = now
}

type successor struct {
	state State
	move  Move
	h     int
	key   string
}

func violatesDeadlines(p Puzzle, state State, depth int) bool {
	for _, d := range p.Deadlines {
		if depth < d.Move {
			continue
		}
		for _, bug := range state.Bugs {
			if bug.ConstraintID != d.ID {
				continue
			}
			switch d.Kind {
			case "scorpion-off-by", "score-by":
				return true
			case "hatch-by":
				if bug.Egg {
					return true
				}
			}
		}
	}
	return false
}

// Earlier, shallower states enter first and are reused most across A* bounds.
const defaultSuccessorCacheBytes int64 = 512 << 20
const defaultFailureCacheBytes int64 = 256 << 20

type failureProof struct{ depth, remaining int }
type failureTable struct {
	proofs      map[string][]failureProof
	limit, used int64
}

func newFailureTable(limit int64) *failureTable {
	return &failureTable{proofs: make(map[string][]failureProof), limit: limit}
}

// An earlier occurrence of the same state has at least as much time before
// every deadline. A proof with more remaining moves therefore dominates a
// later occurrence with fewer remaining moves.
func (t *failureTable) contains(key string, depth, remaining int) bool {
	if t.limit <= 0 {
		return false
	}
	for _, proof := range t.proofs[key] {
		if proof.depth <= depth && proof.remaining >= remaining {
			return true
		}
	}
	return false
}

func (t *failureTable) add(key string, depth, remaining int, profile *SearchProfile) {
	if t.limit <= 0 || t.contains(key, depth, remaining) {
		return
	}
	proofs, exists := t.proofs[key]
	for i, proof := range proofs {
		if depth <= proof.depth && remaining >= proof.remaining {
			proofs[i] = failureProof{depth, remaining}
			return
		}
	}
	cost := int64(16)
	if !exists {
		cost += int64(len(key) + 80)
	}
	if cost > t.limit-t.used {
		if profile != nil {
			profile.FailSkipped++
		}
		return
	}
	t.proofs[key] = append(proofs, failureProof{depth, remaining})
	t.used += cost
	if profile != nil {
		profile.FailEntries++
		profile.FailBytes += cost
	}
}

type successorCacheBudget struct{ limit, used int64 }

func successorCacheCost(stateKey string, successors []successor) int64 {
	bytes := int64(96+len(stateKey)) + int64(cap(successors))*int64(unsafe.Sizeof(successor{}))
	for _, next := range successors {
		bytes += int64(len(next.key)) + int64(cap(next.state.Bugs))*int64(unsafe.Sizeof(Bug{}))
	}
	// Allow for map buckets, allocator rounding, and related overhead.
	return bytes + bytes/4
}

type solutionCountKey struct {
	stateKey  string
	remaining int
}

func countSolutionsAtDepth(p Puzzle, state State, stateKey string, remaining, totalDepth int, includeWalls, useHeuristic bool, successorCache map[string][]successor, memo map[solutionCountKey]*big.Int) *big.Int {
	if remainingBugCount(state) == 0 {
		if remaining == 0 {
			return big.NewInt(1)
		}
		return new(big.Int)
	}
	if remaining == 0 {
		return new(big.Int)
	}
	memoKey := solutionCountKey{stateKey: stateKey, remaining: remaining}
	if count, ok := memo[memoKey]; ok {
		return count
	}

	total := new(big.Int)
	for _, next := range cachedSuccessors(p, state, stateKey, includeWalls, successorCache) {
		if violatesDeadlines(p, next.state, totalDepth-remaining+1) {
			continue
		}
		if useHeuristic && next.h > remaining-1 {
			continue
		}
		total.Add(total, countSolutionsAtDepth(p, next.state, next.key, remaining-1, totalDepth, includeWalls, useHeuristic, successorCache, memo))
	}
	memo[memoKey] = total
	return total
}

func cachedSuccessors(p Puzzle, state State, stateKey string, includeWalls bool, cache map[string][]successor, budgets ...*successorCacheBudget) []successor {
	if successors, ok := cache[stateKey]; ok {
		if p.profile != nil {
			p.profile.CacheHits++
		}
		return successors
	}
	if p.profile != nil {
		p.profile.CacheMisses++
	}
	successors := generateSuccessors(p, state, includeWalls)
	var budget *successorCacheBudget
	if len(budgets) > 0 {
		budget = budgets[0]
	}
	if budget == nil {
		if len(cache) < 20000 {
			cache[stateKey] = successors
		}
		return successors
	}
	cost := successorCacheCost(stateKey, successors)
	if budget.limit > 0 && cost <= budget.limit-budget.used {
		cache[stateKey] = successors
		budget.used += cost
		if p.profile != nil {
			p.profile.CacheEntries++
			p.profile.CacheBytes += cost
		}
	} else if p.profile != nil {
		p.profile.CacheSkipped++
	}
	return successors
}

func idaSearch(p Puzzle, state State, stateKey string, depth, bound int, includeWalls bool, bestDepth map[string]int, successorCache map[string][]successor, path *[]Move, tracker *astarProgress, budget *successorCacheBudget, failures *failureTable) bool {
	tracker.visit()
	remaining := bound - depth
	if failures.contains(stateKey, depth, remaining) {
		if p.profile != nil {
			p.profile.FailHits++
		}
		return false
	}
	successors := cachedSuccessors(p, state, stateKey, includeWalls, successorCache, budget)
	for _, next := range successors {
		if violatesDeadlines(p, next.state, depth+1) {
			if p.profile != nil {
				p.profile.DeadlinePrunes++
			}
			continue
		}
		if depth+1+next.h > bound {
			if p.profile != nil {
				p.profile.HeuristicPrunes++
			}
			continue
		}
		*path = append(*path, next.move)
		if remainingBugCount(next.state) == 0 {
			return true
		}
		nextDepth := depth + 1
		if oldDepth, exists := bestDepth[next.key]; exists && oldDepth <= nextDepth {
			if p.profile != nil {
				p.profile.DuplicatePrunes++
			}
			*path = (*path)[:len(*path)-1]
			continue
		}
		bestDepth[next.key] = nextDepth
		if idaSearch(p, next.state, next.key, nextDepth, bound, includeWalls, bestDepth, successorCache, path, tracker, budget, failures) {
			return true
		}
		*path = (*path)[:len(*path)-1]
	}
	return false
}

func generateSuccessors(p Puzzle, state State, includeWalls bool) []successor {
	successors := make([]successor, 0, len(state.Bugs)*len(directions))
	for i := range state.Bugs {
		if !canInitiateMove(state.Bugs[i]) {
			continue
		}
		for _, dir := range directions {
			if p.profile != nil {
				p.profile.Generated++
			}
			var started time.Time
			if p.profile != nil {
				started = time.Now()
			}
			next, move, ok := applyMove(p, state, i, dir)
			if p.profile != nil {
				p.profile.MoveTime += time.Since(started)
			}
			if !ok {
				continue
			}
			if violatesMoveConstraints(p, state.Bugs[i], next) {
				continue
			}
			if p.profile != nil {
				p.profile.Legal++
			}
			if p.profile != nil {
				started = time.Now()
			}
			h := searchLowerBound(next)
			if p.profile != nil {
				p.profile.HeuristicTime += time.Since(started)
			}
			if p.profile != nil {
				started = time.Now()
			}
			key := searchStateKey(next, includeWalls)
			if p.profile != nil {
				p.profile.KeyTime += time.Since(started)
			}
			successors = append(successors, successor{
				state: next,
				move:  move,
				h:     h,
				key:   key,
			})
		}
	}
	// Scoring moves first makes a solution quick to find in the final iteration.
	sort.SliceStable(successors, func(i, j int) bool { return successors[i].h < successors[j].h })
	return successors
}

func violatesMoveConstraints(p Puzzle, moved Bug, next State) bool {
	if moved.ConstraintID == 0 {
		return false
	}
	for _, bug := range next.Bugs {
		if bug.ConstraintID != moved.ConstraintID {
			continue
		}
		if moved.OneMove {
			return true
		}
		level := p.Terrain[bug.Pos.R][bug.Pos.C]
		return moved.NoLow && level == Low || moved.NoHigh && level == High
	}
	return false
}

func hasPushingBeetle(p Puzzle) bool {
	for _, bug := range p.Bugs {
		if bug.Kind == Beetle {
			return true
		}
	}
	return false
}

// searchLowerBound estimates remaining player moves. Every counted bug needs
// at least one move. A bug also needs at least two moves unless it can be
// assigned to a distinct remaining star in its current row or column, since a
// single move cannot turn a corner. Finding the maximum such assignment gives
// a cheap, capacity-aware lower bound (including multi-star squares).
//
// It is admissible without a pushing Beetle. The default optimized mode
// assumes a Beetle clears at most one counted bug per move. Caterpillars
// contribute zero because a nudge can score one as a side effect; an egg
// already on a star likewise contributes zero because landing can hatch it as
// a side effect.
func searchLowerBound(s State) int {
	bugs := make([]Pos, 0, len(s.Bugs))
	ignoredGoals := 0
	hasAnt := false
	for _, bug := range s.Bugs {
		if bug.Kind == Puck || bug.Kind == Scorpion || bug.Kind == Caterpillar {
			if bug.Kind == Caterpillar {
				ignoredGoals++
			}
			continue
		}
		if bug.Egg && s.Stars[bug.Pos.R][bug.Pos.C] > 0 {
			ignoredGoals++
			continue
		}
		if bug.Kind == Ant {
			hasAnt = true
		}
		bugs = append(bugs, bug.Pos)
	}
	if len(bugs) == 0 {
		return 0
	}
	// Ant groups can merge and then consume several stars in one later move.
	// Assigning each current group to its own star can therefore overestimate
	// the moves required, so retain the safe one-move-per-group bound.
	if hasAnt {
		return len(bugs)
	}

	// Expand star capacities into slots. At most ten bugs can be present in a
	// legal puzzle in practice, so this matching is negligible beside move
	// generation and scorpion pathfinding.
	stars := make([]Pos, 0, len(bugs))
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			for n := uint8(0); n < s.Stars[r][c]; n++ {
				stars = append(stars, Pos{r, c})
			}
		}
	}
	// If ignored goal bugs may need any of these slots, there is not enough
	// information to charge other bugs for turning without risking an
	// overestimate. Retain the original one-move-per-counted-bug bound.
	if len(stars) < len(bugs)+ignoredGoals {
		return len(bugs)
	}

	// Maximum bipartite matching using only the cost-one (same-axis) edges.
	// Unmatched bugs have relaxed cost two, hence 2*bugs - matched.
	starBug := make([]int, len(stars))
	for i := range starBug {
		starBug[i] = -1
	}
	matched := 0
	for bug := range bugs {
		seen := make([]bool, len(stars))
		if matchAlignedStar(bug, bugs, stars, starBug, seen) {
			matched++
		}
	}
	return 2*len(bugs) - matched
}

func matchAlignedStar(bug int, bugs, stars []Pos, starBug []int, seen []bool) bool {
	for star := range stars {
		if seen[star] || bugs[bug].R != stars[star].R && bugs[bug].C != stars[star].C {
			continue
		}
		seen[star] = true
		if starBug[star] < 0 || matchAlignedStar(starBug[star], bugs, stars, starBug, seen) {
			starBug[star] = bug
			return true
		}
	}
	return false
}

func hasGoldBeetle(p Puzzle) bool {
	for _, bug := range p.Bugs {
		if bug.Kind == GoldBeetle {
			return true
		}
	}
	return false
}

func canInitiateMove(bug Bug) bool {
	return !bug.Egg && bug.Kind != Puck && bug.Kind != Scorpion
}

func canFallWithoutLosing(bug Bug) bool {
	return bug.Kind == Puck || bug.Kind == Scorpion
}

func updatePushedScorpionDirections(before, after []Bug) {
	oldPositions := make(map[uint8]Pos)
	for _, bug := range before {
		if bug.Kind == Scorpion {
			oldPositions[bug.ID] = bug.Pos
		}
	}
	for i := range after {
		bug := &after[i]
		if bug.Kind != Scorpion || bug.Egg {
			continue
		}
		old, exists := oldPositions[bug.ID]
		if !exists || old == bug.Pos || !inside(bug.Pos) {
			continue
		}
		switch {
		case bug.Pos.C < old.C:
			bug.Direction = Left
		case bug.Pos.R < old.R:
			bug.Direction = Up
		case bug.Pos.C > old.C:
			bug.Direction = Right
		case bug.Pos.R > old.R:
			bug.Direction = Down
		}
	}
}

func moveScorpions(p Puzzle, s *State) bool {
	ok, _, _ := moveScorpionsInOrder(p, s)
	return ok
}

func moveScorpionsInOrder(p Puzzle, s *State) (bool, []uint8, []string) {
	remaining := make(map[uint8]bool)
	for _, bug := range s.Bugs {
		if bug.Kind == Scorpion && !bug.Egg && inside(bug.Pos) {
			remaining[bug.ID] = true
		}
	}
	order := make([]uint8, 0, len(remaining))
	var notes []string
	for len(remaining) > 0 {
		// Stars can be consumed during this automatic phase. Ranking must use
		// the current board, not only the puzzle's initial star layout.
		p.Stars = s.Stars
		var id uint8
		found := false
		if len(remaining) == 1 {
			// Ranking cannot affect a lone active scorpion. Avoid the route
			// calculation used only to compare it with other scorpions.
			for id = range remaining {
				found = true
			}
		} else {
			id, found = nextScorpion(p, s.Bugs, remaining)
		}
		if !found {
			break
		}
		delete(remaining, id)
		order = append(order, id)
		index := -1
		for i := range s.Bugs {
			if s.Bugs[i].Kind == Scorpion && s.Bugs[i].ID == id {
				index = i
				break
			}
		}
		if index < 0 || s.Bugs[index].Egg {
			continue
		}
		if s.Bugs[index].Stunned {
			continue
		}
		if scorpionAdjacentToBug(p, s.Bugs, index) {
			return false, order, notes
		}
		dir, target, moves := scorpionMovePlan(p, s.Bugs, index)
		if !moves {
			continue
		}
		start := s.Bugs[index].Pos
		next := add(start, deltas[dir])
		s.Bugs[index].Direction = dir
		if p.Trampolines[next.R][next.C] {
			occupied := occupancy(s.Bugs)
			delete(occupied, start)
			landing, ok, fell := land(p, next, dir, occupied, s.Bugs)
			if fell {
				s.Bugs[index].Pos = Pos{-1, -1}
			} else if ok {
				s.Bugs[index].Pos = landing
			}
		} else {
			s.Bugs[index].Pos = next
		}
		if inside(s.Bugs[index].Pos) {
			if facing, reached := directionToAdjacentTarget(p, s.Bugs[index].Pos, target); reached {
				s.Bugs[index].Direction = facing
			}
		}
		removeGoneEntities(s)
		notes = append(notes, consumeStars(s)...)
	}
	return true, order, notes
}

func nextScorpion(p Puzzle, bugs []Bug, remaining map[uint8]bool) (uint8, bool) {
	for _, id := range scorpionTurnOrder(p, bugs) {
		if remaining[id] {
			return id, true
		}
	}
	return 0, false
}

// scorpionTurnOrder ranks the scorpions for the board's current state. Each
// scorpion prefers its nearest target on a completely clear route; only when it
// has no clear route may its distance pass through other scorpions. Equal
// distances prefer the scorpion whose shortest route requires less accumulated
// turning, then a direct line, then an unconsumed star under the scorpion,
// followed by board position (lower on the board, then farther left). Stable
// IDs are the final fallback.
func scorpionTurnOrder(p Puzzle, bugs []Bug) []byte {
	type candidate struct {
		id       byte
		distance int
		clear    bool
		turns    int
		direct   bool
		onStar   bool
		pos      Pos
	}
	candidates := make([]candidate, 0)
	for index, bug := range bugs {
		if bug.Kind != Scorpion || bug.Egg || !inside(bug.Pos) {
			continue
		}
		distance := BoardSize*BoardSize + 1
		clear := false
		turns := BoardSize*BoardSize*2 + 1
		direct := false
		if d, hasClearPath, _, target, routeTurns, ok := scorpionTargetMetrics(p, bugs, index); ok {
			distance = d
			clear = hasClearPath
			turns = routeTurns
			direct = scorpionHasDirectLine(p, bugs, index, target)
		}
		candidates = append(candidates, candidate{id: bug.ID, distance: distance, clear: clear, turns: turns, direct: direct, onStar: p.Stars[bug.Pos.R][bug.Pos.C] > 0, pos: bug.Pos})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].clear != candidates[j].clear {
			return candidates[i].clear
		}
		if candidates[i].distance != candidates[j].distance {
			return candidates[i].distance < candidates[j].distance
		}
		if candidates[i].turns != candidates[j].turns {
			return candidates[i].turns < candidates[j].turns
		}
		if candidates[i].direct != candidates[j].direct {
			return candidates[i].direct
		}
		if candidates[i].onStar != candidates[j].onStar {
			return candidates[i].onStar
		}
		if candidates[i].pos.R != candidates[j].pos.R {
			return candidates[i].pos.R > candidates[j].pos.R
		}
		if candidates[i].pos.C != candidates[j].pos.C {
			return candidates[i].pos.C < candidates[j].pos.C
		}
		return candidates[i].id < candidates[j].id
	})
	order := make([]byte, len(candidates))
	for i, candidate := range candidates {
		order[i] = candidate.id
	}
	return order
}

func scorpionTurnAmount(pointing, movement Direction) int {
	difference := (int(movement) - int(pointing) + len(directions)) % len(directions)
	if difference == 0 {
		return 0
	}
	if difference == 2 {
		return 2
	}
	return 1
}

func scorpionTargetMetrics(p Puzzle, bugs []Bug, scorpion int) (int, bool, Direction, Pos, int, bool) {
	if p.profile != nil {
		started := time.Now()
		defer func() { p.profile.ScorpionPathTime += time.Since(started) }()
	}
	from := bugs[scorpion].Pos
	level := p.Terrain[from.R][from.C]
	occupied := occupancy(bugs)
	delete(occupied, from)
	pointing := bugs[scorpion].Direction
	order := []Direction{
		pointing,
		Direction((int(pointing) + 3) % len(directions)),
		Direction((int(pointing) + 1) % len(directions)),
		Direction((int(pointing) + 2) % len(directions)),
	}
	passes := []bool{false}
	for i, bug := range bugs {
		if i != scorpion && bug.Kind == Scorpion && !bug.Egg && inside(bug.Pos) {
			passes = append(passes, true)
			break
		}
	}
	for _, allowScorpions := range passes {
		bestDistance := BoardSize*BoardSize + 1
		bestTurns := BoardSize*BoardSize*2 + 1
		bestDirection := Up
		bestTarget := Pos{}
		found := false
		for _, dir := range order {
			if hasWall(p, from, dir) {
				continue
			}
			first := add(from, deltas[dir])
			if !inside(first) || p.Terrain[first.R][first.C] != level {
				continue
			}
			distance := 0
			turns := scorpionTurnAmount(pointing, dir)
			target := Pos{}
			if index, blocked := occupied[first]; blocked {
				bug := bugs[index]
				if bug.Kind != Puck && bug.Kind != Scorpion && !bug.Egg {
					distance = 1
					target = first
				} else if bug.Kind != Scorpion || bug.Egg || !allowScorpions {
					continue
				}
			}
			if distance == 0 {
				rest, foundTarget, laterTurns, ok := distanceToReachableBugWithTurns(p, bugs, first, dir, level, occupied, allowScorpions)
				if !ok {
					continue
				}
				distance = rest + 1
				turns += laterTurns
				target = foundTarget
			}
			if distance < bestDistance || distance == bestDistance && turns < bestTurns {
				bestDistance = distance
				bestTurns = turns
				bestDirection = dir
				bestTarget = target
				found = true
			}
		}
		if found {
			return bestDistance, !allowScorpions, bestDirection, bestTarget, bestTurns, true
		}
	}
	return 0, false, Up, Pos{}, 0, false
}

func scorpionHasDirectLine(p Puzzle, bugs []Bug, scorpion int, target Pos) bool {
	bug := bugs[scorpion]
	if !inside(target) || p.Terrain[target.R][target.C] != p.Terrain[bug.Pos.R][bug.Pos.C] {
		return false
	}
	occupied := occupancy(bugs)
	delete(occupied, bug.Pos)
	cur := bug.Pos
	for {
		if hasWall(p, cur, bug.Direction) {
			return false
		}
		cur = add(cur, deltas[bug.Direction])
		if !inside(cur) || p.Terrain[cur.R][cur.C] != p.Terrain[bug.Pos.R][bug.Pos.C] {
			return false
		}
		if cur == target {
			return true
		}
		if _, blocked := occupied[cur]; blocked {
			return false
		}
	}
}

func scorpionAdjacentToBug(p Puzzle, bugs []Bug, scorpion int) bool {
	from := bugs[scorpion].Pos
	level := p.Terrain[from.R][from.C]
	for _, bug := range bugs {
		if bug.Kind == Puck || bug.Kind == Scorpion || bug.Egg {
			continue
		}
		if p.Terrain[bug.Pos.R][bug.Pos.C] != level || abs(bug.Pos.R-from.R)+abs(bug.Pos.C-from.C) != 1 {
			continue
		}
		for _, dir := range directions {
			if add(from, deltas[dir]) == bug.Pos && !hasWall(p, from, dir) {
				return true
			}
		}
	}
	return false
}

// scorpionDirection chooses a first step on a shortest unobstructed path to a
// bug on the same level. Equally short routes minimize accumulated turning;
// otherwise equal first steps prefer straight, left, right, then reverse.
func scorpionDirection(p Puzzle, bugs []Bug, scorpion int) (Direction, bool) {
	dir, _, ok := scorpionMovePlan(p, bugs, scorpion)
	return dir, ok
}

func scorpionMovePlan(p Puzzle, bugs []Bug, scorpion int) (Direction, Pos, bool) {
	if p.profile != nil {
		started := time.Now()
		defer func() { p.profile.ScorpionPathTime += time.Since(started) }()
	}
	from := bugs[scorpion].Pos
	level := p.Terrain[from.R][from.C]
	occupied := occupancy(bugs)
	delete(occupied, from)
	pointing := bugs[scorpion].Direction
	order := []Direction{
		pointing,
		Direction((int(pointing) + 3) % len(directions)),
		Direction((int(pointing) + 1) % len(directions)),
		Direction((int(pointing) + 2) % len(directions)),
	}
	passes := []bool{false}
	for i, bug := range bugs {
		if i != scorpion && bug.Kind == Scorpion && !bug.Egg && inside(bug.Pos) {
			passes = append(passes, true)
			break
		}
	}
	for _, allowScorpions := range passes {
		bestDistance := BoardSize*BoardSize + 1
		bestTurns := BoardSize*BoardSize*2 + 1
		bestDirection := Up
		bestTarget := Pos{}
		found := false
		for _, dir := range order {
			if hasWall(p, from, dir) {
				continue
			}
			first := add(from, deltas[dir])
			if !inside(first) || p.Terrain[first.R][first.C] != level {
				continue
			}
			// A selected route may pass through another hatched scorpion, even
			// in its first square. If the best route starts that way, the move
			// will be blocked rather than replaced by a longer alternative.
			if index, blocked := occupied[first]; blocked {
				bug := bugs[index]
				if bug.Kind != Scorpion || bug.Egg || !allowScorpions {
					continue
				}
			}
			distance, target, laterTurns, ok := distanceToReachableBugWithTurns(p, bugs, first, dir, level, occupied, allowScorpions)
			turns := scorpionTurnAmount(pointing, dir) + laterTurns
			if ok && (distance+1 < bestDistance || distance+1 == bestDistance && turns < bestTurns) {
				bestDistance = distance + 1
				bestTurns = turns
				bestDirection = dir
				bestTarget = target
				found = true
			}
		}
		if found {
			if _, blocked := occupied[add(from, deltas[bestDirection])]; blocked {
				return bestDirection, bestTarget, false
			}
			return bestDirection, bestTarget, true
		}
	}
	return Up, Pos{}, false
}

func distanceToReachableBugWithTurns(p Puzzle, bugs []Bug, start Pos, startDirection Direction, level Terrain, occupied map[Pos]int, allowScorpions bool) (int, Pos, int, bool) {
	type step struct {
		pos       Pos
		direction Direction
		distance  int
		turns     int
	}
	queue := []step{{pos: start, direction: startDirection}}
	var bestStateDistance [BoardSize][BoardSize][4]int
	var bestStateTurns [BoardSize][BoardSize][4]int
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			for dir := range directions {
				bestStateDistance[r][c][dir] = BoardSize*BoardSize + 1
				bestStateTurns[r][c][dir] = BoardSize*BoardSize*2 + 1
			}
		}
	}
	bestStateDistance[start.R][start.C][startDirection] = 0
	bestStateTurns[start.R][start.C][startDirection] = 0
	bestDistance := BoardSize*BoardSize + 1
	bestTurns := BoardSize*BoardSize*2 + 1
	bestTarget := Pos{}
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		if cur.distance+1 > bestDistance {
			break
		}
		for _, dir := range directions {
			if hasWall(p, cur.pos, dir) {
				continue
			}
			next := add(cur.pos, deltas[dir])
			if !inside(next) || p.Terrain[next.R][next.C] != level {
				continue
			}
			if index, blocked := occupied[next]; blocked {
				bug := bugs[index]
				if bug.Kind != Puck && bug.Kind != Scorpion && !bug.Egg {
					turns := cur.turns + scorpionTurnAmount(cur.direction, dir)
					if cur.distance+1 < bestDistance || cur.distance+1 == bestDistance && turns < bestTurns {
						bestDistance = cur.distance + 1
						bestTurns = turns
						bestTarget = next
					}
					continue
				}
				if bug.Kind != Scorpion || bug.Egg || !allowScorpions {
					continue
				}
			}
			distance := cur.distance + 1
			turns := cur.turns + scorpionTurnAmount(cur.direction, dir)
			if distance > bestStateDistance[next.R][next.C][dir] || distance == bestStateDistance[next.R][next.C][dir] && turns >= bestStateTurns[next.R][next.C][dir] {
				continue
			}
			bestStateDistance[next.R][next.C][dir] = distance
			bestStateTurns[next.R][next.C][dir] = turns
			queue = append(queue, step{pos: next, direction: dir, distance: distance, turns: turns})
		}
	}
	if bestDistance <= BoardSize*BoardSize {
		return bestDistance, bestTarget, bestTurns, true
	}
	return 0, Pos{}, 0, false
}

func directionToAdjacentTarget(p Puzzle, from, target Pos) (Direction, bool) {
	if !inside(target) || p.Terrain[from.R][from.C] != p.Terrain[target.R][target.C] {
		return Up, false
	}
	for _, dir := range directions {
		if add(from, deltas[dir]) == target && !hasWall(p, from, dir) {
			return dir, true
		}
	}
	return Up, false
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func buildPath(nodes []searchNode, parent int, last Move) []Move {
	path := make([]Move, nodes[parent].depth+1)
	path[len(path)-1] = last
	for i := len(path) - 2; i >= 0; i-- {
		path[i] = nodes[parent].move
		parent = nodes[parent].parent
	}
	return path
}

type moveStatus byte

const (
	moveInvalid moveStatus = iota
	moveApplied
	moveLost
)

type moveOutcome struct {
	state         State
	move          Move
	status        moveStatus
	reason        string
	scorpionOrder []uint8
	notes         []string
}

func applyMove(p Puzzle, old State, index int, dir Direction) (State, Move, bool) {
	outcome := applyMoveDetailed(p, old, index, dir)
	return outcome.state, outcome.move, outcome.status == moveApplied
}

func applyMoveDetailed(p Puzzle, old State, index int, dir Direction) moveOutcome {
	if !canInitiateMove(old.Bugs[index]) {
		return moveOutcome{state: old, status: moveInvalid, reason: "that object cannot initiate a move"}
	}
	s := cloneState(old)
	for i := range s.Bugs {
		s.Bugs[i].Stunned = false
	}
	p.Walls = s.Walls
	bug := s.Bugs[index]
	from := bug.Pos
	occupied := occupancy(s.Bugs)
	delete(occupied, from)
	var to Pos
	var ok, fell bool
	positionHandled := false
	switch bug.Kind {
	case Bee:
		to, ok, fell = fly(p, bug.Pos, dir, 2, occupied, s.Bugs)
	case Grasshopper:
		to, ok, fell = fly(p, bug.Pos, dir, 1, occupied, s.Bugs)
	case Butterfly:
		to, ok, fell = fly(p, bug.Pos, dir, 3, occupied, s.Bugs)
	case Fly:
		to, ok, fell = flyToPlatform(p, bug.Pos, dir, occupied, s.Bugs)
	case Ant:
		to, ok, fell = moveAnt(p, &s, index, dir, occupied)
		positionHandled = true
	case Ladybird:
		to, ok, fell = walk(p, bug, dir, 2, occupied, false, s.Bugs)
	case PinkLadybird:
		to, ok, fell = walk(p, bug, dir, 3, occupied, false, s.Bugs)
	case Snail:
		to, ok, fell = walk(p, bug, dir, 1, occupied, false, s.Bugs)
	case Caterpillar:
		to, ok, fell = walk(p, bug, dir, 1, occupied, false, s.Bugs)
	case Cockroach:
		to, ok, fell = walk(p, bug, dir, 2, occupied, true, s.Bugs)
	case GoldBeetle:
		to, ok, fell = walkGoldBeetle(p, &s, bug, dir, occupied)
	case Spider:
		to, ok, fell = spider(p, bug, dir, occupied, s.Bugs)
	case Beetle:
		to, ok, fell = beetle(p, &s, index, dir)
	}
	wallsChanged := s.Walls != old.Walls
	entitiesChanged := bugsChanged(old.Bugs, s.Bugs)
	move := Move{Kind: bug.Kind, Count: antCount(bug), From: from, Dir: dir, To: to}
	if fell {
		fallen := bug.Kind
		for _, other := range s.Bugs {
			if !inside(other.Pos) {
				fallen = other.Kind
				break
			}
		}
		return moveOutcome{state: old, move: move, status: moveLost, reason: fmt.Sprintf("%s fell off the board", fallen)}
	}
	if !ok || (to == from && !wallsChanged && !entitiesChanged) {
		return moveOutcome{state: old, move: move, status: moveInvalid, reason: "the bug cannot move in that direction"}
	}
	if !positionHandled {
		s.Bugs[index].Pos = to
	}
	removeGoneEntities(&s)
	notes := consumeStars(&s)
	updatePushedScorpionDirections(old.Bugs, s.Bugs)
	// A Gold Beetle may have changed the walls during the player move.
	p.Walls = s.Walls
	scorpionsOK, scorpionOrder, scorpionNotes := moveScorpionsInOrder(p, &s)
	notes = append(notes, scorpionNotes...)
	if !scorpionsOK {
		return moveOutcome{state: s, move: move, status: moveLost, reason: "a scorpion killed an adjacent bug", scorpionOrder: scorpionOrder, notes: notes}
	}
	removeGoneEntities(&s)
	for i := range s.Bugs {
		s.Bugs[i].Stunned = false
	}
	canonicalize(&s)
	return moveOutcome{state: s, move: move, status: moveApplied, scorpionOrder: scorpionOrder, notes: notes}
}

func moveAnt(p Puzzle, s *State, index int, dir Direction, occupied map[Pos]int) (Pos, bool, bool) {
	start := s.Bugs[index].Pos
	cur := start
	s.Bugs[index].Count = antCount(s.Bugs[index])
	for {
		if hasWall(p, cur, dir) {
			s.Bugs[index].Pos = cur
			return cur, cur != start, false
		}
		next := add(cur, deltas[dir])
		if !inside(next) || p.Terrain[next.R][next.C] == Void {
			return Pos{}, false, true
		}
		if p.Terrain[cur.R][cur.C] == High && p.Terrain[next.R][next.C] == Low {
			to, ok, fell := land(p, next, dir, occupied, s.Bugs)
			if ok {
				s.Bugs[index].Pos = to
			}
			return to, ok, fell
		}
		if p.Terrain[cur.R][cur.C] == Low && p.Terrain[next.R][next.C] == High {
			s.Bugs[index].Pos = cur
			return cur, cur != start, false
		}
		if p.Trampolines[next.R][next.C] {
			to, ok, fell := land(p, next, dir, occupied, s.Bugs)
			if ok {
				s.Bugs[index].Pos = to
			}
			return to, ok, fell
		}
		if other, blocked := occupied[next]; blocked {
			if s.Bugs[other].Kind == Caterpillar && !s.Bugs[other].Egg {
				changed, fell := nudgeCaterpillar(p, s.Bugs, occupied, other, dir)
				s.Bugs[index].Pos = cur
				return cur, changed, fell
			}
			if s.Bugs[other].Kind == Ant && !s.Bugs[other].Egg {
				destinationCount := antCount(s.Bugs[other])
				capacity := uint8(3) - destinationCount
				moving := s.Bugs[index].Count
				joined := moving
				if joined > capacity {
					joined = capacity
				}
				if joined > 0 {
					s.Bugs[other].Count = destinationCount + joined
					s.Bugs[index].Count = moving - joined
					if s.Bugs[index].Count == 0 {
						// Preserve the selected ant's identity long enough for the
						// search to reject a constrained ant that merely joined a
						// group instead of reaching a star.
						if s.Bugs[index].ConstraintID != 0 {
							s.Bugs[other].ConstraintID = s.Bugs[index].ConstraintID
							s.Bugs[other].OneMove = s.Bugs[index].OneMove
							s.Bugs[other].NoLow = s.Bugs[index].NoLow
							s.Bugs[other].NoHigh = s.Bugs[index].NoHigh
						}
						s.Bugs[index].Pos = Pos{-1, -1}
					} else {
						s.Bugs[index].Pos = cur
					}
					return next, true, false
				}
			}
			s.Bugs[index].Pos = cur
			return cur, cur != start, false
		}
		cur = next
	}
}

func walk(p Puzzle, bug Bug, dir Direction, limit int, occupied map[Pos]int, crossesWalls bool, bugs []Bug) (Pos, bool, bool) {
	cur := bug.Pos
	for step := 0; step < limit; step++ {
		if !crossesWalls && hasWall(p, cur, dir) {
			return cur, cur != bug.Pos, false
		}
		next := add(cur, deltas[dir])
		if !inside(next) || p.Terrain[next.R][next.C] == Void {
			return Pos{}, false, true
		}
		// Dropping from high to low changes to landing/bounce behaviour.
		if p.Terrain[cur.R][cur.C] == High && p.Terrain[next.R][next.C] == Low {
			return land(p, next, dir, occupied, bugs)
		}
		if p.Terrain[cur.R][cur.C] == Low && p.Terrain[next.R][next.C] == High {
			return cur, cur != bug.Pos, false
		}
		if p.Trampolines[next.R][next.C] {
			return land(p, next, dir, occupied, bugs)
		}
		if other, blocked := occupied[next]; blocked {
			if bugs[other].Kind == Caterpillar && !bugs[other].Egg {
				changed, fell := nudgeCaterpillar(p, bugs, occupied, other, dir)
				return cur, cur != bug.Pos || changed, fell
			}
			return cur, cur != bug.Pos, false
		}
		cur = next
	}
	return cur, true, false
}

// nudgeCaterpillar attempts one Snail-like step. If another hatched
// Caterpillar blocks it, only the final movable Caterpillar in the chain moves.
func nudgeCaterpillar(p Puzzle, bugs []Bug, occupied map[Pos]int, index int, dir Direction) (bool, bool) {
	start := bugs[index].Pos
	if hasWall(p, start, dir) {
		return false, false
	}
	next := add(start, deltas[dir])
	if !inside(next) || p.Terrain[next.R][next.C] == Void {
		delete(occupied, start)
		bugs[index].Pos = Pos{-1, -1}
		return false, true
	}
	if p.Terrain[start.R][start.C] == Low && p.Terrain[next.R][next.C] == High {
		return false, false
	}
	if p.Terrain[start.R][start.C] == High && p.Terrain[next.R][next.C] == Low || p.Trampolines[next.R][next.C] {
		delete(occupied, start)
		landing, ok, fell := land(p, next, dir, occupied, bugs)
		if fell {
			bugs[index].Pos = Pos{-1, -1}
			return false, true
		}
		if !ok {
			occupied[start] = index
			return false, false
		}
		bugs[index].Pos = landing
		occupied[landing] = index
		return true, false
	}
	if other, blocked := occupied[next]; blocked {
		if bugs[other].Kind == Caterpillar && !bugs[other].Egg {
			return nudgeCaterpillar(p, bugs, occupied, other, dir)
		}
		return false, false
	}
	delete(occupied, start)
	bugs[index].Pos = next
	occupied[next] = index
	return true, false
}

func bugsChanged(before, after []Bug) bool {
	if len(before) != len(after) {
		return true
	}
	for i := range before {
		a, b := before[i], after[i]
		if a.Kind != b.Kind || a.Pos != b.Pos || a.Egg != b.Egg || antCount(a) != antCount(b) || a.Direction != b.Direction || a.ID != b.ID || a.ConstraintID != b.ConstraintID || a.OneMove != b.OneMove || a.NoLow != b.NoLow || a.NoHigh != b.NoHigh {
			return true
		}
	}
	return false
}

func walkGoldBeetle(p Puzzle, s *State, bug Bug, dir Direction, occupied map[Pos]int) (Pos, bool, bool) {
	cur := bug.Pos
	if struckWalls, stop, blocked := goldBeetleBlockedMove(p, cur, dir, occupied, s.Bugs); blocked {
		for _, wall := range struckWalls {
			knockDownWall(&s.Walls, wall, dir)
		}
		return stop, true, false
	}
	for step := 0; step < 2; step++ {
		next := add(cur, deltas[dir])
		if !inside(next) || p.Terrain[next.R][next.C] == Void {
			return Pos{}, false, true
		}
		if p.Terrain[cur.R][cur.C] == Low && p.Terrain[next.R][next.C] == High {
			return cur, cur != bug.Pos, false
		}
		// The beetle crosses this boundary under its own power, so only this
		// walking portion of the move destroys a wall. Later bounce boundaries
		// are airborne and must remain intact.
		if p.Terrain[cur.R][cur.C] == High && p.Terrain[next.R][next.C] == Low {
			knockDownWall(&s.Walls, cur, dir)
			return land(p, next, dir, occupied, s.Bugs)
		}
		if p.Trampolines[next.R][next.C] {
			knockDownWall(&s.Walls, cur, dir)
			return land(p, next, dir, occupied, s.Bugs)
		}
		if other, blocked := occupied[next]; blocked {
			// Even though the obstacle prevents entry, the Gold Beetle has
			// struck this boundary and knocks down any wall on it.
			hadWall := hasWall(p, cur, dir)
			knockDownWall(&s.Walls, cur, dir)
			if s.Bugs[other].Kind == Caterpillar && !s.Bugs[other].Egg {
				changed, fell := nudgeCaterpillar(p, s.Bugs, occupied, other, dir)
				return cur, cur != bug.Pos || hadWall || changed, fell
			}
			return cur, cur != bug.Pos || hadWall, false
		}
		knockDownWall(&s.Walls, cur, dir)
		cur = next
	}
	return cur, true, false
}

func goldBeetleBlockedMove(p Puzzle, start Pos, dir Direction, occupied map[Pos]int, bugs []Bug) ([]Pos, Pos, bool) {
	cur := start
	var struck []Pos
	for step := 0; step < 2; step++ {
		next := add(cur, deltas[dir])
		if !inside(next) || p.Terrain[next.R][next.C] == Void {
			// A missing platform is not a blocking obstacle. Let normal
			// movement cross any preceding wall and then fall.
			return nil, start, false
		}
		if p.Terrain[cur.R][cur.C] == Low && p.Terrain[next.R][next.C] == High {
			// The wall on a low-to-high boundary belongs to the inaccessible
			// high platform. The beetle bumps into the platform before it can
			// strike that wall, so do not include this boundary in struck.
			return struck, cur, len(struck) > 0
		}
		if hasWall(p, cur, dir) {
			struck = append(struck, cur)
		}
		// A high-to-low step (or a trampoline) changes into landing mode
		// before an occupant on that square is considered. The occupant is
		// therefore bounced on, not treated as a blocking ground obstacle.
		// Let the normal movement path destroy the wall on this walking
		// boundary and then perform the landing/bounce.
		if p.Terrain[cur.R][cur.C] == High && p.Terrain[next.R][next.C] == Low || p.Trampolines[next.R][next.C] {
			return nil, start, false
		}
		if other, blocked := occupied[next]; blocked {
			if bugs[other].Kind == Caterpillar && !bugs[other].Egg {
				return nil, start, false
			}
			return struck, cur, len(struck) > 0
		}
		cur = next
	}
	return nil, start, false
}

func fly(p Puzzle, start Pos, dir Direction, distance int, occupied map[Pos]int, bugs []Bug) (Pos, bool, bool) {
	landing := start
	for i := 0; i < distance; i++ {
		landing = add(landing, deltas[dir])
	}
	return land(p, landing, dir, occupied, bugs)
}

func flyToPlatform(p Puzzle, start Pos, dir Direction, occupied map[Pos]int, bugs []Bug) (Pos, bool, bool) {
	landing := add(start, deltas[dir])
	for inside(landing) {
		if p.Terrain[landing.R][landing.C] != Void {
			return land(p, landing, dir, occupied, bugs)
		}
		landing = add(landing, deltas[dir])
	}
	return Pos{}, false, true
}

func land(p Puzzle, landing Pos, dir Direction, occupied map[Pos]int, bugs []Bug) (Pos, bool, bool) {
	for {
		if !inside(landing) || p.Terrain[landing.R][landing.C] == Void {
			return Pos{}, false, true
		}
		j, taken := occupied[landing]
		if !taken && !p.Trampolines[landing.R][landing.C] {
			return landing, true, false
		}
		if taken {
			wasEgg := bugs[j].Egg
			bugs[j].Egg = false
			if bugs[j].Kind == Scorpion && !wasEgg {
				bugs[j].Stunned = true
			}
		}
		landing = add(landing, deltas[dir])
	}
}

func spider(p Puzzle, bug Bug, dir Direction, occupied map[Pos]int, bugs []Bug) (Pos, bool, bool) {
	cur := bug.Pos
	for {
		if hasWall(p, cur, dir) {
			return cur, cur != bug.Pos, false
		}
		next := add(cur, deltas[dir])
		if !inside(next) || p.Terrain[next.R][next.C] == Void {
			return Pos{}, false, true
		}
		if p.Terrain[cur.R][cur.C] == High && p.Terrain[next.R][next.C] == Low {
			return land(p, next, dir, occupied, bugs)
		}
		if p.Terrain[cur.R][cur.C] == Low && p.Terrain[next.R][next.C] == High {
			return cur, cur != bug.Pos, false
		}
		if p.Trampolines[next.R][next.C] {
			return land(p, next, dir, occupied, bugs)
		}
		if other, blocked := occupied[next]; blocked {
			if bugs[other].Kind == Caterpillar && !bugs[other].Egg {
				changed, fell := nudgeCaterpillar(p, bugs, occupied, other, dir)
				return cur, cur != bug.Pos || changed, fell
			}
			return cur, cur != bug.Pos, false
		}
		cur = next
	}
}

func beetle(p Puzzle, s *State, index int, dir Direction) (Pos, bool, bool) {
	start := s.Bugs[index].Pos
	if hasWall(p, start, dir) {
		return start, false, false
	}
	next := add(start, deltas[dir])
	if !inside(next) || p.Terrain[next.R][next.C] == Void {
		return Pos{}, false, true
	}
	if p.Terrain[start.R][start.C] == Low && p.Terrain[next.R][next.C] == High {
		return start, false, false
	}
	occ := occupancy(s.Bugs)
	if p.Terrain[start.R][start.C] == High && p.Terrain[next.R][next.C] == Low {
		delete(occ, start)
		return land(p, next, dir, occ, s.Bugs)
	}
	if _, taken := occ[next]; !taken {
		if p.Trampolines[next.R][next.C] {
			delete(occ, start)
			return land(p, next, dir, occ, s.Bugs)
		}
		return next, true, false
	}
	if p.Terrain[start.R][start.C] == High {
		return highBeetlePush(p, s, start, next, dir, occ)
	}
	// Find the whole contiguous chain and validate its destination before
	// changing anything. This is a low-level chain, so a high platform blocks it.
	chain := []int{}
	cur := next
	for {
		j, taken := occ[cur]
		if !taken {
			break
		}
		chain = append(chain, j)
		dest := add(cur, deltas[dir])
		if hasWall(p, cur, dir) {
			return start, false, false
		}
		if !inside(dest) || p.Terrain[dest.R][dest.C] == Void {
			if canFallWithoutLosing(s.Bugs[j]) {
				movePushChain(s, chain[:len(chain)-1], dir, cur)
				s.Bugs[j].Pos = Pos{-1, -1}
				return next, true, false
			}
			return Pos{}, false, true
		}
		if p.Terrain[cur.R][cur.C] == Low && p.Terrain[dest.R][dest.C] == High {
			return start, false, false
		}
		cur = dest
	}
	landing := cur
	if p.Trampolines[cur.R][cur.C] {
		var ok, fell bool
		landing, ok, fell = land(p, cur, dir, occ, s.Bugs)
		if fell || !ok {
			last := chain[len(chain)-1]
			if fell && canFallWithoutLosing(s.Bugs[last]) {
				movePushChain(s, chain[:len(chain)-1], dir, s.Bugs[last].Pos)
				s.Bugs[last].Pos = Pos{-1, -1}
				return next, true, false
			}
			return Pos{}, false, fell
		}
	}
	movePushChain(s, chain, dir, landing)
	return next, true, false
}

// highBeetlePush pushes only bugs standing at the beetle's high level. When
// the last one is pushed over an edge onto a low platform, that bug enters
// landing mode: it lands if the square is free or bounces over occupants.
func highBeetlePush(p Puzzle, s *State, start, next Pos, dir Direction, occ map[Pos]int) (Pos, bool, bool) {
	chain := []int{}
	cur := next
	for inside(cur) && p.Terrain[cur.R][cur.C] == High {
		j, taken := occ[cur]
		if !taken {
			landing := cur
			if p.Trampolines[cur.R][cur.C] {
				var ok, fell bool
				landing, ok, fell = land(p, cur, dir, occ, s.Bugs)
				if fell || !ok {
					return Pos{}, false, fell
				}
			}
			movePushChain(s, chain, dir, landing)
			return next, true, false
		}
		chain = append(chain, j)
		if hasWall(p, cur, dir) {
			return start, false, false
		}
		cur = add(cur, deltas[dir])
	}
	if len(chain) == 0 {
		// The adjacent bug is on a low platform, so it is not at the high
		// beetle's level and cannot be pushed.
		return start, false, false
	}
	landing, ok, fell := land(p, cur, dir, occ, s.Bugs)
	if fell || !ok {
		last := chain[len(chain)-1]
		if fell && canFallWithoutLosing(s.Bugs[last]) {
			movePushChain(s, chain[:len(chain)-1], dir, s.Bugs[last].Pos)
			s.Bugs[last].Pos = Pos{-1, -1}
			return next, true, false
		}
		return Pos{}, false, fell
	}
	for i := 0; i < len(chain)-1; i++ {
		s.Bugs[chain[i]].Pos = add(s.Bugs[chain[i]].Pos, deltas[dir])
	}
	s.Bugs[chain[len(chain)-1]].Pos = landing
	return next, true, false
}

func movePushChain(s *State, chain []int, dir Direction, lastLanding Pos) {
	if len(chain) == 0 {
		return
	}
	for i := 0; i < len(chain)-1; i++ {
		s.Bugs[chain[i]].Pos = add(s.Bugs[chain[i]].Pos, deltas[dir])
	}
	s.Bugs[chain[len(chain)-1]].Pos = lastLanding
}

func consumeStars(s *State) []string {
	kept := s.Bugs[:0]
	var notes []string
	for _, b := range s.Bugs {
		stars := s.Stars[b.Pos.R][b.Pos.C]
		if b.Kind != Puck && b.Kind != Scorpion && !b.Egg && stars > 0 {
			if b.Kind == Ant {
				count := antCount(b)
				consumed := count
				if consumed > stars {
					consumed = stars
				}
				if consumed == 1 {
					notes = append(notes, fmt.Sprintf("ant merged with star at (%d,%d)", b.Pos.R+1, b.Pos.C+1))
				} else {
					notes = append(notes, fmt.Sprintf("%d ants merged with stars at (%d,%d)", consumed, b.Pos.R+1, b.Pos.C+1))
				}
				if count > stars {
					b.Count = count - stars
					s.Stars[b.Pos.R][b.Pos.C] = 0
					kept = append(kept, b)
				} else {
					s.Stars[b.Pos.R][b.Pos.C] -= count
				}
				continue
			}
			notes = append(notes, fmt.Sprintf("%s merged with star at (%d,%d)", b.Kind, b.Pos.R+1, b.Pos.C+1))
			s.Stars[b.Pos.R][b.Pos.C]--
			continue
		}
		kept = append(kept, b)
	}
	s.Bugs = kept
	return notes
}

func removeGoneEntities(s *State) {
	kept := s.Bugs[:0]
	for _, b := range s.Bugs {
		if b.Kind == Ant && b.Count == 0 {
			continue
		}
		if !canFallWithoutLosing(b) || inside(b.Pos) {
			kept = append(kept, b)
		}
	}
	s.Bugs = kept
}

func remainingBugCount(s State) int {
	count := 0
	for _, b := range s.Bugs {
		if b.Kind != Puck && b.Kind != Scorpion {
			count++
		}
	}
	return count
}

func occupancy(bugs []Bug) map[Pos]int {
	m := make(map[Pos]int, len(bugs))
	for i, b := range bugs {
		m[b.Pos] = i
	}
	return m
}

func cloneState(s State) State {
	s.Bugs = append([]Bug(nil), s.Bugs...)
	return s
}

func canonicalize(s *State) {
	sort.Slice(s.Bugs, func(i, j int) bool {
		if s.Bugs[i].Kind != s.Bugs[j].Kind {
			return s.Bugs[i].Kind < s.Bugs[j].Kind
		}
		if s.Bugs[i].Pos.R != s.Bugs[j].Pos.R {
			return s.Bugs[i].Pos.R < s.Bugs[j].Pos.R
		}
		if s.Bugs[i].Pos.C != s.Bugs[j].Pos.C {
			return s.Bugs[i].Pos.C < s.Bugs[j].Pos.C
		}
		if s.Bugs[i].ID != s.Bugs[j].ID {
			return s.Bugs[i].ID < s.Bugs[j].ID
		}
		return antCount(s.Bugs[i]) < antCount(s.Bugs[j])
	})
}

func stateKey(s State) string {
	return searchStateKey(s, true)
}

func searchStateKey(s State, includeWalls bool) string {
	var b strings.Builder
	for _, bug := range s.Bugs {
		b.WriteByte(byte(bug.Kind))
		b.WriteByte(byte(bug.Pos.R))
		b.WriteByte(byte(bug.Pos.C))
		if bug.Egg {
			b.WriteByte(1)
		} else {
			b.WriteByte(0)
		}
		b.WriteByte(antCount(bug))
		b.WriteByte(bug.ConstraintID)
		var constraints byte
		if bug.OneMove {
			constraints |= 1
		}
		if bug.NoLow {
			constraints |= 2
		}
		if bug.NoHigh {
			constraints |= 4
		}
		b.WriteByte(constraints)
		if bug.Kind == Scorpion {
			b.WriteByte(byte(bug.Direction))
			b.WriteByte(bug.ID)
		}
	}
	b.WriteByte('|')
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			if s.Stars[r][c] > 0 {
				b.WriteByte(byte(r*BoardSize + c + 1))
				b.WriteByte(s.Stars[r][c])
			}
		}
	}
	if includeWalls {
		b.WriteByte('|')
		for r := 0; r < BoardSize; r++ {
			for c := 0; c < BoardSize; c++ {
				b.WriteByte(s.Walls[r][c])
			}
		}
	}
	return b.String()
}

func antCount(bug Bug) uint8 {
	if bug.Kind != Ant {
		return 1
	}
	if bug.Count == 0 {
		return 1
	}
	return bug.Count
}

func add(a, b Pos) Pos  { return Pos{a.R + b.R, a.C + b.C} }
func inside(p Pos) bool { return p.R >= 0 && p.R < BoardSize && p.C >= 0 && p.C < BoardSize }

func hasWall(p Puzzle, from Pos, dir Direction) bool {
	return inside(from) && p.Walls[from.R][from.C]&(1<<dir) != 0
}

func knockDownWall(walls *[BoardSize][BoardSize]uint8, from Pos, dir Direction) {
	next := add(from, deltas[dir])
	walls[from.R][from.C] &^= 1 << dir
	if inside(next) {
		walls[next.R][next.C] &^= 1 << Direction((int(dir)+2)%4)
	}
}
