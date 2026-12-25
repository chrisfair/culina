package models

// Ingredient represents one parsed line in a recipe's ingredient list.
type Ingredient struct {
	ID       int64    `json:"id"`
	RecipeID int64    `json:"recipe_id,omitempty"`
	Position int      `json:"position"`
	Section  string   `json:"section,omitempty"`
	RawText  string   `json:"raw_text"`
	Quantity *float64 `json:"quantity,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	Item     string   `json:"item"`
	Note     string   `json:"note,omitempty"`
}

// Step represents a single preparation instruction with an optional timer.
type Step struct {
	ID           int64  `json:"id"`
	RecipeID     int64  `json:"recipe_id,omitempty"`
	Position     int    `json:"position"`
	Section      string `json:"section,omitempty"`
	Title        string `json:"title,omitempty"`
	Instruction  string `json:"instruction"`
	TimerMinutes int    `json:"timer_minutes,omitempty"`
}

// Recipe is the core stored recipe record.
type Recipe struct {
	ID             int64        `json:"id"`
	Slug           string       `json:"slug"`
	Name           string       `json:"name"`
	Description    string       `json:"description,omitempty"`
	ImagePath      string       `json:"image_path,omitempty"`
	Servings       float64      `json:"servings"`
	ServingsUnit   string       `json:"servings_unit,omitempty"`
	PrepTime       string       `json:"prep_time,omitempty"`
	CookTime       string       `json:"cook_time,omitempty"`
	TotalTime      string       `json:"total_time,omitempty"`
	SourceURL      string       `json:"source_url,omitempty"`
	SourceType     string       `json:"source_type"` // "manual" | "web" | "youtube"
	YoutubeChannel string       `json:"youtube_channel,omitempty"`
	Rating         int          `json:"rating"`
	Favorite       bool         `json:"favorite"`
	Notes          string       `json:"notes,omitempty"`
	CookCount      int          `json:"cook_count"`
	LastCookedAt   string       `json:"last_cooked_at,omitempty"`
	Categories     []string     `json:"categories"`
	Tags           []string     `json:"tags"`
	Ingredients    []Ingredient `json:"ingredients"`
	Steps          []Step       `json:"steps"`
	CreatedAt      string       `json:"created_at"`
	UpdatedAt      string       `json:"updated_at"`
}

// RecipeFilter configures list queries.
type RecipeFilter struct {
	Query      string
	Category   string
	Tag        string
	SourceType string
	Favorite   bool
	Sort       string // "newest" | "name" | "rating" | "most_cooked"
}

// NamedCount is used for sidebar category and tag chips.
type NamedCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// MealPlanEntry maps a recipe or note to a calendar date and meal slot.
type MealPlanEntry struct {
	ID         int64   `json:"id"`
	Date       string  `json:"date"` // YYYY-MM-DD
	Slot       string  `json:"slot"` // "breakfast" | "lunch" | "dinner" | "snack"
	RecipeID   *int64  `json:"recipe_id,omitempty"`
	RecipeName string  `json:"recipe_name,omitempty"`
	RecipeImg  string  `json:"recipe_image,omitempty"`
	CustomText string  `json:"custom_text,omitempty"`
	Servings   float64 `json:"servings"`
}

// ShoppingList is a named checklist of grocery items.
type ShoppingList struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	UncheckedCount int    `json:"unchecked_count"`
	TotalCount     int    `json:"total_count"`
	CreatedAt      string `json:"created_at"`
}

// ShoppingItem represents one row in a shopping list.
type ShoppingItem struct {
	ID             int64    `json:"id"`
	ListID         int64    `json:"list_id"`
	Item           string   `json:"item"`
	Quantity       *float64 `json:"quantity,omitempty"`
	Unit           string   `json:"unit,omitempty"`
	Aisle          string   `json:"aisle"`
	Checked        bool     `json:"checked"`
	SourceRecipeID *int64   `json:"source_recipe_id,omitempty"`
	Notes          string   `json:"notes,omitempty"`
}

// AppSettings stores user-configurable AI and UI preferences.
type AppSettings struct {
	AIProvider        string `json:"ai_provider"` // "agy" | "gemini_api"
	AgyPath           string `json:"agy_path"`
	AgyModel          string `json:"agy_model"`
	GeminiAPIKey      string `json:"gemini_api_key"`
	GeminiModel       string `json:"gemini_model"`
	GeminiDirectVideo bool   `json:"gemini_direct_video"`
	Theme             string `json:"theme"`      // "auto" | "dark" | "light"
	TextScale         int    `json:"text_scale"` // 85..200
	LANEnabled        bool   `json:"lan_enabled"`
	LANPort           int    `json:"lan_port"`
}

// LANStatus reports the live state of optional local-network sharing.
type LANStatus struct {
	Running bool     `json:"running"`
	Port    int      `json:"port"`
	URLs    []string `json:"urls"`
	Error   string   `json:"error,omitempty"`
}

// ToolInfo describes an external CLI dependency.
type ToolInfo struct {
	Name    string `json:"name"`
	Found   bool   `json:"found"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
	Hint    string `json:"hint,omitempty"`
}

