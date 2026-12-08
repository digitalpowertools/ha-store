package nonogram

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Layout constants for the 384px paper.
const (
	paperW     = 384
	marginX    = 12
	headerH    = 36
	cell       = 44          // px per cell → 7x7 grid is 308 wide
	thinLine   = 2           // every-cell lines
	thickLine  = 4           // outer border
	clueSize   = 13          // clue digits font size
	clueLineH  = 16          // vertical spacing for column clues
	headerSize = 20
	footerH    = 30
)

// RenderPNG draws the nonogram to a PNG, 384px wide: column clues
// above the grid, row clues left of it, header (title/date/puzzle no.)
// and footer. The solution render fills in the grid.
func RenderPNG(p *Puzzle, date string, difficulty string, solution bool) []byte {
	n := p.N
	gridW, gridH := n*cell, n*cell

	// Row-clue gutter width (right-aligned text, 6px gap to the grid).
	rcw := 0
	for _, cl := range p.RowClues {
		s := clueString(cl)
		if w := textWidth(s, clueSize); w > rcw {
			rcw = w
		}
	}
	rcw += 6
	// Column-clue gutter height (bottom-aligned stacks, 4px gap).
	maxRuns := 0
	for _, cl := range p.ColClues {
		if len(cl) > maxRuns {
			maxRuns = len(cl)
		}
	}
	topH := (maxRuns-1)*clueLineH + 24

	// Center the clue+grid block horizontally.
	gx0 := (paperW-rcw-gridW)/2 + rcw
	gy0 := headerH + topH

	h := headerH + topH + gridH + footerH
	dst := image.NewRGBA(image.Rect(0, 0, paperW, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)

	title := "NONOGRAM"
	if solution {
		title += " — SOLUTION"
	} else {
		title += " · " + difficulty
	}
	drawText(dst, title, headerSize, marginX, 4, false)
	// Right-aligned puzzle number on the same line.
	info := fmt.Sprintf("no. %d", PuzzleNumber(date))
	w := textWidth(info, headerSize)
	drawText(dst, info, headerSize, paperW-marginX-w, 4, false)

	// Filled cells (solution only), drawn under the grid lines.
	if solution {
		for r := 0; r < n; r++ {
			for c := 0; c < n; c++ {
				if p.Solution[r][c] {
					x0 := gx0 + c*cell
					y0 := gy0 + r*cell
					draw.Draw(dst, image.Rect(x0, y0, x0+cell, y0+cell), image.Black, image.Point{}, draw.Src)
				}
			}
		}
	}

	// Grid lines: thin everywhere, a thick outer border.
	line := func(pos int, thick bool) {
		t := thinLine
		if thick {
			t = thickLine
		}
		off := t / 2
		if pos == 0 {
			off = 0
		} else if pos == n {
			off = t
		}
		// Vertical line, shifted so thick lines stay inside the grid.
		if x0 := gx0 + pos*cell; x0-off >= 0 {
			draw.Draw(dst, image.Rect(x0-off, gy0, x0-off+t, gy0+gridH), image.Black, image.Point{}, draw.Src)
		}
		// Horizontal line.
		if y0 := gy0 + pos*cell; y0-off >= 0 {
			draw.Draw(dst, image.Rect(gx0, y0-off, gx0+gridW, y0-off+t), image.Black, image.Point{}, draw.Src)
		}
	}
	for i := 0; i <= n; i++ {
		line(i, i == 0 || i == n)
	}

	// Row clues: right-aligned, vertically centered in each cell.
	for r, cl := range p.RowClues {
		s := clueString(cl)
		w := textWidth(s, clueSize)
		y := gy0 + r*cell + (cell-int(clueSize))/2
		drawText(dst, s, clueSize, gx0-6-w, y, false)
	}

	// Column clues: bottom-aligned stacks, centered per column.
	for c, cl := range p.ColClues {
		for i, run := range cl {
			s := fmt.Sprint(run)
			w := textWidth(s, clueSize)
			x := gx0 + c*cell + (cell-w)/2
			y := gy0 - 6 - int(clueSize) - (len(cl)-1-i)*clueLineH
			drawText(dst, s, clueSize, x, y, false)
		}
	}

	// Footer: date + a nudge or a smug remark.
	foot := fmt.Sprintf("%s — One unique solution. No guessing.", date)
	if solution {
		foot = fmt.Sprintf("%s — Solved. Picture it if you can.", date)
	}
	drawText(dst, foot, 14, marginX, headerH+topH+gridH+6, false)

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		panic(err) // cannot fail for in-memory RGBA
	}
	return buf.Bytes()
}

// clueString joins a run clue the way it is printed, e.g. [3 1] → "3 1".
func clueString(cl []int) string {
	parts := make([]string, len(cl))
	for i, r := range cl {
		parts[i] = fmt.Sprint(r)
	}
	return strings.Join(parts, " ")
}

var (
	fontOnce sync.Once
	fontObj  *opentype.Font
	fontErr  error
)

func loadFont() {
	fontOnce.Do(func() {
		fontObj, fontErr = opentype.Parse(goregular.TTF)
	})
}

func clueFace(size float64) font.Face {
	loadFont()
	if fontErr != nil {
		panic(fontErr)
	}
	f, err := opentype.NewFace(fontObj, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	}
	return f
}

func textWidth(s string, size float64) int {
	f := clueFace(size)
	w := 0
	for _, r := range s {
		adv, ok := f.GlyphAdvance(r)
		if !ok {
			continue
		}
		w += adv.Ceil()
	}
	return w
}

// drawText draws a text run at the given top-left position.
func drawText(dst *image.RGBA, s string, size float64, x, y int, bold bool) {
	f := clueFace(size)
	d := &font.Drawer{Face: f, Dst: dst, Src: image.Black}
	m := f.Metrics()
	d.Dot = fixed.P(x, y+int(size)+m.Descent.Ceil()/2)
	d.DrawString(s)
}
