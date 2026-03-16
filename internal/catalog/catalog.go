// Package catalog defines the item model, filters and the synthetic catalog
// generator used for tests, evals and the demo. All data is generated, none real.
package catalog

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// Item is a catalog entry. Attrs are generator ground truth used only by the
// offline evaluation; they are never indexed or searchable.
type Item struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Category    string            `json:"category"`
	Brand       string            `json:"brand"`
	PriceCents  int               `json:"price_cents"`
	InStock     bool              `json:"in_stock"`
	CreatedAt   time.Time         `json:"created_at"`
	Attrs       map[string]string `json:"attrs,omitempty"`
}

// Filters narrow retrieval. Nil/empty means unconstrained.
type Filters struct {
	Categories []string `json:"categories,omitempty"`
	MinCents   *int     `json:"min_cents,omitempty"`
	MaxCents   *int     `json:"max_cents,omitempty"`
	InStock    *bool    `json:"in_stock,omitempty"`
}

// Match reports whether it passes f.
func (f Filters) Match(it *Item) bool {
	if len(f.Categories) > 0 {
		ok := false
		for _, c := range f.Categories {
			if strings.EqualFold(c, it.Category) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if f.MinCents != nil && it.PriceCents < *f.MinCents {
		return false
	}
	if f.MaxCents != nil && it.PriceCents > *f.MaxCents {
		return false
	}
	return f.InStock == nil || !*f.InStock || it.InStock
}

// ParseFilters parses "category=sofas,lamps;price=10..50;available=true".
// Price bounds are in whole currency units; either side of ".." may be empty.
func ParseFilters(s string) (Filters, error) {
	var f Filters
	for _, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			return f, fmt.Errorf("filter %q: want key=value", part)
		}
		switch strings.TrimSpace(k) {
		case "category":
			for _, c := range strings.Split(v, ",") {
				if c = strings.TrimSpace(c); c != "" {
					f.Categories = append(f.Categories, c)
				}
			}
		case "price":
			lo, hi, ok := strings.Cut(v, "..")
			if !ok {
				return f, fmt.Errorf("price %q: want min..max", v)
			}
			if lo != "" {
				n, err := units(lo)
				if err != nil {
					return f, err
				}
				f.MinCents = &n
			}
			if hi != "" {
				n, err := units(hi)
				if err != nil {
					return f, err
				}
				f.MaxCents = &n
			}
		case "available":
			b := v == "true" || v == "1"
			if !b && v != "false" && v != "0" {
				return f, fmt.Errorf("available %q: want true|false", v)
			}
			f.InStock = &b
		default:
			return f, fmt.Errorf("unknown filter %q", k)
		}
	}
	return f, nil
}

func units(s string) (int, error) {
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &n); err != nil || n < 0 {
		return 0, fmt.Errorf("bad price %q", s)
	}
	return n * 100, nil
}

// Event is a user interaction.
type Event struct {
	User    string `json:"user"`
	Session string `json:"session,omitempty"`
	Item    string `json:"item"`
	Type    string `json:"type"` // view | click | purchase
}

// Weight is the signal strength of an event type; 0 means invalid.
func Weight(t string) float64 {
	switch t {
	case "view":
		return 1
	case "click":
		return 2
	case "purchase":
		return 4
	}
	return 0
}

// Session is a synthetic browsing session.
type Session struct {
	ID    string   `json:"id"`
	User  string   `json:"user"`
	Items []string `json:"items"`
}

// WriteJSONL writes one JSON value per line.
func WriteJSONL[T any](path string, rows []T) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	enc := json.NewEncoder(w)
	for _, r := range rows {
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
	return w.Flush()
}

// ReadJSONL reads a file written by WriteJSONL.
func ReadJSONL[T any](path string) ([]T, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []T
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var v T
		if err := json.Unmarshal(sc.Bytes(), &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, sc.Err()
}
