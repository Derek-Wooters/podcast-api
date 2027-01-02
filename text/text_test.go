package text

import "testing"

func TestKey(t *testing.T) {
	cases := map[string]string{
		"  Against the Rules! ": "against the rules",
		"Café Crónicas":         "cafe cronicas",
		"Cafe\u0301":            "cafe",
		"Україна":               "україна",
		"ガクの話":                  "ガクの話",
		"?!":                    "",
	}
	for text, want := range cases {
		if got := Key(text); got != want {
			t.Errorf("Key(%q) = %q, want %q", text, got, want)
		}
	}
}
