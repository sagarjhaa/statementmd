# statementmd

Convert bank statements (PDFs, CSVs, Excel) into clean markdown that LLMs can
parse reliably. Single Go module. No Python. No ML.

## Why this exists

LLMs parse markdown tables better than column-aligned plaintext. Existing
PDF→MD libraries (Docling, marker-pdf, pymupdf4llm) are either too heavy
(PyTorch, GBs of weights) or AGPL-licensed. For bank statements specifically
we don't need ML layout detection — the documents are simple enough that
geometric heuristics work.

## Scope

In-scope:

- Digital text PDFs of bank/credit-card statements (Wells Fargo, Chase,
  Capital One, Amex, Discover, BofA, etc.)
- CSV / TSV / Excel exports
- Plain text statements

Out of scope:

- Scanned PDFs / images (no OCR)
- General-purpose document conversion (academic papers, legal docs, forms)
- Any document type that isn't a financial statement

## Approach

PDF parsing isn't the hard part — `pdftotext -bbox-layout` from poppler
gives us per-glyph coordinates as XML. The hard part is reconstructing
columns from those coordinates without an ML layout model.

For statements specifically, we exploit one strong signal: amount columns
are right-aligned numeric clusters. Find those, and the column structure
falls out.

```
PDF ─┬─ pdftotext -bbox-layout ─→ glyph XML
     │
     └─ pdftotext -layout       ─→ plaintext (fallback)

XML ─→ lines (cluster glyphs by Y)
    ─→ columns (find vertical gutters via X-histogram)
    ─→ table region (densest cluster of money-bearing lines)
    ─→ markdown table

CSV/Excel ─→ direct row/cell read ─→ markdown table
```

## Status

v0: pdftotext-based extraction, money-cluster detection, markdown emit.

## Dependencies

- Go 1.21+
- `pdftotext` from poppler (`brew install poppler` on macOS)

That's it. No Python, no PyTorch, no model weights.

## Usage

```go
import "github.com/sagarjhaa/statementmd"

md, err := statementmd.Convert("statement.pdf")
```

CLI for inspection:

```
statementmd statement.pdf > statement.md
```

## License

MIT.
