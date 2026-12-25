package exporter

import (
	"strings"
	"testing"

	"culina/internal/models"
)

func TestToMarkdownAndCooklang(t *testing.T) {
	q := 2.0
	r := models.Recipe{
		Name:      "Garlic Butter Pasta",
		Servings:  4,
		SourceURL: "https://example.com/pasta",
		Tags:      []string{"pasta", "quick"},
		Ingredients: []models.Ingredient{
			{RawText: "2 tbsp butter", Quantity: &q, Unit: "tbsp", Item: "butter"},
		},
		Steps: []models.Step{
			{Instruction: "Boil water and cook pasta.", TimerMinutes: 9},
		},
	}

	md := ToMarkdown(r)
	if !strings.Contains(md, "# Garlic Butter Pasta") || !strings.Contains(md, "*(9 min)*") {
		t.Fatalf("unexpected markdown:\n%s", md)
	}

	cook := ToCooklang(r)
	if !strings.Contains(cook, ">> source: https://example.com/pasta") ||
		!strings.Contains(cook, "@butter{2%tbsp}") ||
		!strings.Contains(cook, "~{9%minutes}") {
		t.Fatalf("unexpected cooklang:\n%s", cook)
	}
}
