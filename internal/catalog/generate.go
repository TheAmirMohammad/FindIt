package catalog

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"
)

// ProductType is one kind of product. Alt is a second common name. Curated means
// the synonym list shipped to the query rewriter knows the pair; the others are
// deliberately unknown to it, so synonym recall is imperfect like in real life.
type ProductType struct {
	Name, Alt, Category string
	LoEUR, HiEUR        int
	Curated             bool
}

// Types is the generator's product table.
var Types = []ProductType{
	{"sofa", "couch", "furniture", 300, 1800, true},
	{"armchair", "recliner", "furniture", 120, 900, true},
	{"bookshelf", "bookcase", "furniture", 60, 500, true},
	{"desk", "workstation", "furniture", 90, 700, false},
	{"wardrobe", "closet", "furniture", 150, 1200, true},
	{"table", "stand", "furniture", 40, 600, false},
	{"floorlamp", "torchiere", "lighting", 30, 250, false},
	{"desklamp", "tasklight", "lighting", 15, 120, false},
	{"pendant", "chandelier", "lighting", 40, 400, false},
	{"skillet", "frypan", "kitchen", 12, 90, true},
	{"saucepan", "casserole", "kitchen", 15, 110, false},
	{"kettle", "boiler", "kitchen", 15, 120, true},
	{"blender", "liquidiser", "kitchen", 25, 250, true},
	{"toaster", "toastmaker", "kitchen", 15, 130, false},
	{"chopping board", "cutting board", "kitchen", 8, 60, true},
	{"jacket", "coat", "apparel", 40, 400, true},
	{"sneakers", "trainers", "apparel", 35, 220, true},
	{"backpack", "rucksack", "apparel", 20, 180, true},
	{"sweater", "jumper", "apparel", 25, 190, true},
	{"trousers", "pants", "apparel", 25, 160, true},
	{"scarf", "muffler", "apparel", 10, 90, false},
	{"headphones", "earphones", "electronics", 20, 400, true},
	{"laptop", "notebook", "electronics", 450, 2400, true},
	{"monitor", "display", "electronics", 90, 900, true},
	{"keyboard", "keypad", "electronics", 15, 220, false},
	{"speaker", "loudspeaker", "electronics", 20, 500, false},
	{"tracker", "wearable", "electronics", 30, 350, false},
	{"tent", "shelter", "outdoor", 50, 600, false},
	{"sleepingbag", "bedroll", "outdoor", 30, 300, false},
	{"bottle", "flask", "outdoor", 8, 55, true},
	{"bicycle", "bike", "outdoor", 200, 2500, true},
	{"rug", "carpet", "home", 25, 500, true},
	{"curtains", "drapes", "home", 20, 200, true},
	{"pillow", "cushion", "home", 8, 70, true},
	{"towel", "bathsheet", "home", 6, 60, false},
	{"duvet", "quilt", "home", 30, 260, true},
	{"mug", "teacup", "kitchen", 4, 30, false},
}

// Colors, Brands and per-category materials of the generator.
var (
	Colors = []string{"black", "white", "grey", "red", "blue", "green", "yellow", "brown", "beige", "pink"}
	Brands = []string{"Nordvik", "Alpenhaus", "Kestrel", "Marlow", "Oakhurst", "Lumen", "Tessera", "Borealis", "Fennel", "Quarry", "Vantage", "Solace"}

	materials = map[string][]string{
		"furniture":   {"oak", "walnut", "velvet", "leather", "metal"},
		"lighting":    {"brass", "glass", "ceramic", "steel"},
		"kitchen":     {"steel", "ceramic", "bamboo", "glass", "iron"},
		"apparel":     {"wool", "cotton", "leather", "nylon", "denim"},
		"electronics": {"aluminium", "plastic", "magnesium"},
		"outdoor":     {"nylon", "canvas", "aluminium", "steel"},
		"home":        {"cotton", "linen", "wool", "jute"},
	}
	useCase = map[string]string{
		"furniture": "a living room or study", "lighting": "reading and ambient light",
		"kitchen": "everyday cooking", "apparel": "daily wear in changing weather",
		"electronics": "work and entertainment", "outdoor": "camping and trips",
		"home": "a cosy bedroom or hallway",
	}
)

// Materials of a category.
func Materials(cat string) []string { return materials[cat] }

