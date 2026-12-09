# Humbug2 solver

This command-line program reads a human-editable 13x13 puzzle and searches for
a solution with the fewest moves. It normally uses iterative-deepening A*, with
an optional safe breadth-first fallback for pushing-Beetle puzzles. Repeated
board states are pruned, falling moves are discarded, and no branch is searched
beyond `max-moves`.

During A* solving, completed lower bounds are reported with their elapsed time,
total states and search rate. A bound taking more than two seconds also emits
periodic updates showing states searched and the proportion of eligible
top-level move branches completed. Branch percentage is an approximate progress
indicator—the sizes of branches vary and the total number of deeper states
cannot be known before searching them. Once two bounds have completed, the
updates also estimate the next bound's state count from the observed growth
rate. This percentage adapts between bounds and may exceed 100% when a bound
grows more than predicted; it is an indication rather than a completion
guarantee.

### Diagnosing an unsolved puzzle

Run `-diagnose` when a puzzle has no solution and you want to see how close it
can get:

```text
./humbug2 -diagnose puzzles/d67.puzzle
```

The diagnostic explores unique reachable states up to `max-moves`, prints a
move sequence and board for the closest state, lists its remaining bugs and
stars, and reports bug types that never reach any star or stars that are never
consumed. It stops after 30 seconds or two million states and clearly labels a
bounded result; exhausting the reachable graph gives stronger evidence.

## Isometric puzzle editor

Run the local browser editor with a puzzle file:

```text
./humbug2 -edit puzzles/s22.puzzle
```

Then open `http://127.0.0.1:8080`. The editor provides a polished SVG
isometric view, platform/object editing, walls, eggs, zooming and panning. Its
**Export puzzle text** button produces the human-editable puzzle format without
overwriting the source file. Use `-edit-addr HOST:PORT` to choose another local
address.

## Minimising a solved puzzle

Use `-minimise` to remove platforms and walls that are unnecessary for the
embedded solution:

```text
./humbug2 -minimise puzzles/example.puzzle
```

Each candidate removal is retained only when the complete stored solution still
replays and solves the puzzle **and** a safe search finds no solution shorter
than the stored one. This shortest-path check makes minimisation more expensive
than replay alone, especially for large pushing-Beetle puzzles. The source file
is not changed. A complete, paste-ready puzzle is printed to stdout with summary
comments describing the removed coordinates. The previous analysis is omitted
because its board metrics would no longer be valid.

## Puzzle format

```text
# Comment lines use # followed by a space; blank lines are ignored.
max-moves 8
board:
..........
..........
..lo*.....
..........
..........
..........
..........
..........
..........
..........
```

Each board row contains at most thirteen cells:

| Character | Meaning |
|---|---|
| `.` | no platform |
| `o` / `O` | low / high platform |
| `x` / `X` | trampoline on a low / high platform |
| `*` or `1` | one star on a low platform |
| `2` / `3` | two / three stars on a low platform |
| `!` | one star on a high platform |
| `@` / `#` | two / three stars on a high platform |
| `l` / `L` | ladybird on a low / high platform |
| `b` / `B` | bee on a low / high platform |
| `s` / `S` | spider on a low / high platform |
| `t` / `T` | beetle on a low / high platform |
| `n` / `N` | snail on a low / high platform |
| `p` / `P` | Pink Ladybird on a low / high platform |
| `g` / `G` | grasshopper on a low / high platform |
| `f` / `F` | butterfly on a low / high platform |
| `c` / `C` | cockroach on a low / high platform |
| `d` / `D` | Gold Beetle on a low / high platform |
| `u` / `U` | puck on a low / high platform |
| `y` / `Y` | fly on a low / high platform |
| `a` / `A` | ant on a low / high platform |
| `q` / `Q` | scorpion on a low / high platform |
| `k` / `K` | caterpillar on a low / high platform |

Every loaded puzzle is checked against the real app's construction limits:

- at most 10 bugs, including scorpions but excluding pucks;
- at most 40 platforms;
- at most 30 distinct walls; and
- all platforms must fit, after a rotation in 90-degree increments and one
  uniform row/column translation, within the app's isometric board mask:

```text
....o
...ooo
..ooooo
.ooooooo
ooooooooo
.ooooooooo
..ooooooooo
...ooooooooo
....ooooooooo
.....ooooooo
......ooooo
.......ooo
........o
```

