package textnorm

import (
	"reflect"
	"testing"
)

func TestNormalize(t *testing.T) {
	got := Normalize("Red LAMPS, batteries & glasses (2-pack)")
	want := []string{"red", "lamp", "battery", "glass", "2", "pack"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestDistance(t *testing.T) {
	cases := []struct {
		a, b string
		max  int
		want int
	}{
		{"sofa", "sofa", 2, 0},
		{"sofa", "sofaa", 2, 1},
		{"sofa", "soaf", 2, 1}, // transposition costs 1
		{"jaket", "jacket", 2, 1},
		{"headphone", "hedfone", 2, 3}, // > max reported as max+1
		{"abc", "abcdefgh", 2, 3},
	}
	for _, c := range cases {
		if got := Distance(c.a, c.b, c.max); got != c.want {
			t.Errorf("Distance(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}
