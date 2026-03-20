package query

import (
	"slices"
	"testing"
)

func rw() *Rewriter {
	return New(map[string]int{"jacket": 50, "sofa": 40, "couch": 30, "lamp": 20, "red": 99}, [][]string{{"sofa", "couch"}})
}

func TestTypoSynonymPrice(t *testing.T) {
	r := rw().Rewrite("the red jaket under €80")
	if !slices.Equal(r.Terms, []string{"red", "jacket"}) || r.Filters.MaxCents == nil || *r.Filters.MaxCents != 8000 {
		t.Fatalf("%+v", r)
	}
	s := rw().Rewrite("Sofas")
	if !slices.Equal(s.Terms, []string{"sofa", "couch"}) {
		t.Fatalf("%+v", s)
	}
}

func TestShortWordsAndKnownWordsUntouched(t *testing.T) {
	r := rw().Rewrite("tv lamp")
	if !slices.Equal(r.Terms, []string{"tv", "lamp"}) {
		t.Fatalf("%+v", r)
	}
}

func TestStock(t *testing.T) {
	r := rw().Rewrite("lamp in stock")
	if r.Filters.InStock == nil || !*r.Filters.InStock || !slices.Equal(r.Terms, []string{"lamp"}) {
		t.Fatalf("%+v", r)
	}
}
