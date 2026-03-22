package evalx

import (
	"math"
	"testing"
)

func TestMetrics(t *testing.T) {
	rel := map[string]int{"a": 2, "b": 1}
	if Recall([]string{"a", "x", "b"}, rel, 2) != 0.5 || Recall([]string{"a", "b"}, rel, 10) != 1 {
		t.Fatal("recall")
	}
	if math.Abs(NDCG([]string{"a", "b"}, rel, 10)-1) > 1e-9 {
		t.Fatal("ideal ndcg")
	}
	if n := NDCG([]string{"b", "a"}, rel, 10); n >= 1 || n <= 0 {
		t.Fatal(n)
	}
	if NDCG([]string{"x"}, rel, 10) != 0 || Recall(nil, nil, 5) != 0 {
		t.Fatal("zero")
	}
}
