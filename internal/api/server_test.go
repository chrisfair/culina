package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"culina/internal/models"
	"culina/internal/store"
)

func TestAPIRecipeShoppingMealPlanFlow(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	h := NewServer(st, nil).Handler()

	// Create recipe
	q := 2.0
	body, _ := json.Marshal(models.Recipe{
		Name:     "Simple Soup",
		Servings: 4,
		Ingredients: []models.Ingredient{
			{RawText: "2 cups broth", Quantity: &q, Unit: "cup", Item: "broth"},
		},
		Steps: []models.Step{{Instruction: "Simmer for 20 minutes."}},
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/recipes", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create recipe: %d %s", rec.Code, rec.Body.String())
	}
	var created models.Recipe
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// Add recipe ingredients to default shopping list
	listsRec := httptest.NewRecorder()
	h.ServeHTTP(listsRec, httptest.NewRequest(http.MethodGet, "/api/shopping-lists", nil))
	var lists []models.ShoppingList
	_ = json.Unmarshal(listsRec.Body.Bytes(), &lists)
	if len(lists) == 0 {
		t.Fatalf("expected default shopping list")
	}

	addBody, _ := json.Marshal(map[string]any{"recipe_id": created.ID, "servings": 8})
	addRec := httptest.NewRecorder()
	h.ServeHTTP(addRec, httptest.NewRequest(http.MethodPost, "/api/shopping-lists/"+strconv.FormatInt(lists[0].ID, 10)+"/from-recipe", bytes.NewReader(addBody)))
	if addRec.Code != http.StatusOK {
		t.Fatalf("from-recipe: %d %s", addRec.Code, addRec.Body.String())
	}

	itemsRec := httptest.NewRecorder()
	h.ServeHTTP(itemsRec, httptest.NewRequest(http.MethodGet, "/api/shopping-lists/"+strconv.FormatInt(lists[0].ID, 10)+"/items", nil))
	var items []models.ShoppingItem
	_ = json.Unmarshal(itemsRec.Body.Bytes(), &items)
	if len(items) != 1 || items[0].Quantity == nil || *items[0].Quantity != 4 {
		t.Fatalf("expected scaled broth qty 4, got %+v", items)
	}

	// Export markdown
	expRec := httptest.NewRecorder()
	h.ServeHTTP(expRec, httptest.NewRequest(http.MethodGet, "/api/recipes/"+strconv.FormatInt(created.ID, 10)+"/export?format=md", nil))
	if expRec.Code != http.StatusOK || !bytes.Contains(expRec.Body.Bytes(), []byte("# Simple Soup")) {
		t.Fatalf("export md failed: %d", expRec.Code)
	}

	// Meta endpoint
	metaRec := httptest.NewRecorder()
	h.ServeHTTP(metaRec, httptest.NewRequest(http.MethodGet, "/api/meta", nil))
	if metaRec.Code != http.StatusOK {
		t.Fatalf("meta failed: %d", metaRec.Code)
	}

	// Local ingredient search endpoint
	searchBody, _ := json.Marshal(models.IngredientSearchRequest{Ingredients: []string{"broth"}})
	searchRec := httptest.NewRecorder()
	h.ServeHTTP(searchRec, httptest.NewRequest(http.MethodPost, "/api/search/local-ingredients", bytes.NewReader(searchBody)))
	if searchRec.Code != http.StatusOK {
		t.Fatalf("local-ingredients search failed: %d %s", searchRec.Code, searchRec.Body.String())
	}
	var matches []models.LocalIngredientMatch
	if err := json.Unmarshal(searchRec.Body.Bytes(), &matches); err != nil || len(matches) != 1 || matches[0].Recipe.Name != "Simple Soup" {
		t.Fatalf("unexpected local ingredient matches: %+v err=%v", matches, err)
	}
}
