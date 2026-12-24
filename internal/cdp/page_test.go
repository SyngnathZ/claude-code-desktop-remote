package cdp

import "testing"

func TestIsChatWindowURL(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"https://claude.ai/code/123", true},
		{"https://claude.ai/new", true},
		{"app://localhost/epitaxy/local_69894355-7772-4177-ba01-28b6ce0c089a", true},
		{"claude-ui://bundle/main_window/index.html", false},
		{"about:blank", false},
		{"", false},
	} {
		if got := isChatWindowURL(tc.url); got != tc.want {
			t.Errorf("isChatWindowURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}
