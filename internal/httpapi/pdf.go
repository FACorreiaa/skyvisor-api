package httpapi

import (
	"errors"
	"io"
	"strings"

	"github.com/ledongthuc/pdf"
)

// extractPDFText pulls the plain text out of a text-based PDF e-ticket.
// Scanned/image-only PDFs yield no text and return an error so the caller can
// fall back to paste-text import.
func extractPDFText(file io.ReaderAt, size int64) (string, error) {
	if size <= 0 {
		return "", errors.New("empty pdf")
	}
	reader, err := pdf.NewReader(file, size)
	if err != nil {
		return "", err
	}
	var builder strings.Builder
	for i := 1; i <= reader.NumPage(); i++ {
		page := reader.Page(i)
		if page.V.IsNull() {
			continue
		}
		content, err := page.GetPlainText(nil)
		if err != nil {
			return "", err
		}
		builder.WriteString(content)
		builder.WriteByte('\n')
	}
	return builder.String(), nil
}
