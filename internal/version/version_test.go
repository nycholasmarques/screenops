package version

import "testing"

func TestSemverFromDescribe(t *testing.T) {
	cases := map[string]string{
		"":                       "dev",
		"711a813":                "dev",
		"711a813-dirty":          "dev",
		"v0.1.0":                 "v0.1.0",
		"v0.4.0-alpha.1":         "v0.4.0-alpha.1",
		"v0.1.0-3-gabc1234":      "dev",
		"v0.1.0-dirty":           "dev",
		"v1.0.0-rc.1-2-g1234567": "dev",
	}
	for in, want := range cases {
		if got := semverFromDescribe(in); got != want {
			t.Errorf("semverFromDescribe(%q) = %q, want %q", in, got, want)
		}
	}
}