The rotation and translation mean puzzle files do not need to use this exact
orientation or these exact coordinates; only the shape and relative positions
of their platforms matter. An incompatible puzzle is rejected before solving,
playback, testing, or interactive play.

The file must contain the same number of goal bugs and stars; pucks and
scorpions are not goal bugs. Coordinates printed in solutions are one-based
`(row,column)` coordinates.

Butterflies fly three squares before landing. Cockroaches walk two squares and
obey normal non-flying height and obstacle rules, but ignore walls during their
own normal movement. Their direct displacement while being pushed is blocked
by walls; like every bug, they can cross walls after entering bounce mode.
Gold Beetles also walk two squares and ignore walls, but permanently remove
each wall crossed during the walking portion of their own movement. After
entering landing/bounce mode they jump over subsequent walls without destroying
them. A bug or puck on the immediately adjacent square prevents all
displacement, but a wall on that same boundary is destroyed and makes the
action a valid go. A void or board edge does not stop the move: the Gold Beetle
falls after attempting its full two-square movement, even if it crossed a wall
and an intermediate star. A direct push cannot carry one through a wall, and a
pushed Gold Beetle never destroys walls. One exception to wall destruction is
a wall between the Gold Beetle's low platform and an adjacent high platform:
the wall belongs to the inaccessible high platform, so bumping into that height
does not destroy it. Conversely, when it walks through a wall while dropping
from high to low, it destroys that wall and enters landing mode. A bug on the
lower square is bounced on rather than treated as a ground obstacle; walls
crossed during that subsequent bounce remain intact. The `d`/`D`
notation uses the final letter of “gold”.
Flies (`y`/`Y`, using the final letter of “fly”) travel until the first platform
in the chosen direction and enter landing mode there. They ignore intervening
voids, walls, and heights, but fall if no platform exists before the board edge.

Ants move like spiders, but ants meeting during normal movement can combine
into groups of at most three. A combined group moves as one unit. If a moving
group would exceed the destination limit, only enough ants join to fill it and
the remainder stop together on the preceding square. Landing or bouncing ants
do not combine; they bounce normally. Stars consume individual ants from a
group, leaving any ants for which no star was available. Puzzle files place
only individual ants (`a`/`A`); combined groups arise during play.

Caterpillars (`k`/`K`) move one square like Snails. When a bug encounters a
hatched Caterpillar as an obstacle during ordinary ground movement, the moving
bug stops and nudges the Caterpillar one square in the same direction. This is
a valid move even if the initiating bug never changes square. Landing or
bouncing on a Caterpillar does not nudge it. If one Caterpillar nudges another,
the effect travels along the contiguous line and only the last movable
Caterpillar moves. A nudged Caterpillar obeys normal Snail rules for walls,
platform height, trampolines, falling, and stars. Caterpillar eggs do not react
to nudges.

Every board cell is exactly one character and board rows must not contain
spaces. For example, this row contains three Snails followed by a low platform
with three stars:

```text
nnn3
```

Each bug that stops on `2`, `3`, `@`, or `#` consumes one star. The other stars
remain available to subsequent bugs. Because `#` is a board character, write
comments as `# ` followed by the comment text; a syntactically valid board row
beginning with `#` is treated as board data.

Trailing void cells may be omitted from every board row, and trailing entirely
void rows may also be omitted. These two boards are therefore equivalent:

```text
*ob.......
o.o*......
..........
..........
..........
..........
..........
..........
..........
..........
```

```text
*ob
o.o*
```

Section headers such as `walls:` or `eggs:` mark the end of a shortened board.

A trampoline cannot hold a bug. When a walking bug enters a trampoline square
(including while crossing it), a flying bug lands on it, or a bug is pushed
onto it, the bug immediately enters bounce mode and tries the next square in
the same direction. Trampolines can be low (`x`) or high (`X`). Normal height
and wall rules apply to the resulting bounce.

### Walls

Walls are listed after the board rows using one-based coordinates and a
direction from that square:

```text
walls:
wall 3 4 right
wall 6 7 up
wall 1 1 up
```

`wall 3 4 right` places a wall between `(3,4)` and `(3,5)`; spelling the same
wall as `wall 3 5 left` has identical behavior. At least one of the two squares
must contain a platform. An outward-facing wall is also allowed on a perimeter
platform, such as `wall 1 1 up`. A wall blocks normal non-flying movement.
Flying bugs ignore walls, and every bug can cross a wall once it is already in
landing/bounce mode. Low and high platform levels do not affect walls.

