package clean

import (
	"encoding/json"
	"testing"
)

func TestJSON(t *testing.T) { // EV-21
	for name, c := range map[string]struct{ in, want string }{
		"nothing to do":              {`{"a":"taka গেছে 😢\n"}`, `{"a":"taka গেছে 😢\n"}`},
		"zero character":             {`"a\u0000b"`, `"a\ufffdb"`},
		"whole emoji stays":          {`"\ud83d\ude22"`, `"\ud83d\ude22"`},
		"first half only":            {`"\ud83d!"`, `"\ufffd!"`},
		"second half only":           {`"\ude22"`, `"\ufffd"`},
		"halves in the wrong order":  {`"\ude22\ud83d"`, `"\ufffd\ufffd"`},
		"two first halves, a whole":  {`"\ud83d\ud83d\ude22"`, `"\ufffd\ud83d\ude22"`},
		"half before another letter": {`"\ud83d\u0041"`, `"\ufffd\u0041"`},
		"backslash, then u0000":      {`"\\u0000"`, `"\\u0000"`},
		"backslash, then a zero":     {`"\\\u0000"`, `"\\\ufffd"`},
		"half at the end":            {`"\ud83d"`, `"\ufffd"`},
		"broken UTF-8":               {"\"a\xffb\"", "\"a\uFFFDb\""},
		"cut off":                    {`"\u00`, `"\u00`},
	} {
		got := JSON([]byte(c.in))
		if string(got) != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
		if name != "cut off" && !json.Valid(got) {
			t.Errorf("%s: not valid JSON any more", name)
		}
	}
	if got := Text("a\x00b\xff"); got != "a\uFFFDb\uFFFD" {
		t.Errorf("text: %q", got)
	}
}
