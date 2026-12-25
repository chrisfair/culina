package exporter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"culina/internal/models"
)

func TestSafeSlug(t *testing.T) {
	if got := SafeSlug("  Garlic & Butter Pasta! "); got != "garlic-butter-pasta" {
		t.Fatalf("got %q", got)
	}
	if got := SafeSlug("!!!"); got != "recipe" {
		t.Fatalf("got %q", got)
	}
}

func TestToMarkdownFullAndFallback(t *testing.T) {
	q1 := 2.0
	q2 := 1.0
	r := models.Recipe{
		Name:           "Garlic Butter Pasta",
		Description:    "Simple weeknight dinner.",
		Servings:       4,
		PrepTime:       "5 min",
		CookTime:       "10 min",
		TotalTime:      "15 min",
		SourceURL:      "https://example.com/pasta",
		YoutubeChannel: "Kitchen Channel",
		Categories:     []string{"Dinner"},
		Tags:           []string{"pasta", "quick"},
		Notes:          "Reserve pasta water.",
		Ingredients: []models.Ingredient{
			{Section: "Sauce", RawText: "2 tbsp butter", Quantity: &q1, Unit: "tbsp", Item: "butter"},
			{Section: "Sauce", Quantity: &q2, Unit: "cup", Item: "pasta water", Note: "warm"},
		},
		Steps: []models.Step{
			{Section: "Cook", Title: "Boil", Instruction: "Boil water and cook pasta.", TimerMinutes: 9},
			{Section: "Cook", Instruction: "Toss with butter and serve."},
		},
	}

	md := ToMarkdown(r)
	for _, want := range []string{
		"# Garlic Butter Pasta",
		"servings: 4 servings",
		`prep_time: "5 min"`,
		`cook_time: "10 min"`,
		`total_time: "15 min"`,
		`source: "https://example.com/pasta"`,
		`channel: "Kitchen Channel"`,
		"categories: [Dinner]",
		"### Sauce",
		"- 1 cup pasta water (warm)",
		"### Cook",
		"**Boil**: Boil water and cook pasta. *(9 min)*",
		"2. Toss with butter and serve.",
		"## Notes",
		"Reserve pasta water.",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestToCooklangVariants(t *testing.T) {
	q2 := 2.0
	q1 := 1.0
	r := models.Recipe{
		Name:      "Soup",
		Servings:  4,
		TotalTime: "30 min",
		SourceURL: "https://example.com/soup",
		Tags:      []string{"soup"},
		Notes:     "Freeze leftovers.",
		Ingredients: []models.Ingredient{
			{Quantity: &q2, Unit: "tbsp", Item: "butter", Note: "unsalted"},
			{Quantity: &q1, Item: "onion"},
			{RawText: "salt to taste"},
		},
		Steps: []models.Step{
			{Instruction: "Melt butter and soften onion.", TimerMinutes: 5},
			{Instruction: "Season and serve."},
		},
	}
	cook := ToCooklang(r)
	for _, want := range []string{
		">> source: https://example.com/soup",
		">> servings: 4",
		">> time: 30 min",
		">> tags: soup",
		"@butter{2%tbsp} (unsalted)",
		"@onion{1}",
		"@salt to taste{}",
		"~{5%minutes}",
		"Season and serve.",
		"-- Notes\nFreeze leftovers.",
	} {
		if !strings.Contains(cook, want) {
			t.Fatalf("cooklang missing %q:\n%s", want, cook)
		}
	}
}

func TestWriteExportFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "exports")
	path, err := WriteExportFile(dir, "../pasta.md", "# Pasta\n")
	if err != nil {
		t.Fatalf("WriteExportFile: %v", err)
	}
	if filepath.Dir(path) != dir {
		t.Fatalf("expected file inside %q, got %q", dir, path)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "# Pasta\n" {
		t.Fatalf("unexpected file content: %q err=%v", string(data), err)
	}

	// File blocking directory creation returns an error.
	blocker := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocker, []byte("x"), 0o644)
	if _, err := WriteExportFile(filepath.Join(blocker, "sub"), "a.md", "hi"); err == nil {
		t.Fatalf("expected MkdirAll error")
	}
	// Directory path as filename returns a WriteFile error.
	_ = os.MkdirAll(filepath.Join(dir, "subdir"), 0o755)
	if _, err := WriteExportFile(dir, "subdir", "hi"); err == nil {
		t.Fatalf("expected WriteFile error on directory target")
	}
}
