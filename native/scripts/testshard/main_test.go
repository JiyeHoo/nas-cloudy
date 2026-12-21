package main

import (
	"slices"
	"testing"
)

// Every test is in one shard and only one, in the package's order, whatever
// the weights say of tests that are gone or new.
func TestSplitKeepsEveryTest(t *testing.T) {
	tests := []string{"TestD", "TestA", "TestC", "TestB", "TestE"}
	weights := map[string]float64{"TestC": 40, "TestGone": 90, "TestB": 10}
	for n := 1; n <= 7; n++ {
		var all []string
		for _, shard := range split(tests, weights, n) {
			at := -1
			for _, test := range shard {
				next := slices.Index(tests, test)
				if next <= at {
					t.Errorf("%d shards: %v is out of order", n, shard)
				}
				at = next
			}
			all = append(all, shard...)
		}
		slices.Sort(all)
		if want := []string{"TestA", "TestB", "TestC", "TestD", "TestE"}; !slices.Equal(all, want) {
			t.Errorf("%d shards hold %v", n, all)
		}
	}
}
