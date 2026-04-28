package statementmd

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// emitMarkdown takes already-line-grouped glyphs and produces markdown.
// The strategy:
//   1. Find the dominant table region — the largest cluster of lines
//      containing money amounts.
//   2. Within that region, detect column boundaries from the X-positions
//      of glyphs across all lines.
//   3. Emit as a markdown table.
//   4. Emit lines outside the table region as plain text.
//
// This is statement-shaped, not general-purpose. For a statement the
// table dominates the document; for an arbitrary PDF this would be
// nonsense.
func emitMarkdown(lines []line) string {
	if len(lines) == 0 {
		return ""
	}

	tableStart, tableEnd, hasTable := findActivityTable(lines)
	if !hasTable {
		return emitLinesAsText(lines)
	}

	var sb strings.Builder
	if tableStart > 0 {
		sb.WriteString(emitLinesAsText(lines[:tableStart]))
		sb.WriteString("\n")
	}
	sb.WriteString(emitTable(lines[tableStart : tableEnd+1]))
	if tableEnd+1 < len(lines) {
		sb.WriteString("\n")
		sb.WriteString(emitLinesAsText(lines[tableEnd+1:]))
	}
	return sb.String()
}

var moneyRE = regexp.MustCompile(`(?:\$|-|\()?\s*\d{1,3}(?:,\d{3})*\.\d{2}\b`)

// findActivityTable finds the largest contiguous-ish cluster of lines
// containing money amounts. Returns inclusive [start,end] indices and
// whether a table was found.
func findActivityTable(lines []line) (int, int, bool) {
	hasMoney := make([]bool, len(lines))
	for i, l := range lines {
		if moneyRE.MatchString(l.text()) {
			hasMoney[i] = true
		}
	}

	const gap = 2
	type cluster struct{ start, end, count int }
	var clusters []cluster
	i := 0
	for i < len(lines) {
		if !hasMoney[i] {
			i++
			continue
		}
		c := cluster{start: i, end: i, count: 1}
		j := i + 1
		for j < len(lines) {
			next := -1
			for k := j; k < len(lines) && k <= j+gap; k++ {
				if hasMoney[k] {
					next = k
					break
				}
			}
			if next == -1 {
				break
			}
			c.end = next
			c.count++
			j = next + 1
		}
		clusters = append(clusters, c)
		i = j
	}
	if len(clusters) == 0 {
		return 0, 0, false
	}
	best := clusters[0]
	for _, c := range clusters[1:] {
		if c.count > best.count {
			best = c
		}
	}
	// Require at least 3 money lines to call something a table.
	if best.count < 3 {
		return 0, 0, false
	}
	return best.start, best.end, true
}

// emitTable detects column boundaries from glyph X-positions and emits
// a markdown table. If column detection fails, falls back to one column.
func emitTable(rows []line) string {
	cols := detectColumns(rows)
	if len(cols) < 2 {
		// One column — just emit text.
		return emitLinesAsText(rows)
	}

	var sb strings.Builder
	// Header is synthesized — we don't know the user's actual column names
	// without parsing headers, and statement headers vary by issuer. The
	// LLM can read the data; we just need column structure.
	header := make([]string, len(cols))
	for i := range cols {
		header[i] = fmt.Sprintf("col%d", i+1)
	}
	sb.WriteString("| " + strings.Join(header, " | ") + " |\n")
	sb.WriteString("|" + strings.Repeat(" --- |", len(cols)) + "\n")

	for _, r := range rows {
		cells := assignToColumns(r, cols)
		// Escape pipes inside cell text.
		for i := range cells {
			cells[i] = strings.ReplaceAll(cells[i], "|", "\\|")
		}
		sb.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	return sb.String()
}

// detectColumns finds vertical gutters by looking for X-ranges where no
// glyphs appear across the rows. Returns column-start X positions.
func detectColumns(rows []line) []float64 {
	if len(rows) == 0 {
		return nil
	}
	// Build occupancy histogram: for each integer X bin, count how many
	// glyphs cover it across all rows.
	const binSize = 2.0
	maxX := 0.0
	for _, r := range rows {
		for _, g := range r.glyphs {
			if g.xMax > maxX {
				maxX = g.xMax
			}
		}
	}
	if maxX <= 0 {
		return nil
	}
	bins := int(maxX/binSize) + 1
	occupied := make([]int, bins)
	for _, r := range rows {
		for _, g := range r.glyphs {
			start := int(g.x / binSize)
			end := int(g.xMax / binSize)
			for i := start; i <= end && i < bins; i++ {
				occupied[i]++
			}
		}
	}

	// A gutter is a run of zero-occupancy bins of length ≥ minGutterBins.
	const minGutterBins = 3 // ~6pt of whitespace
	var gutters [][2]int
	i := 0
	for i < bins {
		if occupied[i] != 0 {
			i++
			continue
		}
		start := i
		for i < bins && occupied[i] == 0 {
			i++
		}
		end := i
		if end-start >= minGutterBins {
			gutters = append(gutters, [2]int{start, end})
		}
	}

	// Column starts = end of each gutter (the next non-zero region).
	// Plus the very start of the first non-zero region.
	if len(occupied) == 0 {
		return nil
	}
	starts := []float64{}
	// Find first non-zero bin.
	for i := 0; i < bins; i++ {
		if occupied[i] != 0 {
			starts = append(starts, float64(i)*binSize)
			break
		}
	}
	for _, g := range gutters {
		// The bin AFTER the gutter is a column start.
		if g[1] < bins {
			starts = append(starts, float64(g[1])*binSize)
		}
	}
	sort.Float64s(starts)
	return starts
}

// assignToColumns places each glyph into the column whose start it falls
// after. Returns one string per column.
func assignToColumns(r line, colStarts []float64) []string {
	cells := make([]string, len(colStarts))
	for _, g := range r.glyphs {
		col := 0
		for i, start := range colStarts {
			if g.x >= start {
				col = i
			}
		}
		if cells[col] != "" {
			cells[col] += " "
		}
		cells[col] += g.text
	}
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// emitLinesAsText writes lines as plain markdown paragraphs. Adjacent
// lines (no large vertical gap) join with spaces; bigger gaps make new
// paragraphs.
func emitLinesAsText(lines []line) string {
	var sb strings.Builder
	for i, l := range lines {
		t := l.text()
		if t == "" {
			continue
		}
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(t)
	}
	if sb.Len() > 0 {
		sb.WriteString("\n")
	}
	return sb.String()
}
