package catalog

import (
	"reflect"
	"testing"
)

func TestParseFilters(t *testing.T) {
	f, err := ParseFilters("category=sofa,lamp;price=10..50;available=true")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.Categories, []string{"sofa", "lamp"}) || *f.MinCents != 1000 || *f.MaxCents != 5000 || !*f.InStock {
		t.Fatalf("%+v", f)
	}
	for _, bad := range []string{"price=10", "colour=red", "available=maybe", "price=x..2"} {
		if _, err := ParseFilters(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestFilterMatch(t *testing.T) {
	f, _ := ParseFilters("price=..50;available=true")
	if f.Match(&Item{PriceCents: 6000, InStock: true}) || f.Match(&Item{PriceCents: 1000, InStock: false}) || !f.Match(&Item{PriceCents: 4999, InStock: true}) {
		t.Fatal("filter match wrong")
	}
}

func TestGenerateDeterministic(t *testing.T) {
	a, b := Generate(200, 1), Generate(200, 1)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("not deterministic")
	}
	s := GenerateSessions(a, 3, 2, 1)
	if len(s) != 6 || len(s[0].Items) < 3 {
		t.Fatalf("sessions: %d", len(s))
	}
}
