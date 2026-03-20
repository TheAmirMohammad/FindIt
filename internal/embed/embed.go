// Package embed defines the Embedder adapter and the offline default: a
// deterministic feature-hashing embedder (word + char-trigram features). It is
// lexical, not semantic; see docs/decisions/0002-offline-hash-embedder.md.
package embed

import (
	"context"
	"math"

	"github.com/amirmohammad/findit/internal/textnorm"
)

// Dim is the vector size stored in pgvector (vector(256)).
const Dim = 256

// Embedder turns text into a unit vector. Swap implementations behind this.
type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

// Hash is the offline embedder. The Python batch job implements the same algorithm.
type Hash struct{}

func (Hash) Embed(_ context.Context, text string) ([]float32, error) { return HashVector(text), nil }

func fnv64(s string) uint64 {
	h := uint64(14695981039346656037)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

// HashVector: each stemmed word adds +-1.0 at hash("w:"+word)%Dim and each padded
// char trigram adds +-0.35 at hash("c:"+gram)%Dim; the result is L2-normalised.
func HashVector(text string) []float32 {
	v := make([]float64, Dim)
	add := func(key string, w float64) {
		h := fnv64(key)
		s := 1.0
		if (h>>32)&1 == 1 {
			s = -1
		}
		v[h%Dim] += s * w
	}
	for _, t := range textnorm.Normalize(text) {
		add("w:"+t, 1)
		r := []rune("^" + t + "$")
		for i := 0; i+3 <= len(r); i++ {
			add("c:"+string(r[i:i+3]), 0.35)
		}
	}
	var n float64
	for _, x := range v {
		n += x * x
	}
	out := make([]float32, Dim)
	if n == 0 {
		return out
	}
	n = math.Sqrt(n)
	for i, x := range v {
		out[i] = float32(x / n)
	}
	return out
}

// Cosine of two unit vectors is their dot product.
func Cosine(a, b []float32) float32 {
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}