### Eggs

Any bug placed on the board can start as an egg. List eggs after the board with
one-based coordinates that identify an existing bug:

```text
eggs:
egg 3 4
egg 7 2
```

An egg cannot initiate a move, but it can be pushed and otherwise occupies its
platform like a bug. When another bug lands on it in landing mode, the landing
bug bounces onward and the egg hatches into its normal bug type. The hatched
bug can move on subsequent turns. Egg status travels with a pushed bug. An
unhatched egg does not consume a star when pushed onto it. If another bug then
lands on the egg, it hatches and immediately consumes one star and disappears.
A puzzle cannot declare an egg on a star in its initial state.

### Pucks

Use `u` for a puck on a low platform and `U` for one on a high platform. Pucks
occupy platforms but cannot initiate moves. They can be pushed, serve as bounce
obstacles, and bounce from trampolines like bugs. They never consume stars and
do not count toward winning the puzzle. If a pushed puck falls into a square
without a platform or leaves the board, it disappears and play continues.

### Scorpions

Use `q` for a scorpion on a low platform and `Q` for one on a high platform.
Scorpions cannot be selected for a player move, do not consume stars, and do
not need to remain on the board for the puzzle to be solved. They can be pushed,
can start as eggs, and block and bounce other bugs normally. A scorpion that
falls disappears without losing the puzzle.

Scorpions initially point right. When a puzzle is loaded, a hatched scorpion
adjacent to a same-level target bug turns to face it, provided no wall separates
them. Eggs are not targets. If several targets are adjacent, direction priority
is straight, left, right, then reverse.

After every player move has otherwise completed, the program selects the
hatched scorpion with the shortest distance to its preferred target. Each
candidate first looks for a completely clear route and considers routes through
other scorpions only when no clear route exists. A scorpion with a clear route
always acts before one whose route passes through another scorpion, even when
the blocked route is shorter. Distance is compared within that route class.
After the selected scorpion acts, route classes, target choices, and distances
are recalculated on the resulting board for the scorpions still waiting to act.
For equal distances, the scorpion whose shortest route requires the least
accumulated turning acts first. This includes the initial turn from its current
facing and every bend in the route; a reversal counts as two 90-degree turns.
If still tied, a scorpion whose selected target lies directly ahead along a
straight, unobstructed path wins. Next, a scorpion standing on an unconsumed
star acts before one that is not. After that, the scorpion with the higher row
number wins; on the same row, the lower column number wins. Stable numbering is
retained only as a final fallback, and each scorpion acts at most once during
the automatic phase. An
unstunned scorpion adjacent to a hatched, non-scorpion bug on the same platform
level kills it and loses that search branch, unless a wall separates them. Eggs
and other scorpions are neither targets nor victims. A scorpion landed on
during the current player move is stunned: it neither kills nor moves during
its automatic turn for that move.

When at least two hatched scorpions are active, `-play` and `-play-soln` print
the automatic turn order after each move, for example `Scorpion movement order:
2, 1, 3`.

Board displays render ordinary bugs in bold green, scorpions in bold blue, the
next solution bug in bold red, and stars in yellow. Generated solution lines
and solver stdout include an inline note when a scorpion or puck falls off the
board or a bug merges with a star, such as `7 t r # scorpion 2 fell off board`
or `8 n u # snail merged with star at (3,4)`. Comments in the puzzle file are
ignored during replay.

Otherwise, a scorpion moves one step along a shortest same-level path to the
nearest reachable hatched bug. Walls, occupied non-scorpion squares, and
scorpion eggs block paths. It prefers any wholly clear route, but if none exists
it may plan a future route through other hatched scorpions; it still cannot make
its immediate step onto an occupied square. A scorpion first selects its best
route, including routes whose first square contains another scorpion. If that
selected first square is occupied, it stays still rather than choosing a longer
alternative route. Among equally short routes, it
prefers the route with the least accumulated turning, counting the initial turn
from its current facing direction and every later bend. A 180-degree reversal
counts as two 90-degree turns. A trampoline is treated as an
ordinary empty platform during route selection—the scorpion does not anticipate
its bounce. If it actually steps onto that trampoline, normal landing/bounce
behavior applies and may carry it over blockers or hatch eggs. If total turning
is also equal, competing first steps are preferred in the order
straight ahead, a 90-degree left turn, a 90-degree right turn, then a 180-degree
turn. Its direction becomes the direction of its latest automatic or pushed
movement. If its movement brings it adjacent to its selected target on the same
level without a separating wall, it then turns to face that target. With no
reachable target it stays still.

