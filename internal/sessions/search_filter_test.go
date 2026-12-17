package sessions

import "testing"

func TestMayContain(t *testing.T) {
	line := []byte(`{"type":"user","message":{"content":"Fix the Forecast chart < now"}}`)
	cases := map[string]bool{
		"forecast": true,
		"the fore": true,
		"missing":  false,
		"<":        true, // JSON stores it escaped, so the line must be decoded
	}
	for query, want := range cases {
		if got := mayContain(line, query); got != want {
			t.Errorf("mayContain(%q) = %v, want %v", query, got, want)
		}
	}
}
