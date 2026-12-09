package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	edit := flag.Bool("edit", false, "open a browser-based isometric puzzle editor")
	editAddr := flag.String("edit-addr", "127.0.0.1:8080", "address for the browser editor")
	minimise := flag.Bool("minimise", false, "remove platforms and walls unused by the stored solution")
	diagnose := flag.Bool("diagnose", false, "explain how close an unsolved puzzle gets and likely blockers")
	play := flag.Bool("play", false, "play the puzzle interactively instead of solving it")
	playSolution := flag.Bool("play-soln", false, "step through the solution section in the puzzle file")
	extractLink := flag.Bool("extract-link", false, "extract and replay the solution in humbug2-link")
	testPuzzles := flag.Bool("test", false, "replay embedded solutions in every .puzzle file in a directory")
	reportPuzzles := flag.Bool("report", false, "report stored quality and difficulty analysis for a puzzle directory")
	reportCSV := flag.String("report-csv", "", "write the collection report rows to this CSV file")
	safe := flag.Bool("safe", false, "use exact BFS for puzzles containing pushing beetles")
	profileSearch := flag.Bool("profile", false, "show search work and timing counters")
	cacheMB := flag.Int("cache-mb", 512, "approximate memory budget in MiB for cached A* moves (0 disables cache)")
	failCacheMB := flag.Int("fail-cache-mb", 256, "approximate memory budget in MiB for proven failed states (0 disables table)")
	countSolutions := flag.Bool("count-solutions", false, "count all distinct shortest solution sequences")
	score := flag.Bool("score", false, "score the quality and difficulty of an embedded solution without solving")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [-play | -play-soln | -score | -extract-link | -edit | -minimise | -diagnose] [-safe] [-profile] [-cache-mb N] [-fail-cache-mb N] [-count-solutions] PUZZLE\n", os.Args[0])
		fmt.Fprintf(flag.CommandLine.Output(), "       %s -test [PUZZLE-DIRECTORY]\n", os.Args[0])
		fmt.Fprintf(flag.CommandLine.Output(), "       %s -report [-report-csv FILE] [PUZZLE-DIRECTORY]\n", os.Args[0])
		fmt.Fprintln(flag.CommandLine.Output(), "Find a shortest Humbug2 solution up to the puzzle's max-moves limit.")
	}
	flag.Parse()
	if *cacheMB < 0 {
		fatal(fmt.Errorf("-cache-mb must be non-negative"))
	}
	if *failCacheMB < 0 {
		fatal(fmt.Errorf("-fail-cache-mb must be non-negative"))
	}
	if *edit {
		if flag.NArg() != 1 || *play || *playSolution || *score || *extractLink || *minimise || *diagnose || *testPuzzles || *reportPuzzles || *reportCSV != "" || *safe || *countSolutions {
			flag.Usage()
			os.Exit(2)
		}
		if err := runPuzzleEditor(flag.Arg(0), *editAddr); err != nil {
			fatal(err)
		}
		return
	}
	reportMode := *reportPuzzles || *reportCSV != ""
	if *testPuzzles || reportMode {
		if *testPuzzles && reportMode || *play || *playSolution || *score || *extractLink || *minimise || *diagnose || *safe || *countSolutions || flag.NArg() > 1 {
			flag.Usage()
			os.Exit(2)
		}
		dir := "puzzles"
		if flag.NArg() == 1 {
			dir = flag.Arg(0)
		}
		var err error
		if reportMode {
			err = reportPuzzleDirectoryWithCSV(dir, os.Stdout, *reportCSV)
		} else {
			err = testPuzzleDirectory(dir, os.Stdout)
		}
		if err != nil {
			fatal(err)
		}
		return
	}
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if *play && *playSolution || *score && (*play || *playSolution || *countSolutions) || *countSolutions && (*play || *playSolution) {
		fatal(fmt.Errorf("-play, -play-soln, -score, and -count-solutions cannot be combined"))
	}
	f, err := os.Open(flag.Arg(0))
	if err != nil {
		fatal(err)
	}
	p, err := ParsePuzzle(f)
	closeErr := f.Close()
	if err != nil {
		fatal(fmt.Errorf("parse puzzle: %w", err))
	}
	if closeErr != nil {
		fatal(fmt.Errorf("close puzzle: %w", closeErr))
	}
	if *extractLink {
		if *play || *playSolution || *score || *minimise || *diagnose || *edit || *testPuzzles || *reportPuzzles || *safe || *countSolutions {
			fatal(fmt.Errorf("-extract-link cannot be combined with another mode"))
		}
		moves, err := ExtractHumbug2Solution(p)
		if err != nil {
			fatal(err)
		}
		if err := writePuzzleSolution(flag.Arg(0), p, moves); err != nil {
			fatal(err)
		}
		for i, move := range moves {
			fmt.Printf("%d. %s\n", i+1, move)
		}
		fmt.Printf("Extracted %d moves; solution written to %s\n", len(moves), flag.Arg(0))
		return
	}
	if *minimise {
		if *play || *playSolution || *score || *diagnose || *safe || *countSolutions {
			fatal(fmt.Errorf("-minimise cannot be combined with another mode"))
		}
		if err := MinimisePuzzle(p, os.Stdout); err != nil {
			fatal(fmt.Errorf("minimise %s: %w", flag.Arg(0), err))
		}
		return
	}
	if *diagnose {
		if *play || *playSolution || *score || *safe || *countSolutions {
			fatal(fmt.Errorf("-diagnose cannot be combined with another mode"))
		}
		if err := DiagnosePuzzle(p, os.Stdout); err != nil {
			fatal(fmt.Errorf("diagnose %s: %w", flag.Arg(0), err))
		}
		return
	}
	if *play {
		Play(p, os.Stdin, os.Stdout)
		return
	}
	if *playSolution {
		if err := PlaySolution(p, os.Stdin, os.Stdout); err != nil {
			fatal(fmt.Errorf("play solution in %s: %w", flag.Arg(0), err))
		}
		return
	}
	if *score {
		replay, err := readSolution(p)
		if err != nil {
			fatal(fmt.Errorf("score %s: %w", flag.Arg(0), err))
		}
		fmt.Println("Analyzing solution and alternative moves...")
		analysis, err := AnalyzePuzzle(p, replay.moves)
		if err != nil {
			fatal(fmt.Errorf("score %s: %w", flag.Arg(0), err))
		}
		if err := writePuzzleAnalysis(flag.Arg(0), analysis); err != nil {
			fatal(fmt.Errorf("write analysis to %s: %w", flag.Arg(0), err))
		}
		printPuzzleAnalysis(os.Stdout, analysis)
		fmt.Printf("Analysis written to %s\n", flag.Arg(0))
		return
	}
	profile := &SearchProfile{}
	lastProfileReport := time.Now()
	cacheBytes := int64(*cacheMB) << 20
	if *cacheMB == 0 {
		cacheBytes = -1
	}
	failCacheBytes := int64(*failCacheMB) << 20
	if *failCacheMB == 0 {
		failCacheBytes = -1
	}
	options := SolveOptions{Safe: *safe, CacheBytes: cacheBytes, FailCacheBytes: failCacheBytes, Progress: func(progress SearchProgress) {
		if *profileSearch && time.Since(lastProfileReport) >= 10*time.Second {
			fmt.Printf("Profile so far: %d attempted, %d legal, %d duplicate, %d heuristic, %d deadline prunes; failed-state table %d entries/~%d MiB, %d hits; move cache %d entries/~%d MiB, %d hits/%d misses; move time %s (scorpion paths %s)\n", profile.Generated, profile.Legal, profile.DuplicatePrunes, profile.HeuristicPrunes, profile.DeadlinePrunes, profile.FailEntries, profile.FailBytes>>20, profile.FailHits, profile.CacheEntries, profile.CacheBytes>>20, profile.CacheHits, profile.CacheMisses, profile.MoveTime.Round(time.Second), profile.ScorpionPathTime.Round(time.Second))
			lastProfileReport = time.Now()
		}
		switch progress.Algorithm {
		case "astar":
			levelTime := progress.LevelElapsed.Round(100 * time.Millisecond)
			totalTime := progress.TotalElapsed.Round(100 * time.Millisecond)
			if progress.LevelComplete {
				if progress.LevelElapsed < 100*time.Millisecond {
					fmt.Printf("Lower bound %d complete: %d state(s), %s (%d total, %s overall)\n",
						progress.Depth, progress.States, levelTime, progress.TotalStates, totalTime)
				} else {
					fmt.Printf("Lower bound %d complete: %d state(s), %s (%.0f states/s; %d total, %s overall)\n",
						progress.Depth, progress.States, levelTime, progress.StatesPerSec, progress.TotalStates, totalTime)
				}
			} else if progress.WorkTotal > 0 {
				percent := 100 * float64(progress.WorkDone) / float64(progress.WorkTotal)
				if progress.EstimatedStates > 0 {
					estimatedPercent := 100 * float64(progress.States) / float64(progress.EstimatedStates)
					fmt.Printf("Lower bound %d: ~%.0f%% of estimated states (%d/~%d); %.0f%% of root branches (%d/%d), %s (%.0f states/s)\n",
						progress.Depth, estimatedPercent, progress.States, progress.EstimatedStates,
						percent, progress.WorkDone, progress.WorkTotal, levelTime, progress.StatesPerSec)
				} else {
					fmt.Printf("Lower bound %d: %.0f%% of root branches (%d/%d), %d state(s), %s (%.0f states/s)\n",
						progress.Depth, percent, progress.WorkDone, progress.WorkTotal, progress.States, levelTime, progress.StatesPerSec)
				}
			} else {
				fmt.Printf("Lower bound %d: %d state(s), %s (%.0f states/s)\n",
					progress.Depth, progress.States, levelTime, progress.StatesPerSec)
			}
		case "bfs-progress":
			percent := 100 * float64(progress.WorkDone) / float64(progress.WorkTotal)
			fmt.Printf("Depth %d: %.0f%% of frontier (%d/%d), %d discovered state(s), %s (%.0f states/s)\n",
				progress.Depth, percent, progress.WorkDone, progress.WorkTotal, progress.TotalStates,
				progress.LevelElapsed.Round(100*time.Millisecond), progress.StatesPerSec)
		default:
			fmt.Printf("Depth %d: %d state(s) (%d total)\n", progress.Depth, progress.States, progress.TotalStates)
		}
	}}
	if *profileSearch {
		options.Profile = profile
	}
	moves, solved := SolveWithOptions(p, options)
	if *profileSearch {
		fmt.Printf("Search profile: %d attempted, %d legal, %d duplicate prunes, %d heuristic prunes, %d deadline prunes; cache %d entries/~%d MiB, %d hits/%d misses, %d skipped\n", profile.Generated, profile.Legal, profile.DuplicatePrunes, profile.HeuristicPrunes, profile.DeadlinePrunes, profile.CacheEntries, profile.CacheBytes>>20, profile.CacheHits, profile.CacheMisses, profile.CacheSkipped)
		fmt.Printf("Failed-state table: %d proofs/~%d MiB, %d hits, %d skipped\n", profile.FailEntries, profile.FailBytes>>20, profile.FailHits, profile.FailSkipped)
		fmt.Printf("Search time: moves %s (scorpion paths %s), heuristic %s, state keys %s\n", profile.MoveTime.Round(time.Millisecond), profile.ScorpionPathTime.Round(time.Millisecond), profile.HeuristicTime.Round(time.Millisecond), profile.KeyTime.Round(time.Millisecond))
	}
	if !solved {
		fmt.Printf("No solution within %d moves.\n", p.MaxMoves)
		return
	}
	moveNotes, err := solutionMoveNotes(p, moves)
	if err != nil {
		fatal(fmt.Errorf("format solution output: %w", err))
	}
	if err := writePuzzleSolution(flag.Arg(0), p, moves); err != nil {
		fatal(fmt.Errorf("write solution to %s: %w", flag.Arg(0), err))
	}
	fmt.Printf("Shortest solution: %d move(s)\n", len(moves))
	for i, move := range moves {
		fmt.Printf("%d. %s", i+1, move)
		if len(moveNotes[i]) > 0 {
			fmt.Printf(" # %s", strings.Join(moveNotes[i], "; "))
		}
		fmt.Println()
	}
	fmt.Printf("Solution written to %s\n", flag.Arg(0))
	fmt.Println("Analyzing solution and alternative moves...")
	analysis, err := AnalyzePuzzle(p, moves)
	if err != nil {
		fatal(fmt.Errorf("score solution: %w", err))
	}
	if err := writePuzzleAnalysis(flag.Arg(0), analysis); err != nil {
		fatal(fmt.Errorf("write analysis to %s: %w", flag.Arg(0), err))
	}
	printPuzzleAnalysis(os.Stdout, analysis)
	fmt.Printf("Analysis written to %s\n", flag.Arg(0))
	if *countSolutions {
		fmt.Printf("Counting distinct solutions of length %d...\n", len(moves))
		count := CountSolutionsAtDepth(p, len(moves), *safe)
		fmt.Printf("Distinct shortest solutions: %s\n", count)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "humbug2:", err)
	os.Exit(1)
}