## Run

Requires Go 1.22 or newer.

```sh
go run . puzzles/example.puzzle
```

The solver uses an exact iterative-deepening A* search when its remaining-bug
lower bound is safe, and prints each lower bound and the number of states
searched. Eggs on stars and Caterpillars contribute zero to the lower bound
because they may score as side effects of another bug's move. States containing
Ants use the conservative one-move-per-group bound because groups can merge and
later consume several stars in one move. By default, the
same search is used for pushing Beetles under the simplifying assumption that
a Beetle move clears at most one goal bug.

Use `-safe` when that assumption may not hold:

```sh
go run . -safe puzzles/example.puzzle
```

To count every distinct shortest move sequence, use `-count-solutions`:

```sh
go run . -count-solutions puzzles/example.puzzle
```

The solver first finds and prints a shortest solution and writes it to the
puzzle file. It then calculates and stores the quick quality analysis described
below. Only after that does it explore all winning move sequences of exactly
that length and print the total, so a long-running count can be interrupted
without losing the first solution. It counts move
sequences rather than distinct final board states, so two different orders
which converge on the same position are both included. Identical suffixes are
memoised rather than explored repeatedly, and the count uses arbitrary-
precision arithmetic. Only one representative solution is written to the
puzzle's `solution:` section. Counting can still take considerably longer than
finding the first solution when a puzzle has a large shortest-depth search
space. `-count-solutions` may be combined with `-safe`.

## Puzzle regression tests

Use `-test` to parse every `.puzzle` file in a directory and replay every
embedded solution from beginning to end:

```sh
go run . -test puzzles
```

The report marks files as `PASS`, `MISSING`, `INVALID`, or `FAIL`. A missing
solution is reported but does not make the command fail; an invalid puzzle or a
solution that no longer completes the puzzle produces a non-zero exit status.
If the directory is omitted, `puzzles` is used.

Solving a puzzle writes the discovered shortest solution back into that puzzle
file. The following resumable shell loop solves every file that still lacks a
solution section:

```sh
for puzzle in puzzles/*.puzzle; do
    if ! grep -qi '^solution:' "$puzzle"; then
        go run . "$puzzle"
    fi
done
```

Stopping the loop is safe: completed files retain their solution sections, and
running the loop again skips them.

Safe mode falls back to breadth-first search for puzzles containing a pushing
Beetle and therefore retains the unconditional shortest-solution guarantee.
For puzzles without one, `-safe` still uses exact iterative-deepening A*.

Or build a reusable binary:

```sh
go build -o humbug2 .
./humbug2 puzzles/example.puzzle
```

When a solution is found, the solver appends or replaces a `solution:` section
at the end of the puzzle file. It preserves the puzzle definition but replaces
any stale `analysis:` and `solution:` sections. The solution contains one
consecutively numbered move per line:

```text
solution:
1 s r
2 t d
3 p 5 2 r
```

The short `TYPE DIRECTION` form is used when exactly one object of that bug
type exists at that point in the solution. If the type is ambiguous, its
one-based row and column are required. An unsuccessful search does not alter
an existing solution section. Because `solution:` consumes the remainder of
the file, it must be the final section.

### Quality and difficulty scoring

A successful solve also adds an `analysis:` section immediately before
`solution:`. To recalculate it later without searching for the solution again,
use:

```sh
go run . -score puzzles/example.puzzle
```

This mode validates and replays the embedded solution, prints the headline
scores, and replaces the stored analysis. Version 2 and later perform bounded searches
from every safe alternative move along the solution. It classifies an
alternative as optimal when it preserves the shortest remaining solution,
as a detour when it remains solvable but needs extra moves, or as a dead end
when it cannot solve within the puzzle's remaining `max-moves` allowance. It
does not remove platforms or otherwise alter the puzzle.

The decision searches share generated moves and known solution-suffix
distances. Puzzle-wide limits of 2,000,000 searched states and 30 seconds of
wall-clock time prevent an exceptionally broad puzzle from monopolising a
batch run. Alternatives not proved by that point are reported separately as
`unresolved-moves`; they are never incorrectly labelled as dead ends. The
stored `analysis-timed-out` field records whether the time limit was reached.
Reaching a limit contributes some difficulty because the search itself found
the choice hard to resolve, but less than a proven misleading or dead-end
branch.

