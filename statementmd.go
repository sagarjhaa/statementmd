// Package statementmd converts bank statements into markdown suitable for
// downstream LLM parsing. The public entry point is Convert.
package statementmd

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// Convert reads a financial document at filePath and returns markdown.
// Format is inferred from the extension. Unsupported extensions return
// an error rather than guessing.
//
// Currently supported: .pdf, .csv, .tsv, .txt
// Planned: .xlsx, .xls
func Convert(filePath string) (string, error) {
	return ConvertContext(context.Background(), filePath)
}

// ConvertContext is Convert with explicit cancellation. PDF conversion
// shells out to pdftotext, which can be slow on large files; ctx
// cancellation aborts the subprocess.
func ConvertContext(ctx context.Context, filePath string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".pdf":
		return convertPDF(ctx, filePath)
	case ".csv":
		return convertCSV(filePath, ',')
	case ".tsv":
		return convertCSV(filePath, '\t')
	case ".txt":
		return convertText(filePath)
	default:
		return "", fmt.Errorf("statementmd: unsupported extension %q", ext)
	}
}
