package statementmd

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// convertPDF runs pdftotext -bbox-layout to get per-glyph coordinates,
// then reconstructs lines, identifies the right-aligned amount column,
// and emits a markdown table for the activity section.
//
// Falls back to pdftotext -layout plaintext on errors so callers always
// get usable output.
func convertPDF(ctx context.Context, path string) (string, error) {
	pages, err := extractBBoxLayout(ctx, path)
	if err != nil || len(pages) == 0 {
		// Fallback: plaintext, no structure.
		txt, err2 := pdftotextLayout(ctx, path)
		if err2 != nil {
			return "", fmt.Errorf("statementmd: pdftotext failed: %v (bbox: %v)", err2, err)
		}
		return wrapPlaintextAsMarkdown(txt), nil
	}

	var sb strings.Builder
	for pageIdx, page := range pages {
		lines := groupGlyphsIntoLines(page.glyphs)
		if pageIdx > 0 {
			sb.WriteString("\n---\n\n")
		}
		sb.WriteString(emitMarkdown(lines))
	}
	return sb.String(), nil
}

// extractBBoxLayout invokes `pdftotext -bbox-layout` and parses the
// resulting XHTML, returning per-page glyph runs with bounding boxes.
//
// pdftotext emits a flat XHTML where each <word> element has xMin, yMin,
// xMax, yMax attributes. We treat each <word> as one glyph cluster
// (pdftotext already groups runs of glyphs into words).
func extractBBoxLayout(ctx context.Context, path string) ([]page, error) {
	cmd := exec.CommandContext(ctx, "pdftotext", "-bbox-layout", path, "-")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("pdftotext -bbox-layout: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}

	type word struct {
		XMin float64 `xml:"xMin,attr"`
		YMin float64 `xml:"yMin,attr"`
		XMax float64 `xml:"xMax,attr"`
		YMax float64 `xml:"yMax,attr"`
		Text string  `xml:",chardata"`
	}
	type pageNode struct {
		Words []word `xml:"flow>block>line>word"`
	}
	type doc struct {
		Pages []pageNode `xml:"body>doc>page"`
	}

	var d doc
	dec := xml.NewDecoder(bytes.NewReader(stdout.Bytes()))
	dec.Strict = false
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("parse bbox xml: %w", err)
	}

	pages := make([]page, 0, len(d.Pages))
	for _, p := range d.Pages {
		gs := make([]glyph, 0, len(p.Words))
		for _, w := range p.Words {
			text := strings.TrimSpace(w.Text)
			if text == "" {
				continue
			}
			gs = append(gs, glyph{x: w.XMin, y: w.YMin, xMax: w.XMax, text: text})
		}
		pages = append(pages, page{glyphs: gs})
	}
	return pages, nil
}

// pdftotextLayout is the plaintext fallback.
func pdftotextLayout(ctx context.Context, path string) (string, error) {
	cmd := exec.CommandContext(ctx, "pdftotext", "-layout", path, "-")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// wrapPlaintextAsMarkdown turns plaintext into a single fenced code block
// so the LLM at least knows it's pre-formatted.
func wrapPlaintextAsMarkdown(s string) string {
	return "```\n" + s + "\n```\n"
}

type glyph struct {
	x, y, xMax float64
	text       string
}

type page struct {
	glyphs []glyph
}

// groupGlyphsIntoLines clusters glyphs by Y coordinate. Two glyphs are on
// the same line if their Y values differ by less than half the typical
// line height. Within a line, glyphs are sorted left-to-right.
func groupGlyphsIntoLines(glyphs []glyph) []line {
	if len(glyphs) == 0 {
		return nil
	}
	// Sort by Y then X.
	sorted := make([]glyph, len(glyphs))
	copy(sorted, glyphs)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].y != sorted[j].y {
			return sorted[i].y < sorted[j].y
		}
		return sorted[i].x < sorted[j].x
	})

	const yTolerance = 2.5 // points; same-line if Y differs by ≤ this
	var lines []line
	cur := line{glyphs: []glyph{sorted[0]}, y: sorted[0].y}
	for _, g := range sorted[1:] {
		if g.y-cur.y <= yTolerance {
			cur.glyphs = append(cur.glyphs, g)
			continue
		}
		// Sort current line glyphs L→R then close it.
		sort.Slice(cur.glyphs, func(i, j int) bool { return cur.glyphs[i].x < cur.glyphs[j].x })
		lines = append(lines, cur)
		cur = line{glyphs: []glyph{g}, y: g.y}
	}
	sort.Slice(cur.glyphs, func(i, j int) bool { return cur.glyphs[i].x < cur.glyphs[j].x })
	lines = append(lines, cur)
	return lines
}

type line struct {
	glyphs []glyph
	y      float64
}

func (l line) text() string {
	parts := make([]string, len(l.glyphs))
	for i, g := range l.glyphs {
		parts[i] = g.text
	}
	return strings.Join(parts, " ")
}