Quality is reported out of 100 and currently combines platform tightness,
interaction rate, use of available special mechanics, manageable puzzle size,
and the balance between setup and scoring moves. Tightness is the percentage
of platform squares occupied or traversed during the solution. Difficulty is
reported out of 10 and combines solution length, average safe choices, object
count, setup work, mechanics used, and the decision landscape. The latter is
weighted most heavily and considers non-optimal choices, forced optimal
choices at branching positions, misleading positions, dead ends, and detour
severity. These are heuristic comparison aids,
not claims about how every human will experience a puzzle. The component
figures are stored as plain text so the formula can be evaluated and tuned as
the puzzle collection grows:

Scorpion puzzles receive an additional cognitive-load component. It considers
the peak and average number of active scorpions, how often they move, how often
several move after the same player move, and their direction changes. This is
an additive difficulty factor because predicting autonomous paths is extra work
which is not represented by the number of moves available to the player.

```text
analysis:
version 3
quality 84
difficulty 5.0
moves 13
platforms 11
visited-platforms 11
...
solution:
1 g r
```

Every `PuzzleAnalysis` field, including its stored name and its effect on the
scores, is documented in [ANALYSIS.md](ANALYSIS.md).

### Collection report

Use `-report` to inspect the stored analysis for every puzzle beneath a
directory without rerunning the scorer:

```sh
go run . -report puzzles
```

The report is ordered by relative filename and includes quality, difficulty,
move count, tightness, interactions, sequencing load, decision-landscape counts and scorpion
load. It flags missing solutions or analysis, stale analysis versions, invalid
files, timeouts, heavily unresolved analysis, low quality, and difficulty
outliers. It also reports metric ranges and potentially similar puzzle
profiles. The directory defaults to `puzzles`.

To produce the terminal report and a CSV from the same scan, use:

```sh
go run . -report -report-csv puzzle-report.csv puzzles
```

`-report-csv` also implies `-report`, so the shorter form below is equivalent:

```sh
go run . -report-csv puzzle-report.csv puzzles
```

The CSV includes explicit validity, solution, analysis-version, timeout, flags,
and error columns in addition to the displayed metrics. It is suitable for a
spreadsheet or further scripting and is replaced atomically after the complete
report has been generated.

### Search constraints

To import a solved link from the real Humbug2 app, set `max-moves` to the
solution's exact length and add a `humbug2-link` directive after the board,
walls, eggs and constraints (before any `prefix:`, `analysis:` or `solution:`
section):

```text
max-moves 22
board:
...
humbug2-link https://humbug2.com/level/#...
```

Run `go run . -extract-link puzzles/example.puzzle`. The command tests the
possible bit alignments and board placements, replays the decoded moves, and
writes a complete `solution:` section only if it finds one unambiguous solved
sequence. It does not decode or compare the board stored inside the link, so
the puzzle board must match the app's board. If rotationally equivalent
solutions replay on a symmetric board, the command prefers the puzzle's
unrotated orientation. A `prefix:` can disambiguate other valid decodings.

If the opening moves are known, put them after the other directives in a
numbered `prefix:` section. The solver replays and validates them, then searches
only continuations of that exact opening. `max-moves` counts the whole solution,
including the prefix. A completed solution is still written as a full numbered
`solution:` section; the prefix remains in the file for later searches.

```text
prefix:
1 t 2 4 d
2 t 4 6 u
```

Use the same move syntax as a solution. Search progress shows absolute move
counts. The result is shortest **among solutions with this prefix**; remove the
section to search all possible openings.

An optional `constraints:` section can restrict the solver's search. The
`onemove ROW COLUMN` directive identifies a player-movable bug by its starting
coordinate:

```text
constraints:
onemove 1 3
nolow 4 6
nohigh 3 4
scorpion-off-by 8 5 4
hatch-by 6 3 2
score-by 12 4 7
```

The coordinate is one-based. Other bugs may move first, and the marked bug may
be pushed in the meantime. Once the marked bug is selected for its own first
move, that move must remove it by reaching a star; otherwise that search branch
is discarded. Multiple bugs may each have an `onemove` constraint.

