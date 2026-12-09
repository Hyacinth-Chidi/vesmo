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

func TestParseNaira(t *testing.T) {
	ok := map[string]Kobo{"3000": 300000, "3000.5": 300050, "3000.50": 300050, "0.01": 1, "0": 0}
	for in, want := range ok {
		got, err := ParseNaira(in)
		if err != nil || got != want {
			t.Errorf("ParseNaira(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"3000.505", "-1", "", "1e3", ".5", "5.", "1,000"} {
		if _, err := ParseNaira(in); err == nil {
			t.Errorf("ParseNaira(%q) accepted", in)
		}
	}
}

func TestFormatNaira(t *testing.T) {
	for k, want := range map[Kobo]string{300050: "3000.50", 300000: "3000.00", 1: "0.01", 0: "0.00", -150: "-1.50"} {
		if got := FormatNaira(k); got != want {
			t.Errorf("FormatNaira(%d) = %q, want %q", k, got, want)
		}
	}
}
