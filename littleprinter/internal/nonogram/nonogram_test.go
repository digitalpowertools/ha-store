package nonogram

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateUnique(t *testing.T) {
	for _, diff := range []Difficulty{Easy, Medium, Hard} {
		p := Generate(SeedFor("2026-11-19", diff.Name), diff.Size)
		if p.N != diff.Size {
			t.Fatalf("%s: size %d, want %d", diff.Name, p.N, diff.Size)
		}
		// The clues must line-solve to exactly the stored solution.
		if !solve(p.RowClues, p.ColClues, p.N) {
			t.Errorf("%s: clues do not determine a unique solution", diff.Name)
		}
		// Clues must match the solution (guards against clue/grid drift).
		if got := clues(p.Solution); !sameClues(got, p.RowClues) {
			t.Errorf("%s: row clues do not match solution", diff.Name)
		}
		if got := clues(transpose(p.Solution)); !sameClues(got, p.ColClues) {
			t.Errorf("%s: column clues do not match solution", diff.Name)
		}
	}
}

func sameClues(a, b [][]int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

func TestDeterministic(t *testing.T) {
	a := Generate(SeedFor("2026-11-19", "hard"), Hard.Size)
	b := Generate(SeedFor("2026-11-19", "hard"), Hard.Size)
	if len(a.RowClues) != len(b.RowClues) {
		t.Fatal("same seed produced different puzzles")
	}
	for i := range a.RowClues {
		if !sameClues([][]int{a.RowClues[i]}, [][]int{b.RowClues[i]}) {
			t.Fatal("same seed produced different puzzles")
		}
	}
	c := Generate(SeedFor("2026-11-20", "hard"), Hard.Size)
	if sameClues(c.RowClues, a.RowClues) {
		t.Fatal("different dates produced identical puzzles")
	}
}

func TestPuzzleNumber(t *testing.T) {
	if got := PuzzleNumber("2026-01-01"); got != 0 {
		t.Errorf("2026-01-01 → %d, want 0", got)
	}
	if got := PuzzleNumber("2026-11-19"); got != 322 {
		t.Errorf("2026-11-19 → %d, want 322", got)
	}
}

func TestVisualRender(t *testing.T) {
	p := Generate(SeedFor("2026-11-19", "medium"), Medium.Size)
	png1 := RenderPNG(p, "2026-11-19", "medium", false)
	out := filepath.Join("testdata", "out")
	_ = os.MkdirAll(out, 0o755)
	_ = os.WriteFile(filepath.Join(out, "nonogram.png"), png1, 0o644)
	_ = os.WriteFile(filepath.Join(out, "nonogram_solution.png"),
		RenderPNG(p, "2026-11-19", "medium", true), 0o644)

	// Decode sanity: valid PNG, paper width.
	img, err := png.Decode(bytes.NewReader(png1))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != paperW {
		t.Fatalf("width %d, want %d", img.Bounds().Dx(), paperW)
	}
}
