package scale

import "testing"

func TestParseIngredient(t *testing.T) {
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
		0.25:  "1/4",
		0.333: "1/3",
		0.5:   "1/2",
		0.667: "2/3",
		0.75:  "3/4",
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
	if got := ClassifyAisle("yellow onion"); got != "Produce" {
		t.Fatalf("got %q", got)
	}
	if got := ClassifyAisle("freshly ground black pepper"); got != "Spices & Oils" {
		t.Fatalf("got %q", got)
	}
	if got := ClassifyAisle("whole milk"); got != "Dairy & Eggs" {
		t.Fatalf("got %q", got)
	}
	if got := ClassifyAisle("chicken breast"); got != "Meat & Seafood" {
		t.Fatalf("got %q", got)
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
