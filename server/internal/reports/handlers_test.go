package reports

import "testing"

func TestCSVSafeNeutralisesFormulas(t *testing.T) {
	cases := map[string]string{
		"bus-17":  "bus-17",
		"=SUM(1)": "'=SUM(1)",
		"+1":      "'+1",
		"-1":      "'-1",
		"@cmd":    "'@cmd",
		"":        "",
	}
	for input, want := range cases {
		if got := csvSafe(input); got != want {
			t.Fatalf("csvSafe(%q) = %q, want %q", input, got, want)
		}
	}
}
