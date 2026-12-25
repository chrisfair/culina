package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"culina/internal/models"
)

func TestOpenAndDirs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "recipes")
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()
	if s.DataDir() != dir || s.ImagesDir() != filepath.Join(dir, "images") || s.ExportsDir() != filepath.Join(dir, "exports") {
		t.Fatalf("unexpected dirs: %s %s %s", s.DataDir(), s.ImagesDir(), s.ExportsDir())
	}

	// File blocking dir creation returns error.
	blocker := filepath.Join(t.TempDir(), "blocker")
	_ = os.WriteFile(blocker, []byte("x"), 0o644)
	if _, err := Open(filepath.Join(blocker, "sub")); err == nil {
		t.Fatalf("expected error when data dir cannot be created")
	}

	// Default home dir path check when open on isolated HOME.
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	s2, err := Open("")
	if err != nil {
		t.Fatalf("Open default: %v", err)
	}
	defer func() { _ = s2.Close() }()
	if s2.DataDir() != filepath.Join(fakeHome, "Documents", "Recipes") {
		t.Fatalf("unexpected default DataDir: %s", s2.DataDir())
	}
}

func TestStoreCRUDFiltersAndErrors(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()

	if _, err := s.RandomRecipe(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on empty RandomRecipe, got %v", err)
	}
	if _, err := s.GetRecipe(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on GetRecipe, got %v", err)
	}
	if _, err := s.CreateRecipe(models.Recipe{Name: "   "}); err == nil {
		t.Fatalf("expected error for empty name")
	}
	if _, err := s.UpdateRecipe(1, models.Recipe{Name: ""}); err == nil {
		t.Fatalf("expected error for empty name on update")
	}
	if _, err := s.UpdateRecipe(999, models.Recipe{Name: "Missing"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on UpdateRecipe, got %v", err)
	}
	if err := s.DeleteRecipe(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on DeleteRecipe, got %v", err)
	}
	if err := s.SetRecipeImage(999, "a.jpg"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on SetRecipeImage, got %v", err)
	}
	if _, err := s.MarkCooked(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on MarkCooked, got %v", err)
	}

	q1 := 1.0
	q2 := 2.0
	r, err := s.CreateRecipe(models.Recipe{
		Name:       "Classic Carbonara",
		Servings:   0,
		Rating:     9,
		Favorite:   true,
		SourceType: "youtube",
		Categories: []string{"Dinner", "Pasta", "dinner", " "},
		Tags:       []string{"italian", "quick"},
		Ingredients: []models.Ingredient{
			{RawText: "   "},
			{RawText: "1 lb spaghetti"},
			{Quantity: &q2, Unit: "tbsp", Item: "olive oil"},
			{RawText: "2 cloves garlic", Quantity: &q1, Unit: "clove", Item: "garlic"},
		},
		Steps: []models.Step{
			{Instruction: "   "},
			{Instruction: "Boil pasta for 10 minutes."},
		},
	})
	if err != nil {
		t.Fatalf("CreateRecipe: %v", err)
	}
	if r.Rating != 5 || r.Servings != 4 || r.Steps[0].TimerMinutes != 10 {
		t.Fatalf("unexpected defaults: %+v", r)
	}

	// Duplicate slug handling + rating clamping < 0 + blank slugify fallback.
	r2, err := s.CreateRecipe(models.Recipe{
		Name:       "Classic Carbonara",
		Rating:     -2,
		SourceType: "web",
		Categories: []string{"Lunch"},
		Tags:       []string{"weeknight"},
		Ingredients: []models.Ingredient{
			{RawText: "1 cup cream"},
		},
		Steps: []models.Step{{Instruction: "Warm cream."}},
	})
	if err != nil || r2.Slug != "classic-carbonara-2" || r2.Rating != 0 {
		t.Fatalf("unexpected duplicate recipe: %+v err=%v", r2, err)
	}
	r3, err := s.CreateRecipe(models.Recipe{Name: "!!!"})
	if err != nil || r3.Slug != "recipe" {
		t.Fatalf("expected fallback slug 'recipe', got %+v err=%v", r3, err)
	}

	// Update recipe & SetRecipeImage.
	r.Description = "Updated carbonara"
	r, err = s.UpdateRecipe(r.ID, r)
	if err != nil || r.Description != "Updated carbonara" {
		t.Fatalf("UpdateRecipe: %+v err=%v", r, err)
	}
	if err := s.SetRecipeImage(r.ID, "carbonara.jpg"); err != nil {
		t.Fatalf("SetRecipeImage: %v", err)
	}
	r, err = s.MarkCooked(r.ID)
	if err != nil || r.CookCount != 1 {
		t.Fatalf("MarkCooked: %+v err=%v", r, err)
	}

	// Filters & sorts.
	for _, tc := range []struct {
		name string
		f    models.RecipeFilter
		want int
	}{
		{"query", models.RecipeFilter{Query: "spaghetti"}, 1},
		{"category", models.RecipeFilter{Category: "dinner"}, 1},
		{"tag", models.RecipeFilter{Tag: "quick"}, 1},
		{"source", models.RecipeFilter{SourceType: "web"}, 1},
		{"favorite", models.RecipeFilter{Favorite: true}, 1},
		{"sort_name", models.RecipeFilter{Sort: "name"}, 3},
		{"sort_rating", models.RecipeFilter{Sort: "rating"}, 3},
		{"sort_cooked", models.RecipeFilter{Sort: "most_cooked"}, 3},
	} {
		list, err := s.ListRecipes(tc.f)
		if err != nil || len(list) != tc.want {
			t.Fatalf("%s: got %d want %d err=%v", tc.name, len(list), tc.want, err)
		}
	}

	if _, err := s.RandomRecipe(); err != nil {
		t.Fatalf("RandomRecipe populated: %v", err)
	}
	if n, err := s.CountRecipes(); err != nil || n != 3 {
		t.Fatalf("CountRecipes: %d err=%v", n, err)
	}
	if cats, err := s.ListCategories(); err != nil || len(cats) == 0 {
		t.Fatalf("ListCategories: %+v err=%v", cats, err)
	}
	if tags, err := s.ListTags(); err != nil || len(tags) == 0 {
		t.Fatalf("ListTags: %+v err=%v", tags, err)
	}

	if err := s.DeleteRecipe(r3.ID); err != nil {
		t.Fatalf("DeleteRecipe: %v", err)
	}
}

func TestMealPlansShoppingSettingsImagesBackup(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()

	q1 := 1.0
	r, err := s.CreateRecipe(models.Recipe{
		Name:     "Simple Stew",
		Servings: 4,
		Ingredients: []models.Ingredient{
			{RawText: "1 lb beef", Quantity: &q1, Unit: "lb", Item: "beef"},
			{RawText: "salt to taste", Item: "salt"},
			{RawText: "   "},
		},
		Steps: []models.Step{{Instruction: "Simmer."}},
	})
	if err != nil {
		t.Fatalf("CreateRecipe: %v", err)
	}

	// Meal plan errors & CRUD.
	if _, err := s.AddMealPlan(models.MealPlanEntry{}); err == nil {
		t.Fatalf("expected error for missing date")
	}
	mp, err := s.AddMealPlan(models.MealPlanEntry{Date: "2026-12-25", RecipeID: &r.ID})
	if err != nil || mp.Slot != "dinner" || mp.Servings != 4 || mp.RecipeName != "Simple Stew" {
		t.Fatalf("AddMealPlan: %+v err=%v", mp, err)
	}
	if plans, err := s.ListMealPlans("2026-12-01", "2026-12-31"); err != nil || len(plans) != 1 {
		t.Fatalf("ListMealPlans ranged: %+v err=%v", plans, err)
	}
	if err := s.DeleteMealPlan(mp.ID); err != nil {
		t.Fatalf("DeleteMealPlan: %v", err)
	}
	if err := s.DeleteMealPlan(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting missing meal plan, got %v", err)
	}

	// Shopping lists & items.
	if _, err := s.CreateShoppingList("  "); err == nil {
		t.Fatalf("expected error for empty list name")
	}
	l1, err := s.CreateShoppingList("Costco")
	if err != nil {
		t.Fatalf("CreateShoppingList: %v", err)
	}
	l2, err := s.CreateShoppingList("Costco")
	if err != nil || l2.ID != l1.ID {
		t.Fatalf("expected idempotent duplicate list: %+v %+v err=%v", l1, l2, err)
	}
	if _, err := s.AddOrMergeShoppingItem(models.ShoppingItem{}); err == nil {
		t.Fatalf("expected error for empty shopping item")
	}
	// Auto-default list + qty merge branches.
	it1, err := s.AddOrMergeShoppingItem(models.ShoppingItem{Item: "Flour", Quantity: nil, Unit: "cup"})
	if err != nil {
		t.Fatalf("AddOrMergeShoppingItem nil qty: %v", err)
	}
	q2 := 2.0
	if _, err := s.AddOrMergeShoppingItem(models.ShoppingItem{ListID: it1.ListID, Item: "Flour", Quantity: &q2, Unit: "cup"}); err != nil {
		t.Fatalf("merge nil+qty: %v", err)
	}
	if _, err := s.AddOrMergeShoppingItem(models.ShoppingItem{ListID: it1.ListID, Item: "Flour", Quantity: nil, Unit: "cup"}); err != nil {
		t.Fatalf("merge qty+nil: %v", err)
	}
	if _, err := s.AddRecipeIngredientsToList(it1.ListID, 999, 4); err == nil {
		t.Fatalf("expected error for missing recipe")
	}
	if _, err := s.AddRecipeIngredientsToList(it1.ListID, r.ID, 8); err != nil {
		t.Fatalf("AddRecipeIngredientsToList: %v", err)
	}
	if _, err := s.AddRecipeIngredientsToList(it1.ListID, r.ID, 4); err != nil {
		t.Fatalf("AddRecipeIngredientsToList merge: %v", err)
	}
	if n, err := s.TotalUncheckedShoppingItems(); err != nil || n == 0 {
		t.Fatalf("TotalUncheckedShoppingItems: %d err=%v", n, err)
	}
	items, err := s.ListShoppingItems(it1.ListID)
	if err != nil || len(items) == 0 {
		t.Fatalf("ListShoppingItems: %+v err=%v", items, err)
	}
	checked := true
	newName := "All-purpose flour"
	newAisle := "Pantry"
	if err := s.UpdateShoppingItem(it1.ID, &checked, &newName, &newAisle); err != nil {
		t.Fatalf("UpdateShoppingItem: %v", err)
	}
	if err := s.UpdateShoppingItem(999, &checked, nil, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on UpdateShoppingItem, got %v", err)
	}
	if err := s.ClearCheckedShoppingItems(it1.ListID); err != nil {
		t.Fatalf("ClearCheckedShoppingItems: %v", err)
	}
	if err := s.DeleteShoppingItem(items[0].ID); err != nil && !errors.Is(err, ErrNotFound) {
		t.Fatalf("DeleteShoppingItem: %v", err)
	}
	if err := s.DeleteShoppingItem(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on DeleteShoppingItem, got %v", err)
	}

	// Settings clamping + persistence.
	err = s.SaveSettings(models.AppSettings{
		AIProvider:        "bogus",
		AgyPath:           "/usr/bin/agy",
		AgyModel:          "flash",
		GeminiAPIKey:      "key",
		GeminiModel:       "",
		GeminiDirectVideo: true,
		Theme:             "neon",
		TextScale:         500,
	})
	if err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	cfg, err := s.GetSettings()
	if err != nil || cfg.AIProvider != "agy" || cfg.GeminiModel != "gemini-2.5-flash" || cfg.Theme != "auto" || cfg.TextScale != 100 {
		t.Fatalf("unexpected clamped settings: %+v err=%v", cfg, err)
	}
	_ = s.SaveSettings(models.AppSettings{AIProvider: "gemini_api", GeminiModel: "gemini-2.5-pro", Theme: "dark", TextScale: 150, LANEnabled: true, LANPort: 9123})
	cfg, _ = s.GetSettings()
	if cfg.AIProvider != "gemini_api" || cfg.Theme != "dark" || cfg.TextScale != 150 || !cfg.LANEnabled || cfg.LANPort != 9123 {
		t.Fatalf("unexpected saved settings: %+v", cfg)
	}
	_ = s.SaveSettings(models.AppSettings{LANPort: 80})
	cfg, _ = s.GetSettings()
	if cfg.LANPort != 8765 {
		t.Fatalf("expected clamped LANPort 8765, got %d", cfg.LANPort)
	}

	// Images.
	if _, err := s.SaveImageFromBytes("x", "image/png", nil); err == nil {
		t.Fatalf("expected error on empty image")
	}
	for _, ct := range []string{"image/png", "image/webp", "image/gif", "image/jpeg"} {
		fn, err := s.SaveImageFromBytes("test", ct, []byte("imgdata"))
		if err != nil {
			t.Fatalf("SaveImageFromBytes(%s): %v", ct, err)
		}
		if _, ok := s.SafeImagePath(fn); !ok {
			t.Fatalf("expected valid SafeImagePath for %s", fn)
		}
	}
	if _, ok := s.SafeImagePath("../etc/passwd"); ok {
		t.Fatalf("expected traversal rejection")
	}
	if _, ok := s.SafeImagePath("does-not-exist.jpg"); ok {
		t.Fatalf("expected missing image rejection")
	}

	// Backup export & import.
	bundle, err := s.ExportBackup()
	if err != nil || len(bundle.Recipes) != 1 {
		t.Fatalf("ExportBackup: %+v err=%v", bundle, err)
	}
	bundle.Recipes = append(bundle.Recipes, models.Recipe{Name: "  "})
	n, err := s.ImportBackup(bundle)
	if err != nil || n != 1 {
		t.Fatalf("ImportBackup: n=%d err=%v", n, err)
	}
}

func TestFindRecipesByIngredients(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()

	if res, err := s.FindRecipesByIngredients(nil, nil); err != nil || len(res) != 0 {
		t.Fatalf("expected empty matches for nil query, got %+v err=%v", res, err)
	}

	_, _ = s.CreateRecipe(models.Recipe{
		Name: "Garlic Chicken Skillet",
		Ingredients: []models.Ingredient{
			{RawText: "1 lb chicken thighs", Item: "chicken thighs"},
			{RawText: "3 cloves garlic", Item: "garlic"},
			{RawText: "1 tbsp olive oil", Item: "olive oil"},
		},
	})
	_, _ = s.CreateRecipe(models.Recipe{
		Name: "Mushroom Chicken Pasta",
		Ingredients: []models.Ingredient{
			{RawText: "1 lb chicken breast", Item: "chicken breast"},
			{RawText: "8 oz mushrooms", Item: "mushrooms"},
			{RawText: "2 cloves garlic", Item: "garlic"},
			{RawText: "8 oz pasta", Item: "pasta"},
		},
	})
	_, _ = s.CreateRecipe(models.Recipe{
		Name: "Simple Toast",
		Ingredients: []models.Ingredient{
			{RawText: "2 slices bread", Item: "bread"},
		},
	})

	matches, err := s.FindRecipesByIngredients([]string{"chickens", "chicken", " ", "garlic"}, nil)
	if err != nil || len(matches) != 2 {
		t.Fatalf("expected 2 matches, got %d err=%v", len(matches), err)
	}
	if matches[0].Recipe.Name != "Garlic Chicken Skillet" || matches[0].MatchCount != 2 || len(matches[0].Missing) != 1 {
		t.Fatalf("unexpected top match: %+v", matches[0])
	}

	filtered, err := s.FindRecipesByIngredients([]string{"chicken", "garlic"}, []string{" ", "mushrooms"})
	if err != nil || len(filtered) != 1 || filtered[0].Recipe.Name != "Garlic Chicken Skillet" {
		t.Fatalf("expected only Garlic Chicken Skillet, got %+v err=%v", filtered, err)
	}

	// Tie-break by name when matchCount and missing len match.
	_, _ = s.CreateRecipe(models.Recipe{
		Name:        "Alpha Chicken",
		Ingredients: []models.Ingredient{{RawText: "1 lb chicken"}, {RawText: "garlic"}, {RawText: "salt"}},
	})
	tied, _ := s.FindRecipesByIngredients([]string{"chicken", "garlic"}, []string{"mushrooms"})
	if len(tied) < 2 || tied[0].Recipe.Name != "Alpha Chicken" {
		t.Fatalf("expected Alpha Chicken first on tie-break, got %+v", tied)
	}
}

func TestStoreClosedDBErrors(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	// Delete default shopping list once while open to test DefaultShoppingListID recreation.
	_, _ = s.db.Exec(`DELETE FROM shopping_lists`)
	if id, err := s.DefaultShoppingListID(); err != nil || id <= 0 {
		t.Fatalf("DefaultShoppingListID recreate: %d err=%v", id, err)
	}
	_ = s.Close()

	// Exercise DB error paths cleanly.
	_, _ = s.CreateRecipe(models.Recipe{Name: "X"})
	_, _ = s.UpdateRecipe(1, models.Recipe{Name: "X"})
	_ = s.DeleteRecipe(1)
	_ = s.SetRecipeImage(1, "a.jpg")
	_, _ = s.MarkCooked(1)
	_, _ = s.GetRecipe(1)
	_, _ = s.ListRecipes(models.RecipeFilter{})
	_, _ = s.RandomRecipe()
	_, _ = s.ListCategories()
	_, _ = s.ListTags()
	_, _ = s.CountRecipes()
	_, _ = s.ListMealPlans("", "")
	_, _ = s.AddMealPlan(models.MealPlanEntry{Date: "2026-12-25"})
	_ = s.DeleteMealPlan(1)
	_, _ = s.ListShoppingLists()
	_, _ = s.CreateShoppingList("Groceries")
	_, _ = s.DefaultShoppingListID()
	_, _ = s.TotalUncheckedShoppingItems()
	_, _ = s.ListShoppingItems(1)
	_, _ = s.AddOrMergeShoppingItem(models.ShoppingItem{Item: "salt"})
	_, _ = s.AddRecipeIngredientsToList(1, 1, 4)
	_ = s.UpdateShoppingItem(1, nil, nil, nil)
	_ = s.DeleteShoppingItem(1)
	_ = s.ClearCheckedShoppingItems(1)
	_, _ = s.GetSettings()
	_ = s.SaveSettings(DefaultSettings())
	_, _ = s.ExportBackup()
	_, _ = s.ImportBackup(models.BackupBundle{Recipes: []models.Recipe{{Name: "X"}}})
	_, _ = s.FindRecipesByIngredients([]string{"salt"}, nil)

	// Dropping child tables one by one covers loadRecipeChildren, replaceChildrenTx, and ExportBackup error paths.
	s2, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open s2: %v", err)
	}
	r, _ := s2.CreateRecipe(models.Recipe{Name: "Child Err", Ingredients: []models.Ingredient{{RawText: "1 egg"}}, Steps: []models.Step{{Instruction: "Cook."}}})
	// Check ExportBackup and CreateRecipe errors with missing tables.
	s3, _ := Open(t.TempDir())
	_, _ = s3.db.Exec(`DROP TABLE shopping_items`)
	if _, err := s3.ExportBackup(); err == nil {
		t.Fatalf("expected ExportBackup shopping_items error")
	}
	_, _ = s3.db.Exec(`DROP TABLE shopping_lists`)
	if _, err := s3.ExportBackup(); err == nil {
		t.Fatalf("expected ExportBackup shopping_lists error")
	}
	_, _ = s3.db.Exec(`DROP TABLE meal_plans`)
	if _, err := s3.ExportBackup(); err == nil {
		t.Fatalf("expected ExportBackup meal_plans error")
	}
	_, _ = s3.db.Exec(`DROP TABLE settings`)
	if _, err := s3.GetSettings(); err == nil {
		t.Fatalf("expected GetSettings error")
	}
	_, _ = s3.db.Exec(`DROP TABLE recipes`)
	if _, err := s3.CreateRecipe(models.Recipe{Name: "NoTable"}); err == nil {
		t.Fatalf("expected uniqueSlug error on missing recipes table")
	}
	if _, err := s3.UpdateRecipe(1, models.Recipe{Name: "NoTable"}); err == nil {
		t.Fatalf("expected UpdateRecipe error on missing recipes table")
	}
	_ = s3.Close()

	// Dropping child tables on s2 covers loadRecipeChildren + replaceChildrenTx error paths.
	for _, tbl := range []string{"recipe_tags", "recipe_categories", "recipe_steps", "recipe_ingredients"} {
		_, _ = s2.db.Exec(`DROP TABLE ` + tbl)
		_ = s2.loadRecipeChildren(&r)
		_, _ = s2.CreateRecipe(models.Recipe{Name: "Drop " + tbl, Ingredients: []models.Ingredient{{RawText: "1 egg"}}, Steps: []models.Step{{Instruction: "Cook."}}, Categories: []string{"A"}, Tags: []string{"t"}})
		_, _ = s2.UpdateRecipe(r.ID, models.Recipe{Name: "Drop " + tbl})
	}
	// Duplicate empty raw_text + AddRecipeIngredientsToList with missing item table.
	s4, _ := Open(t.TempDir())
	r4, _ := s4.CreateRecipe(models.Recipe{Name: "NoIngs"})
	_, _ = s4.db.Exec(`DROP TABLE shopping_items`)
	_, _ = s4.AddRecipeIngredientsToList(1, r4.ID, 4)
	r5, _ := s4.CreateRecipe(models.Recipe{Name: "WithIng", Ingredients: []models.Ingredient{{RawText: "1 egg"}}})
	if _, err := s4.AddRecipeIngredientsToList(1, r5.ID, 4); err == nil {
		t.Fatalf("expected AddRecipeIngredientsToList error when shopping_items dropped")
	}
	_ = s4.Close()
	_ = s2.Close()

	// Exercise missing/corrupt DB path on migrate.
	badDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(badDir, "culina.db"), []byte("not a sqlite db"), 0o644)
	if _, err := Open(badDir); err == nil {
		t.Fatalf("expected error opening corrupt sqlite db")
	}
}
