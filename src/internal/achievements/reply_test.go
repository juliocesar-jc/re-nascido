package achievements

import "testing"

func TestParseReply(t *testing.T) {
	for _, in := range []string{"\n{\"list\":[]}\n", "log\n\n{\"list\":[]}\n", "  log\n\n{\"list\":[]}\n", "{\"list\":[]}"} {
		var r reply
		if err := parseReply([]byte(in), &r); err != nil {
			t.Errorf("%q: %v", in, err)
		}
	}
	var r reply
	if err := parseReply([]byte("  log\n  not json\n"), &r); err == nil {
		t.Error("accepted garbage")
	}
}
