// Package nonogram generates and renders daily nonogram (picross)
// puzzles for the Little Printer. Like sudoku, puzzles are
// deterministic: the seed derives from the calendar date (plus
// difficulty), so the same day always prints the same puzzle.
//
// Only puzzles with a unique solution — one reachable by pure line
// solving — are accepted; generation retries until it finds one. At
// these sizes (5-7) that takes a handful of attempts at most.
package nonogram

import (
	"fmt"
	"math/rand"
	"time"
)

// Puzzle is a generated nonogram: the clues plus the (unique) solution.
type Puzzle struct {
	N        int      `json:"n"`
	RowClues [][]int  `json:"row_clues"`
	ColClues [][]int  `json:"col_clues"`
	Solution [][]bool `json:"solution"`
}

// Difficulty presets: grid edge length. Bigger = harder.
type Difficulty struct {
	Name string
	Size int
}

var (
	Easy   = Difficulty{"easy", 5}
	Medium = Difficulty{"medium", 6}
	Hard   = Difficulty{"hard", 7}
)

// DifficultyByName maps a query parameter to a preset.
func DifficultyByName(name string) (Difficulty, error) {
	switch name {
	case "", "medium", "normal":
		return Medium, nil
	case "easy":
		return Easy, nil
	case "hard":
		return Hard, nil
	default:
		return Difficulty{}, fmt.Errorf("unknown difficulty %q (want easy, medium or hard)", name)
	}
}

// Generate creates a puzzle of edge n with a unique solution, seeded
// by seed. Panics only if no puzzle is found in a very large number of
// attempts, which cannot realistically happen at these sizes.
func Generate(seed int64, n int) *Puzzle {
	rng := rand.New(rand.NewSource(seed))
	for tries := 0; tries < 1_000_000; tries++ {
		grid := randomGrid(rng, n)
		rc, cc := clues(grid), clues(transpose(grid))
		if hasEmptyLine(rc) || hasEmptyLine(cc) {
			continue // an empty row/column is no fun on paper this small
		}
		if solve(rc, cc, n) {
			return &Puzzle{N: n, RowClues: rc, ColClues: cc, Solution: grid}
		}
	}
	panic("nonogram: no uniquely-solvable grid found")
}

// randomGrid returns a random n×n grid with ~50% fill.
func randomGrid(rng *rand.Rand, n int) [][]bool {
	g := make([][]bool, n)
	for r := range g {
		g[r] = make([]bool, n)
		for c := range g[r] {
			g[r][c] = rng.Intn(2) == 1
		}
	}
	return g
}

func transpose(g [][]bool) [][]bool {
	n := len(g)
	t := make([][]bool, n)
	for c := range t {
		t[c] = make([]bool, n)
		for r := range t[c] {
			t[c][r] = g[r][c]
		}
	}
	return t
}

func hasEmptyLine(clues [][]int) bool {
	for _, cl := range clues {
		if len(cl) == 0 {
			return true
		}
	}
	return false
}

// clues computes the run-length clue for each line of a square grid.
func clues(g [][]bool) [][]int {
	n := len(g)
	out := make([][]int, n)
	for r, line := range g {
		var runs []int
		count := 0
		for _, v := range line {
			if v {
				count++
			} else if count > 0 {
				runs = append(runs, count)
				count = 0
			}
		}
		if count > 0 {
			runs = append(runs, count)
		}
		out[r] = runs
	}
	return out
}

// solve reports whether the clues determine the solution uniquely via
// line solving (constraint propagation over all consistent line
// patterns). Tractable here because a line has at most 2^7 patterns.
func solve(rowClues, colClues [][]int, n int) bool {
	known := make([]int8, n*n) // -1 unknown, 0 empty, 1 filled
	for i := range known {
		known[i] = -1
	}

	// patternsFor enumerates all grid patterns of one line matching its clue.
	patternsFor := func(clues []int) [][]int8 {
		var out [][]int8
		for bits := 0; bits < 1<<n; bits++ {
			var pat []int8
			ok := true
			run, idx := 0, 0
			for c := 0; c < n; c++ {
				v := int8(0)
				if bits&(1<<c) != 0 {
					v = 1
					run++
				} else {
					if run > 0 {
						if idx >= len(clues) || int(run) != clues[idx] {
							ok = false
							break
						}
						idx++
					}
					run = 0
				}
				pat = append(pat, v)
			}
			if !ok || run > 0 {
				if run > 0 && (idx >= len(clues) || int(run) != clues[idx]) {
					ok = false
				} else if run > 0 {
					idx++
				}
			}
			if !ok || idx != len(clues) {
				continue
			}
			out = append(out, pat)
		}
		return out
	}

	line := func(cells []int, pats [][]int8) bool {
		// Filter to patterns consistent with what is known so far.
		var consistent [][]int8
		for _, p := range pats {
			ok := true
			for i, c := range cells {
				if known[c] != -1 && known[c] != p[i] {
					ok = false
					break
				}
			}
			if ok {
				consistent = append(consistent, p)
			}
		}
		if len(consistent) == 0 {
			return false // contradiction — should not happen for our own clues
		}
		changed := false
		for i, c := range cells {
			first := consistent[0][i]
			same := true
			for _, p := range consistent[1:] {
				if p[i] != first {
					same = false
					break
				}
			}
			if same && known[c] == -1 {
				known[c] = first
				changed = true
			}
		}
		return changed
	}

	changed := true
	for changed {
		changed = false
		for r := 0; r < n; r++ {
			cells := make([]int, n)
			for c := range cells {
				cells[c] = r*n + c
			}
			if line(cells, patternsFor(rowClues[r])) {
				changed = true
			}
		}
		for c := 0; c < n; c++ {
			cells := make([]int, n)
			for r := range cells {
				cells[r] = r*n + c
			}
			if line(cells, patternsFor(colClues[c])) {
				changed = true
			}
		}
	}
	for _, k := range known {
		if k == -1 {
			return false // still ambiguous — multiple solutions
		}
	}
	return true
}

// PuzzleNumber returns days since 2026-01-01 for the given date
// (YYYY-MM-DD) — the same numbering the sudoku printouts use.
func PuzzleNumber(date string) int {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return 0
	}
	return int(t.Sub(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)).Hours() / 24)
}

// SeedFor hashes date+difficulty into a stable int64 seed, salted so
// nonogram and sudoku of the same date differ.
func SeedFor(date, difficulty string) int64 {
	const (
		offset64 = -3750763034362895579 // FNV-1a offset basis (2^64 + offset)
		prime64  = 1099511628211
	)
	h := int64(offset64)
	for _, c := range "nonogram\x00" + date + "\x00" + difficulty {
		h ^= int64(c)
		h *= prime64
	}
	return h
}