// ToolStatus reports local dependency readiness.
type ToolStatus struct {
	Agy   ToolInfo `json:"agy"`
	YtDlp ToolInfo `json:"yt_dlp"`
}

// MetaResponse powers sidebar filters and settings status checks.
type MetaResponse struct {
	DataDir        string       `json:"data_dir"`
	ExportsDir     string       `json:"exports_dir"`
	RecipeCount    int          `json:"recipe_count"`
	UncheckedItems int          `json:"unchecked_items"`
	Categories     []NamedCount `json:"categories"`
	Tags           []NamedCount `json:"tags"`
	Tools          ToolStatus   `json:"tools"`
	LAN            LANStatus    `json:"lan"`
}

// ImportResult is returned by URL/YouTube/text importers.
type ImportResult struct {
	Recipe   Recipe   `json:"recipe"`
	Provider string   `json:"provider"`
	Warnings []string `json:"warnings,omitempty"`
}

// BackupBundle holds the entire database in portable JSON form.
type BackupBundle struct {
	Version       int             `json:"version"`
	ExportedAt    string          `json:"exported_at"`
	Recipes       []Recipe        `json:"recipes"`
	MealPlans     []MealPlanEntry `json:"meal_plans"`
	ShoppingLists []ShoppingList  `json:"shopping_lists"`
	ShoppingItems []ShoppingItem  `json:"shopping_items"`
	Settings      AppSettings     `json:"settings"`
}

// IngredientSearchRequest carries on-hand ingredients and filters for local/web search.
type IngredientSearchRequest struct {
	Ingredients    []string `json:"ingredients"`
	Style          string   `json:"style,omitempty"`
	Exclude        string   `json:"exclude,omitempty"`
	StrictPantry   bool     `json:"strict_pantry,omitempty"`
	IncludeYouTube bool     `json:"include_youtube"`
	Limit          int      `json:"limit,omitempty"`
}

// LocalIngredientMatch ranks a stored recipe against on-hand ingredients.
type LocalIngredientMatch struct {
	Recipe           Recipe   `json:"recipe"`
	Matched          []string `json:"matched"`
	Missing          []string `json:"missing"`
	MatchCount       int      `json:"match_count"`
	TotalIngredients int      `json:"total_ingredients"`
	Score            float64  `json:"score"`
}

// WebRecipeResult represents one recipe found on the internet.
type WebRecipeResult struct {
	Title              string   `json:"title"`
	URL                string   `json:"url"`
	SourceName         string   `json:"source_name"`
	IsYouTube          bool     `json:"is_youtube"`
	Summary            string   `json:"summary"`
	EstimatedTime      string   `json:"estimated_time,omitempty"`
	MatchedIngredients []string `json:"matched_ingredients"`
	ExtraIngredients   []string `json:"extra_ingredients"`
}

// WebSearchResponse wraps web search hits with the AI provider used.
type WebSearchResponse struct {
	Results  []WebRecipeResult `json:"results"`
	Provider string            `json:"provider"`
}
