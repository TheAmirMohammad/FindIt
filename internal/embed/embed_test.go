package embed

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestHashVectorUnitAndDeterministic(t *testing.T) {
	a, b := HashVector("Red velvet sofa"), HashVector("red VELVET sofas")
	var n float64
	for i := range a {
		n += float64(a[i] * a[i])
		if a[i] != b[i] {
			t.Fatal("case/plural variants must embed identically")
		}
	}
	if math.Abs(n-1) > 1e-5 {
		t.Fatalf("not unit: %v", n)
	}
}

func TestTypoCloserThanUnrelated(t *testing.T) {
	q := HashVector("jacket")
	if Cosine(q, HashVector("jaket")) <= Cosine(q, HashVector("blender")) {
		t.Fatal("typo should be closer than an unrelated word")
	}
}

// Golden vectors are consumed by the Python embedder tests too.
func TestGolden(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/golden_embeddings.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Text   string    `json:"text"`
		Vector []float32 `json:"vector"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no golden cases")
	}
	for _, c := range cases {
		got := HashVector(c.Text)
		for i := range got {
			if math.Abs(float64(got[i]-c.Vector[i])) > 1e-6 {
				t.Fatalf("%q dim %d: %v != %v", c.Text, i, got[i], c.Vector[i])
			}
		}
	}
}
