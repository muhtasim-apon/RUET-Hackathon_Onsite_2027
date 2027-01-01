package llm

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// ErrFileType means that no model of ours can read this kind of file, such as sound or video.
var ErrFileType = errors.New("this kind of file cannot be read: use a PDF, a picture (JPEG, PNG, WebP or GIF) or plain text")

// fileBlock prepares a file for a model. The model reads scans and pictures itself,
// so this is also our OCR. The type comes from the content: a name or a header can be wrong.
func fileBlock(file []byte) (anthropic.ContentBlockParamUnion, error) {
	kind, _, _ := strings.Cut(http.DetectContentType(file), ";")
	switch kind {
	case "application/pdf":
		return anthropic.NewDocumentBlock(anthropic.Base64PDFSourceParam{Data: base64.StdEncoding.EncodeToString(file)}), nil
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return anthropic.NewImageBlockBase64(kind, base64.StdEncoding.EncodeToString(file)), nil
	case "text/plain":
		if len(file) > 0 {
			return anthropic.NewTextBlock("<file>\n" + withoutMarkers(string(file)) + "\n</file>"), nil
		}
	}
	return anthropic.ContentBlockParamUnion{}, ErrFileType
}
