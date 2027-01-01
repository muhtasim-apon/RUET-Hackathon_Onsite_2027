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

// fileKind tells the type of a file that our models can read. It looks at the
// content, because a name or a header can be wrong.
func fileKind(file []byte) (string, error) {
	kind, _, _ := strings.Cut(http.DetectContentType(file), ";")
	switch kind {
	case "application/pdf", "image/jpeg", "image/png", "image/webp", "image/gif":
		return kind, nil
	case "text/plain":
		if len(file) > 0 {
			return kind, nil
		}
	}
	return "", ErrFileType
}

func asText(file []byte) string { return "<file>\n" + withoutMarkers(string(file)) + "\n</file>" }

// fileBlock prepares a file for Meta or Claude. The model reads scans and pictures itself,
// so this is also our OCR.
func fileBlock(file []byte) (anthropic.ContentBlockParamUnion, error) {
	kind, err := fileKind(file)
	if err != nil {
		return anthropic.ContentBlockParamUnion{}, err
	}
	switch kind {
	case "application/pdf":
		return anthropic.NewDocumentBlock(anthropic.Base64PDFSourceParam{Data: base64.StdEncoding.EncodeToString(file)}), nil
	case "text/plain":
		return anthropic.NewTextBlock(asText(file)), nil
	}
	return anthropic.NewImageBlockBase64(kind, base64.StdEncoding.EncodeToString(file)), nil
}