The `nolow ROW COLUMN` and `nohigh ROW COLUMN` directives discard a branch if
the marked bug finishes one of its own moves on a low or high platform,
respectively. A bug that reaches a star and disappears has not finished on the
platform, so that move is allowed. Constraint types may be combined on the same
bug, and their coordinates always refer to the starting board.

The deadline directives use `NAME MOVE ROW COLUMN`, with an inclusive move
number. `scorpion-off-by` requires that scorpion to have left the board,
`hatch-by` requires an initially egged bug to have hatched, and `score-by`
requires a goal bug to have reached a star and disappeared. The coordinates
identify the object on the starting board and follow it if pushed. Put `eggs:`
before `constraints:` when using `hatch-by`. These directives prune search
branches; they do not change the game's movement rules.

Use `-profile` when solving to print attempted and legal moves, duplicate,
heuristic and deadline prunes, successor cache hits and misses, and cumulative
time spent simulating moves, finding scorpion routes, computing heuristics and
building state keys. Scorpion route time is included in move time.

The A* move cache now uses an approximate memory budget rather than a fixed
number of states. It defaults to 512 MiB and retains generated moves across
successive bounds. Set `-cache-mb N` to change the budget, or `-cache-mb 0` to
disable the cache. `-profile` shows the estimated cache size, entries, hits,
misses, and entries skipped when the budget is full. The budget is an estimate
of cache allocations, not a hard limit on total process memory.

A separate failed-state table carries proven failures from completed A* bounds
into later bounds. It defaults to an estimated 256 MiB; `-fail-cache-mb N`
changes that budget and `-fail-cache-mb 0` disables the table. `-profile`
reports its proof count and pruning hits. The table does not affect `-safe`
BFS or solution counting. It preserves the existing shortest-solution search,
but may only provide a modest speedup on puzzles with very large search trees.

### Interactive play

Use `-play` to inspect and play a puzzle manually:

```sh
go run . -play puzzles/example.puzzle
```

Manual moves use the same notation as solution files. If a bug type is unique,
coordinates may be omitted; otherwise they are required. Both short and full
directions are accepted:

```text
s r
p 5 2 r
p 5 2 right
```

Coordinate-only input such as `5 2 r` is not accepted.

After every move the program prints a coordinate-labelled board, remaining
walls, move number, and whether the puzzle is in progress, solved, or lost.
Walls are also drawn directly between cells with Unicode box-drawing characters,
including walls on the outside edge of the rendered board; the textual wall
list remains underneath as a diagnostic reference.
The display extends from `(1,1)` to the puzzle's lowest and rightmost platform,
omitting unused trailing rows and columns while retaining leading dots for an
offset board.
Scorpions are displayed with their stable number and direction, such as `q1>`;
eggs use an `e` suffix and grouped ants use their count. Enter `undo` to restore
the previous state, including after the puzzle is over. Bugs and other objects
are shown in bold green, while star markers are yellow. Enter `help` or `quit`
for the other interactive commands.

### Solution playback

Use `-play-soln` to validate and step through the puzzle's embedded solution:

```sh
go run . -play-soln puzzles/d12.puzzle
```

Use the right arrow key to advance one move, the left arrow key to go back, and
`q` to quit; no Enter key is needed. When input is redirected rather than read
from a terminal, the line commands `right`/`r`, `left`/`l`, and `quit` remain
available. The complete board is displayed at every step. The next bug to move
is bold red and followed by an arrow indicating its direction; other bugs are
bold green, and star markers (`*`, `2`, `!`, `@`, `#`, and so on) are yellow. Playback
rejects malformed moves, ambiguous shorthand, illegal moves, and files that do
not finish the puzzle.

The solver implements the rules in `game-rules.md`. Where those rules are
implicit, it uses these interpretations:

- walking bugs fall as soon as they enter a square without a platform;
- a bee ignores terrain while flying, then bounces over occupied landing
  platforms; a missing landing platform causes it to fall;
- a bouncing bug can land on either a low or a high platform;
- a blocked move that travels zero squares is not a move;
- every bug that comes to rest on a star disappears, including a pushed bug;
- pushed bugs must obey the low-to-high restriction, while a push into a void
  is a losing branch;
- a beetle on a high platform can push only bugs on contiguous high platforms;
  the final pushed bug enters landing mode if it drops to a low platform;
- after a non-flying bug drops from high to low, it is in landing mode and
  bounces forward over occupied platforms, as specified by the rules.
