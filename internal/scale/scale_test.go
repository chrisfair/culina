package scale

import "testing"

func TestNormalizeUnicodeFractions(t *testing.T) {
	if got := NormalizeUnicodeFractions("1½cups flour"); got != "1 1/2 cups flour" {
		t.Fatalf("got %q", got)
	}
	if got := NormalizeUnicodeFractions("¾ tsp salt"); got != "3/4 tsp salt" {
		t.Fatalf("got %q", got)
	}
	if got := NormalizeUnicodeFractions("2  tbsp   oil"); got != "2 tbsp oil" {
		t.Fatalf("got %q", got)
	}
}

func TestParseNumber(t *testing.T) {
	if v, ok := ParseNumber("1 1/2"); !ok || v != 1.5 {
		t.Fatalf("1 1/2: got %v %v", v, ok)
	}
	if v, ok := ParseNumber("3/4"); !ok || v != 0.75 {
		t.Fatalf("3/4: got %v %v", v, ok)
	}
	if v, ok := ParseNumber("2.25"); !ok || v != 2.25 {
		t.Fatalf("2.25: got %v %v", v, ok)
	}
	if _, ok := ParseNumber(""); ok {
		t.Fatalf("expected false for empty")
	}
	if _, ok := ParseNumber("1/0"); ok {
		t.Fatalf("expected false for div by zero")
	}
	if _, ok := ParseNumber("abc"); ok {
		t.Fatalf("expected false for invalid")
	}
	if _, ok := ParseNumber("a/b"); ok {
		t.Fatalf("expected false for non-numeric fraction")
	}
	if _, ok := ParseNumber("/2"); ok {
		t.Fatalf("expected false for leading slash")
	}
}

func TestNormalizeUnit(t *testing.T) {
	cases := map[string]string{
		"":            "",
		"  ":          "",
		"tbsp.":       "tbsp",
		"Tablespoons": "tbsp",
		"tsps":        "tsp",
		"cups":        "cup",
		"Ounces":      "oz",
		"widget":      "widget",
	}
	for in, want := range cases {
		if got := NormalizeUnit(in); got != want {
			t.Fatalf("NormalizeUnit(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseIngredient(t *testing.T) {
	if got := ParseIngredient("   "); got.RawText != "" || got.Item != "" {
		t.Fatalf("expected empty ingredient, got %+v", got)
	}
	if got := ParseIngredient("2-3 cups"); got.Item != "cups" || got.Note != "2–3" {
		t.Fatalf("unexpected no-trailing-item parse: %+v", got)
	}
	if got := ParseIngredient("- 1 lb beef"); got.Unit != "lb" || got.Item != "beef" {
		t.Fatalf("unexpected bullet parse: %+v", got)
	}

	tests := []struct {
		raw  string
		qty  float64
		hasQ bool
		unit string
		item string
		note string
	}{
		{"1 1/2 cups all-purpose flour, sifted", 1.5, true, "cup", "all-purpose flour", "sifted"},
		{"½ tsp kosher salt", 0.5, true, "tsp", "kosher salt", ""},
		{"2-3 cloves garlic (minced)", 2, true, "clove", "garlic", "2–3, minced"},
		{"Salt and freshly ground pepper", 0, false, "", "Salt and freshly ground pepper", ""},
		{"3 tablespoons olive oil", 3, true, "tbsp", "olive oil", ""},
		{"1½ lb chicken thighs", 1.5, true, "lb", "chicken thighs", ""},
	}
	for _, tc := range tests {
		got := ParseIngredient(tc.raw)
		if tc.hasQ {
			if got.Quantity == nil {
				t.Fatalf("%q: expected quantity %v, got nil", tc.raw, tc.qty)
			}
			if diff := *got.Quantity - tc.qty; diff > 0.001 || diff < -0.001 {
				t.Fatalf("%q: expected qty %v, got %v", tc.raw, tc.qty, *got.Quantity)
			}
		} else if got.Quantity != nil {
			t.Fatalf("%q: expected nil quantity, got %v", tc.raw, *got.Quantity)
		}
		if got.Unit != tc.unit {
			t.Fatalf("%q: expected unit %q, got %q", tc.raw, tc.unit, got.Unit)
		}
		if got.Item != tc.item {
			t.Fatalf("%q: expected item %q, got %q", tc.raw, tc.item, got.Item)
		}
		if got.Note != tc.note {
			t.Fatalf("%q: expected note %q, got %q", tc.raw, tc.note, got.Note)
		}
	}
}

func TestFormatQuantity(t *testing.T) {
	cases := map[float64]string{
		0:     "",
		-1:    "",
		0.01:  "0",
		0.125: "1/8",
		0.25:  "1/4",
		0.333: "1/3",
		0.5:   "1/2",
		0.667: "2/3",
		0.75:  "3/4",
		0.98:  "1",
		1.5:   "1 1/2",
		2.0:   "2",
		1.2:   "1.2",
	}
	for in, want := range cases {
		if got := FormatQuantity(in); got != want {
			t.Fatalf("FormatQuantity(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestClassifyAisle(t *testing.T) {
	cases := map[string]string{
		"":                             "Other",
		"yellow onion":                 "Produce",
		"freshly ground black pepper":  "Spices & Oils",
		"white pepper":                 "Spices & Oils",
		"red pepper flakes":            "Spices & Oils",
		"bell pepper":                  "Produce",
		"whole milk":                   "Dairy & Eggs",
		"chicken breast":               "Meat & Seafood",
		"sourdough bread":              "Bakery",
		"frozen peas":                  "Frozen",
		"olive oil":                    "Spices & Oils",
		"all-purpose flour":            "Pantry",
		"red wine":                     "Beverages",
		"unclassified mystery powder":  "Other",
	}
	for in, want := range cases {
		if got := ClassifyAisle(in); got != want {
			t.Fatalf("ClassifyAisle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetectTimerMinutes(t *testing.T) {
	if got := DetectTimerMinutes("Bake for 25 minutes until golden."); got != 25 {
		t.Fatalf("got %d", got)
	}
	if got := DetectTimerMinutes("Simmer gently for 1.5 hours."); got != 90 {
		t.Fatalf("got %d", got)
	}
	if got := DetectTimerMinutes("Serve immediately."); got != 0 {
		t.Fatalf("got %d", got)
	}
}
