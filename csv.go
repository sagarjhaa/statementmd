package statementmd

import (
	"encoding/csv"
	"fmt"
	"os"
	"strings"
)

// convertCSV reads a CSV/TSV and emits a markdown table. The first row
// is treated as the header; if the first row looks like data (all
// numeric in money columns), a generic header is synthesized instead.
func convertCSV(path string, sep rune) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = sep
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return "", fmt.Errorf("statementmd: csv parse: %w", err)
	}
	if len(rows) == 0 {
		return "", nil
	}

	header := rows[0]
	body := rows[1:]
	if looksLikeData(header) {
		// No header row — synthesize one.
		body = rows
		header = make([]string, len(rows[0]))
		for i := range header {
			header[i] = fmt.Sprintf("col%d", i+1)
		}
	}

	var sb strings.Builder
	sb.WriteString("| " + strings.Join(escapeCells(header), " | ") + " |\n")
	sb.WriteString("|" + strings.Repeat(" --- |", len(header)) + "\n")
	for _, row := range body {
		// Pad / truncate to header width.
		cells := make([]string, len(header))
		for i := range cells {
			if i < len(row) {
				cells[i] = row[i]
			}
		}
		sb.WriteString("| " + strings.Join(escapeCells(cells), " | ") + " |\n")
	}
	return sb.String(), nil
}

// convertText reads a plaintext file and wraps it as fenced markdown.
// We intentionally don't try to reflow — the LLM gets the raw text.
func convertText(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return wrapPlaintextAsMarkdown(string(data)), nil
}

func escapeCells(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		c = strings.ReplaceAll(c, "|", "\\|")
		c = strings.ReplaceAll(c, "\n", " ")
		out[i] = strings.TrimSpace(c)
	}
	return out
}

// looksLikeData returns true if a row looks like data (numeric values)
// rather than a header (text labels). Used to decide whether to treat
// row 0 as the header.
func looksLikeData(row []string) bool {
	if len(row) == 0 {
		return false
	}
	numeric := 0
	for _, c := range row {
		if moneyRE.MatchString(c) {
			numeric++
		}
	}
	// More than half the cells look numeric → no header.
	return numeric*2 > len(row)
}