// SynonymGroups returns the curated synonym list handed to the query rewriter.
func SynonymGroups() [][]string {
	var g [][]string
	for _, t := range Types {
		if t.Curated {
			g = append(g, []string{t.Name, t.Alt})
		}
	}
	return g
}

// Generate builds n items deterministically from seed.
func Generate(n int, seed uint64) []Item {
	r := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	items := make([]Item, 0, n)
	for i := 0; i < n; i++ {
		t := Types[r.IntN(len(Types))]
		color := Colors[r.IntN(len(Colors))]
		mat := materials[t.Category][r.IntN(len(materials[t.Category]))]
		brand := Brands[r.IntN(len(Brands))]
		titleName, descName := t.Name, t.Alt
		if r.Float64() < 0.4 {
			titleName, descName = t.Alt, t.Name
		}
		if r.Float64() < 0.3 { // some descriptions only use the title's name
			descName = titleName
		}
		// log-uniform price, ends in .99
		lo, hi := math.Log(float64(t.LoEUR)), math.Log(float64(t.HiEUR))
		price := int(math.Exp(lo+r.Float64()*(hi-lo)))*100 - 1
		if price < 99 {
			price = 99
		}
		items = append(items, Item{
			ID:          fmt.Sprintf("it-%05d", i),
			Title:       fmt.Sprintf("%s %s %s %s", brand, color, mat, titleName),
			Description: fmt.Sprintf("A %s %s %s in %s finish by %s, made for %s.", mat, descName, t.Category, color, brand, useCase[t.Category]),
			Category:    t.Category,
			Brand:       brand,
			PriceCents:  price,
			InStock:     r.Float64() < 0.85,
			CreatedAt:   now.Add(-time.Duration(r.IntN(365*24)) * time.Hour),
			Attrs:       map[string]string{"type": t.Name, "color": color, "material": mat, "brand": brand},
		})
	}
	return items
}

// complements: types often browsed together, the source of the co-view signal.
var complements = map[string][]string{
	"sofa": {"table", "rug", "floorlamp", "pillow"}, "armchair": {"floorlamp", "rug", "table"},
	"desk": {"desklamp", "keyboard", "monitor", "laptop"}, "laptop": {"backpack", "headphones", "monitor"},
	"jacket": {"scarf", "trousers", "sneakers"}, "sneakers": {"trousers", "backpack"},
	"tent": {"sleepingbag", "bottle", "backpack"}, "bicycle": {"bottle", "backpack"},
	"skillet": {"chopping board", "saucepan", "kettle"}, "blender": {"mug", "chopping board"},
	"wardrobe": {"sweater", "trousers", "jacket"}, "duvet": {"pillow", "curtains", "towel"},
}

// GenerateSessions builds synthetic browsing sessions. Each user has a latent
// preferred colour; sessions start on a random item and mostly continue with a
// complementary type, preferring the user's colour.
func GenerateSessions(items []Item, users, perUser int, seed uint64) []Session {
	r := rand.New(rand.NewPCG(seed, 0xabcdef12345))
	byType := map[string][]int{}
	for i, it := range items {
		byType[it.Attrs["type"]] = append(byType[it.Attrs["type"]], i)
	}
	pick := func(typ, color string) *Item {
		idx := byType[typ]
		for try := 0; try < 6; try++ {
			it := &items[idx[r.IntN(len(idx))]]
			if it.Attrs["color"] == color {
				return it
			}
		}
		return &items[idx[r.IntN(len(idx))]]
	}
	var out []Session
	for u := 0; u < users; u++ {
		color := Colors[u%len(Colors)]
		for s := 0; s < perUser; s++ {
			cur := pick(Types[r.IntN(len(Types))].Name, color)
			seen := []string{cur.ID}
			for len(seen) < 3+r.IntN(5) {
				next := complements[cur.Attrs["type"]]
				if len(next) == 0 || r.Float64() < 0.2 {
					cur = pick(Types[r.IntN(len(Types))].Name, color)
				} else {
					cur = pick(next[r.IntN(len(next))], color)
				}
				seen = append(seen, cur.ID)
			}
			out = append(out, Session{ID: fmt.Sprintf("s-%d-%d", u, s), User: fmt.Sprintf("u-%d", u), Items: seen})
		}
	}
	return out
}
