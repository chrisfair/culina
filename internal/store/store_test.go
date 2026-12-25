package store

import (
	"testing"

	"culina/internal/models"
)

func TestStoreCRUDMealPlanShopping(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()

	q1 := 1.0
	q2 := 2.0
	r, err := s.CreateRecipe(models.Recipe{
		Name:       "Classic Carbonara",
		Servings:   4,
		SourceType: "youtube",
		Categories: []string{"Dinner", "Pasta"},
		Tags:       []string{"italian", "quick"},
		Ingredients: []models.Ingredient{
			{RawText: "1 lb spaghetti", Quantity: &q1, Unit: "lb", Item: "spaghetti"},
			{RawText: "2 tbsp olive oil", Quantity: &q2, Unit: "tbsp", Item: "olive oil"},
		},
		Steps: []models.Step{
			{Instruction: "Boil pasta for 10 minutes."},
		},
	})
	if err != nil {
		t.Fatalf("CreateRecipe: %v", err)
	}
	if r.Steps[0].TimerMinutes != 10 {
		t.Fatalf("expected auto timer 10, got %d", r.Steps[0].TimerMinutes)
	}

	got, err := s.ListRecipes(models.RecipeFilter{Query: "spaghetti"})
	if err != nil || len(got) != 1 {
		t.Fatalf("ListRecipes(query): len=%d err=%v", len(got), err)
	}

	r, err = s.MarkCooked(r.ID)
	if err != nil || r.CookCount != 1 {
		t.Fatalf("MarkCooked: count=%d err=%v", r.CookCount, err)
	}

	listID, err := s.DefaultShoppingListID()
	if err != nil {
		t.Fatalf("DefaultShoppingListID: %v", err)
	}
	if _, err := s.AddRecipeIngredientsToList(listID, r.ID, 4); err != nil {
		t.Fatalf("AddRecipeIngredientsToList 1: %v", err)
	}
	// Adding again should merge quantities on unchecked matching items.
	if _, err := s.AddRecipeIngredientsToList(listID, r.ID, 4); err != nil {
		t.Fatalf("AddRecipeIngredientsToList 2: %v", err)
	}
	items, err := s.ListShoppingItems(listID)
	if err != nil || len(items) != 2 {
		t.Fatalf("expected 2 merged items, got %d (err=%v)", len(items), err)
	}
	for _, it := range items {
		if it.Item == "spaghetti" && (it.Quantity == nil || *it.Quantity != 2.0) {
			t.Fatalf("expected merged spaghetti qty 2, got %v", it.Quantity)
		}
	}

	mp, err := s.AddMealPlan(models.MealPlanEntry{
		Date:     "2026-12-25",
		Slot:     "dinner",
		RecipeID: &r.ID,
		Servings: 4,
	})
	if err != nil || mp.RecipeName != "Classic Carbonara" {
		t.Fatalf("AddMealPlan: %+v err=%v", mp, err)
	}

	backup, err := s.ExportBackup()
	if err != nil || len(backup.Recipes) != 1 {
		t.Fatalf("ExportBackup: recipes=%d err=%v", len(backup.Recipes), err)
	}

	if _, ok := s.SafeImagePath("../etc/passwd"); ok {
		t.Fatalf("expected traversal rejection")
	}
}
