// Package query is the rule-based query understanding layer: typo correction
// against the catalog vocabulary, curated synonyms, price-phrase extraction.
package query

import (
	"regexp"
	"strings"

	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/textnorm"
)

// Rewritten is the output of Rewrite.
type Rewritten struct {
	Original string
	Terms    []string // normalised, typo-corrected, synonym-expanded (FTS input)
	Text     string   // corrected text without synonym expansion order tricks (embedding input)
	Filters  catalog.Filters
	Notes    []string // human-readable log of each rule that fired (explain endpoint)
}

type Rewriter struct {
	vocab map[string]int
	syn   map[string][]string // normalised term -> other members of its group
}

var stop = map[string]bool{"a": true, "an": true, "the": true, "for": true, "with": true, "and": true, "of": true, "in": true, "to": true, "me": true, "show": true}

// price phrases: "under 50", "below 50", "less than 50", "cheaper than 50", optional currency symbol.
var priceRe = regexp.MustCompile(`(?i)\b(?:under|below|less than|cheaper than|max)\s*[€$£]?\s*(\d{1,6})\b`)
var stockRe = regexp.MustCompile(`(?i)\b(?:in stock|available)\b`)

func New(vocab map[string]int, groups [][]string) *Rewriter {
	r := &Rewriter{vocab: vocab, syn: map[string][]string{}}
	for _, g := range groups {
		var norm []string
		for _, w := range g {
			norm = append(norm, strings.Join(textnorm.Normalize(w), " "))
		}
		for i, w := range norm {
			for j, o := range norm {
				if i != j {
					r.syn[w] = append(r.syn[w], o)
				}
			}
		}
	}
	return r
}

// Raw returns a no-op rewrite (normalisation only): the "no query understanding" baseline.
func Raw(q string) Rewritten {
	t := textnorm.Normalize(q)
	return Rewritten{Original: q, Terms: t, Text: strings.Join(t, " ")}
}

func (r *Rewriter) correct(w string) (string, bool) {
	if r.vocab[w] > 0 || len(w) < 4 {
		return w, false
	}
	maxD := 1
	if len(w) >= 7 {
		maxD = 2
	}
	best, bestD, bestDF := "", maxD+1, 0
	for v, df := range r.vocab {
		d := textnorm.Distance(w, v, maxD)
		if d < bestD || (d == bestD && (df > bestDF || (df == bestDF && v < best))) {
			best, bestD, bestDF = v, d, df
		}
	}
	return best, bestD <= maxD
}

func (r *Rewriter) Rewrite(q string) Rewritten {
	out := Rewritten{Original: q}
	if m := priceRe.FindStringSubmatch(q); m != nil {
		var n int
		for _, c := range m[1] {
			n = n*10 + int(c-'0')
		}
		cents := n * 100
		out.Filters.MaxCents = &cents
		out.Notes = append(out.Notes, "price phrase -> max_price="+m[1])
		q = priceRe.ReplaceAllString(q, " ")
	}
	if stockRe.MatchString(q) {
		t := true
		out.Filters.InStock = &t
		out.Notes = append(out.Notes, "stock phrase -> available=true")
		q = stockRe.ReplaceAllString(q, " ")
	}
	var base []string
	for _, w := range textnorm.Normalize(q) {
		if stop[w] {
			continue
		}
		if c, ok := r.correct(w); ok {
			out.Notes = append(out.Notes, "typo "+w+" -> "+c)
			w = c
		}
		base = append(base, w)
	}
	out.Text = strings.Join(base, " ")
	seen := map[string]bool{}
	add := func(t string) {
		for _, x := range strings.Fields(t) {
			if !seen[x] {
				seen[x] = true
				out.Terms = append(out.Terms, x)
			}
		}
	}
	for _, w := range base {
		add(w)
	}
	for i := range base { // unigram + bigram synonym lookup
		for _, key := range []string{base[i], strings.Join(base[i:min(i+2, len(base))], " ")} {
			for _, s := range r.syn[key] {
				out.Notes = append(out.Notes, "synonym "+key+" -> "+s)
				add(s)
			}
		}
	}
	return out
}
