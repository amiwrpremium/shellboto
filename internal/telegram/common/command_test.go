package common

import "testing"

func TestSplitCommand(t *testing.T) {
	cases := []struct {
		text                  string
		name, addressee, args string
		ok                    bool
	}{
		{"/start", "start", "", "", true},
		{"  /get   /etc/hosts  ", "get", "", "/etc/hosts", true},
		{"/get@MyBot /etc/hosts", "get", "MyBot", "/etc/hosts", true},
		{"/audit\t5", "audit", "", "5", true},
		{"/deluser 123\n456", "deluser", "", "123\n456", true},
		{"/audit-out 12", "audit-out", "", "12", true},
		{"/", "", "", "", true},
		{"ls /tmp", "", "", "", false},
		{"", "", "", "", false},
	}
	for _, tc := range cases {
		name, addressee, args, ok := SplitCommand(tc.text)
		if name != tc.name || addressee != tc.addressee || args != tc.args || ok != tc.ok {
			t.Errorf("SplitCommand(%q) = (%q, %q, %q, %v), want (%q, %q, %q, %v)",
				tc.text, name, addressee, args, ok, tc.name, tc.addressee, tc.args, tc.ok)
		}
	}
}

func TestParseIntArgStripsBotSuffix(t *testing.T) {
	cases := []struct {
		text string
		want int
	}{
		{"/audit", 20},
		{"/audit 5", 5},
		{"/audit@MyBot 5", 5},
		{"/audit@MyBot", 20},
		{"/audit nope", 20},
		{"/audit -3", 20},
		{"/audit 9999", 200},
	}
	for _, tc := range cases {
		if got := ParseIntArg(tc.text, 20); got != tc.want {
			t.Errorf("ParseIntArg(%q) = %d, want %d", tc.text, got, tc.want)
		}
	}
}
