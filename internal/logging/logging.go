// Package logging builds a logger that hides private values.
//
// Code should log ids, not content. The masking here is a second layer of
// protection for the cases where something private slips through.
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strings"
)

const hidden = "[hidden]"

// phone matches Bangladeshi mobile numbers, also partly masked ones and ones in Bangla digits.
var phone = regexp.MustCompile(`(?:\+?(?:88|৮৮))?[0০][1১][0-9Xx০-৯]{3}[- ]?[0-9Xx০-৯]{6}`)

var bearer = regexp.MustCompile(`(?i)bearer\s+\S+`)

var privateNames = []string{"token", "password", "secret", "authorization", "api_key", "phone", "otp", "body", "text", "payload"}

// New returns a JSON logger that writes to w.
func New(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{ReplaceAttr: hidePrivate}))
}

func hidePrivate(_ []string, a slog.Attr) slog.Attr {
	name := strings.ToLower(a.Key)
	for _, private := range privateNames {
		if strings.Contains(name, private) {
			return slog.String(a.Key, hidden)
		}
	}
	switch a.Value.Kind() {
	case slog.KindString:
		return slog.String(a.Key, mask(a.Value.String()))
	case slog.KindAny:
		if _, isSource := a.Value.Any().(*slog.Source); !isSource && a.Key != slog.LevelKey {
			return slog.String(a.Key, mask(fmt.Sprint(a.Value.Any())))
		}
	}
	return a
}

func mask(s string) string {
	return bearer.ReplaceAllString(phone.ReplaceAllString(s, hidden), hidden)
}
