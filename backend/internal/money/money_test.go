package money

import "testing"

func TestParseUSD4(t *testing.T) {
	cases := []struct {
		in      string
		want    USD4
		wantErr bool
	}{
		{"0.2769", 2769, false},
		{"21", 210000, false},
		{"0.06", 600, false},
		{"10.7", 107000, false},
		{"0.76923", 7692, false},
		{"0.76925", 7693, false},
		{"0.12345678", 1235, false},
		{"0.99995", 10000, false},
		{"1e-3", 0, true},
		{"-1", 0, true},
		{"+1", 0, true},
		{"", 0, true},
		{".5", 0, true},
		{"5.", 0, true},
		{".", 0, true},
		{"1.2.3", 0, true},
		{"abc", 0, true},
		{"1.123456789", 0, true},
		{"1 ", 0, true},
		{"922337203685477.5807", 9223372036854775807, false},
		{"922337203685478", 0, true},
		{"922337203685477.58075", 0, true},
		{"99999999999999999999", 0, true},
	}
	for _, c := range cases {
		got, err := ParseUSD4(c.in)
		if (err != nil) != c.wantErr {
			t.Errorf("ParseUSD4(%q) err=%v wantErr=%v", c.in, err, c.wantErr)
			continue
		}
		if err == nil && got != c.want {
			t.Errorf("ParseUSD4(%q)=%d want %d", c.in, got, c.want)
		}
	}
}

func TestFormatUSD4(t *testing.T) {
	if got := FormatUSD4(8517); got != "0.8517" {
		t.Errorf("got %q", got)
	}
	if got := FormatUSD4(210000); got != "21.0000" {
		t.Errorf("got %q", got)
	}
}
