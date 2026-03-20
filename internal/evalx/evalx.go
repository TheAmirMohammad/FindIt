// Package evalx holds the ranking metrics used by cmd/eval.
package evalx

import "math"

// Recall is hits among the top k over min(k, #relevant): 1.0 means the top k is
// as good as it can be (capped so queries with >k relevant items are not penalised).
func Recall(ranked []string, rel map[string]int, k int) float64 {
	if len(rel) == 0 {
		return 0
	}
	hit := 0
	for i := 0; i < len(ranked) && i < k; i++ {
		if rel[ranked[i]] > 0 {
			hit++
		}
	}
	return float64(hit) / float64(min(k, len(rel)))
}

// NDCG is graded NDCG@k with gain 2^g-1.
func NDCG(ranked []string, rel map[string]int, k int) float64 {
	gain := func(g int) float64 { return math.Exp2(float64(g)) - 1 }
	var dcg float64
	for i := 0; i < len(ranked) && i < k; i++ {
		dcg += gain(rel[ranked[i]]) / math.Log2(float64(i)+2)
	}
	var gs []int
	for _, g := range rel {
		gs = append(gs, g)
	}
	for i := range gs {
		for j := i + 1; j < len(gs); j++ {
			if gs[j] > gs[i] {
				gs[i], gs[j] = gs[j], gs[i]
			}
		}
	}
	var idcg float64
	for i := 0; i < len(gs) && i < k; i++ {
		idcg += gain(gs[i]) / math.Log2(float64(i)+2)
	}
	if idcg == 0 {
		return 0
	}
	return dcg / idcg
}
