package testinglab

import "testing"

func FuzzParsePositiveID(f *testing.F) {
	for _, seed := range []string{"1", "0", "-1", "not-a-number", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		id, err := ParsePositiveID(raw)
		if err == nil && id <= 0 {
			t.Fatalf("successful parse returned non-positive ID %d for %q", id, raw)
		}
	})
}
