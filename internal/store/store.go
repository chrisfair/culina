package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"culina/internal/models"
	"culina/internal/scale"
)

var (
	ErrNotFound = errors.New("not found")
	reSlugClean = regexp.MustCompile(`[^a-z0-9]+`)
	reSafeImg   = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
)

// Store wraps the local SQLite database and image/export folders.
type Store struct {
	db         *sql.DB
	dataDir    string
	imagesDir  string
	exportsDir string
}

// Open initializes the data directory, SQLite database, and schema.
func Open(dataDir string) (*Store, error) {
	if dataDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		dataDir = filepath.Join(home, "Documents", "Recipes")
	}
	imagesDir := filepath.Join(dataDir, "images")
	exportsDir := filepath.Join(dataDir, "exports")
	for _, dir := range []string{dataDir, imagesDir, exportsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}

	dbPath := filepath.Join(dataDir, "culina.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	for _, pragma := range []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("pragma %q: %w", pragma, err)
		}
	}

	s := &Store{
		db:         db,
		dataDir:    dataDir,
		imagesDir:  imagesDir,
		exportsDir: exportsDir,
	}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error      { return s.db.Close() }
func (s *Store) DataDir() string   { return s.dataDir }
func (s *Store) ImagesDir() string { return s.imagesDir }
func (s *Store) ExportsDir() string {
	return s.exportsDir
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS recipes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	slug TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	image_path TEXT NOT NULL DEFAULT '',
	servings REAL NOT NULL DEFAULT 4,
	servings_unit TEXT NOT NULL DEFAULT 'servings',
	prep_time TEXT NOT NULL DEFAULT '',
	cook_time TEXT NOT NULL DEFAULT '',
	total_time TEXT NOT NULL DEFAULT '',
	source_url TEXT NOT NULL DEFAULT '',
	source_type TEXT NOT NULL DEFAULT 'manual',
	youtube_channel TEXT NOT NULL DEFAULT '',
	rating INTEGER NOT NULL DEFAULT 0,
	favorite INTEGER NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	cook_count INTEGER NOT NULL DEFAULT 0,
	last_cooked_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS recipe_ingredients (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	recipe_id INTEGER NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	section TEXT NOT NULL DEFAULT '',
	raw_text TEXT NOT NULL,
	quantity REAL,
	unit TEXT NOT NULL DEFAULT '',
	item TEXT NOT NULL,
	note TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS recipe_steps (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	recipe_id INTEGER NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	section TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL DEFAULT '',
	instruction TEXT NOT NULL,
	timer_minutes INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS recipe_categories (
	recipe_id INTEGER NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	PRIMARY KEY (recipe_id, name)
);

CREATE TABLE IF NOT EXISTS recipe_tags (
	recipe_id INTEGER NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	PRIMARY KEY (recipe_id, name)
);

CREATE TABLE IF NOT EXISTS meal_plans (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	date TEXT NOT NULL,
	slot TEXT NOT NULL,
	recipe_id INTEGER REFERENCES recipes(id) ON DELETE SET NULL,
	custom_text TEXT NOT NULL DEFAULT '',
	servings REAL NOT NULL DEFAULT 4
);

CREATE TABLE IF NOT EXISTS shopping_lists (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS shopping_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	list_id INTEGER NOT NULL REFERENCES shopping_lists(id) ON DELETE CASCADE,
	item TEXT NOT NULL,
	quantity REAL,
	unit TEXT NOT NULL DEFAULT '',
	aisle TEXT NOT NULL DEFAULT 'Other',
	checked INTEGER NOT NULL DEFAULT 0,
	source_recipe_id INTEGER REFERENCES recipes(id) ON DELETE SET NULL,
	notes TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.Exec(`INSERT OR IGNORE INTO shopping_lists (name, created_at) VALUES ('Groceries', ?)`, now); err != nil {
		return err
	}
	return nil
}

func slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = reSlugClean.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "recipe"
	}
	return s
}

func (s *Store) uniqueSlug(tx *sql.Tx, name string, excludeID int64) (string, error) {
	base := slugify(name)
	cand := base
	for i := 2; i < 1000; i++ {
		var existing int64
		err := tx.QueryRow(`SELECT id FROM recipes WHERE slug = ?`, cand).Scan(&existing)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && existing == excludeID) {
			return cand, nil
		}
		if err != nil {
			return "", err
		}
		cand = fmt.Sprintf("%s-%d", base, i)
	}
	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	return base + "-" + hex.EncodeToString(buf), nil
}

func normalizeStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		k := strings.ToLower(v)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, v)
	}
	return out
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func ensureRecipeDefaults(r *models.Recipe) {
	r.Name = strings.TrimSpace(r.Name)
	if r.Servings <= 0 {
		r.Servings = 4
	}
	if r.ServingsUnit == "" {
		r.ServingsUnit = "servings"
	}
	if r.SourceType != "web" && r.SourceType != "youtube" {
		r.SourceType = "manual"
	}
	if r.Rating < 0 {
		r.Rating = 0
	}
	if r.Rating > 5 {
		r.Rating = 5
	}
	r.Categories = normalizeStrings(r.Categories)
	r.Tags = normalizeStrings(r.Tags)
	if r.Categories == nil {
		r.Categories = []string{}
	}
	if r.Tags == nil {
		r.Tags = []string{}
	}
	if r.Ingredients == nil {
		r.Ingredients = []models.Ingredient{}
	}
	if r.Steps == nil {
		r.Steps = []models.Step{}
	}
}

func replaceChildrenTx(tx *sql.Tx, recipeID int64, r models.Recipe) error {
	for _, tbl := range []string{"recipe_ingredients", "recipe_steps", "recipe_categories", "recipe_tags"} {
		if _, err := tx.Exec(`DELETE FROM `+tbl+` WHERE recipe_id = ?`, recipeID); err != nil {
			return err
		}
	}
	for i, ing := range r.Ingredients {
		raw := strings.TrimSpace(ing.RawText)
		item := strings.TrimSpace(ing.Item)
		if raw == "" && item == "" {
			continue
		}
		if item == "" {
			parsed := scale.ParseIngredient(raw)
			item = parsed.Item
			if ing.Quantity == nil {
				ing.Quantity = parsed.Quantity
			}
			if ing.Unit == "" {
				ing.Unit = parsed.Unit
			}
			if ing.Note == "" {
				ing.Note = parsed.Note
			}
		}
		if raw == "" {
			var parts []string
			if ing.Quantity != nil && *ing.Quantity > 0 {
				parts = append(parts, scale.FormatQuantity(*ing.Quantity))
			}
			if ing.Unit != "" {
				parts = append(parts, ing.Unit)
			}
			parts = append(parts, item)
			raw = strings.Join(parts, " ")
		}
		var qty any
		if ing.Quantity != nil && *ing.Quantity > 0 {
			qty = *ing.Quantity
		}
		if _, err := tx.Exec(
			`INSERT INTO recipe_ingredients (recipe_id, position, section, raw_text, quantity, unit, item, note) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			recipeID, i, strings.TrimSpace(ing.Section), raw, qty, scale.NormalizeUnit(ing.Unit), item, strings.TrimSpace(ing.Note),
		); err != nil {
			return err
		}
	}
	for i, st := range r.Steps {
		instr := strings.TrimSpace(st.Instruction)
		if instr == "" {
			continue
		}
		timer := st.TimerMinutes
		if timer <= 0 {
			timer = scale.DetectTimerMinutes(instr)
		}
		if _, err := tx.Exec(
			`INSERT INTO recipe_steps (recipe_id, position, section, title, instruction, timer_minutes) VALUES (?, ?, ?, ?, ?, ?)`,
			recipeID, i, strings.TrimSpace(st.Section), strings.TrimSpace(st.Title), instr, timer,
		); err != nil {
			return err
		}
	}
	for _, cat := range r.Categories {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO recipe_categories (recipe_id, name) VALUES (?, ?)`, recipeID, cat); err != nil {
			return err
		}
	}
	for _, tag := range r.Tags {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO recipe_tags (recipe_id, name) VALUES (?, ?)`, recipeID, tag); err != nil {
			return err
		}
	}
	return nil
}

// CreateRecipe inserts a new recipe and its related rows transactionally.
func (s *Store) CreateRecipe(r models.Recipe) (models.Recipe, error) {
	ensureRecipeDefaults(&r)
	if r.Name == "" {
		return models.Recipe{}, errors.New("recipe name is required")
	}
	now := time.Now().UTC().Format(time.RFC3339)

	tx, err := s.db.Begin()
	if err != nil {
		return models.Recipe{}, err
	}
	defer func() { _ = tx.Rollback() }()

	slug, err := s.uniqueSlug(tx, r.Name, 0)
	if err != nil {
		return models.Recipe{}, err
	}
	res, err := tx.Exec(
		`INSERT INTO recipes (slug, name, description, image_path, servings, servings_unit, prep_time, cook_time, total_time, source_url, source_type, youtube_channel, rating, favorite, notes, cook_count, last_cooked_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		slug, r.Name, r.Description, r.ImagePath, r.Servings, r.ServingsUnit,
		r.PrepTime, r.CookTime, r.TotalTime, r.SourceURL, r.SourceType, r.YoutubeChannel,
		r.Rating, boolToInt(r.Favorite), r.Notes, r.CookCount, r.LastCookedAt, now, now,
	)
	if err != nil {
		return models.Recipe{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.Recipe{}, err
	}
	if err := replaceChildrenTx(tx, id, r); err != nil {
		return models.Recipe{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.Recipe{}, err
	}
	return s.GetRecipe(id)
}

// UpdateRecipe updates an existing recipe and replaces its ingredients, steps, categories, and tags.
func (s *Store) UpdateRecipe(id int64, r models.Recipe) (models.Recipe, error) {
	ensureRecipeDefaults(&r)
	if r.Name == "" {
		return models.Recipe{}, errors.New("recipe name is required")
	}
	now := time.Now().UTC().Format(time.RFC3339)

	tx, err := s.db.Begin()
	if err != nil {
		return models.Recipe{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var existingSlug string
	if err := tx.QueryRow(`SELECT slug FROM recipes WHERE id = ?`, id).Scan(&existingSlug); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Recipe{}, ErrNotFound
		}
		return models.Recipe{}, err
	}
	slug, err := s.uniqueSlug(tx, r.Name, id)
	if err != nil {
		return models.Recipe{}, err
	}
	if _, err := tx.Exec(
		`UPDATE recipes SET slug=?, name=?, description=?, image_path=?, servings=?, servings_unit=?, prep_time=?, cook_time=?, total_time=?, source_url=?, source_type=?, youtube_channel=?, rating=?, favorite=?, notes=?, updated_at=? WHERE id=?`,
		slug, r.Name, r.Description, r.ImagePath, r.Servings, r.ServingsUnit,
		r.PrepTime, r.CookTime, r.TotalTime, r.SourceURL, r.SourceType, r.YoutubeChannel,
		r.Rating, boolToInt(r.Favorite), r.Notes, now, id,
	); err != nil {
		return models.Recipe{}, err
	}
	if err := replaceChildrenTx(tx, id, r); err != nil {
		return models.Recipe{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.Recipe{}, err
	}
	return s.GetRecipe(id)
}

// DeleteRecipe removes a recipe by ID.
func (s *Store) DeleteRecipe(id int64) error {
	res, err := s.db.Exec(`DELETE FROM recipes WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetRecipeImage updates only the image path of a recipe.
func (s *Store) SetRecipeImage(id int64, imagePath string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`UPDATE recipes SET image_path = ?, updated_at = ? WHERE id = ?`, imagePath, now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkCooked increments cook_count and records the timestamp.
func (s *Store) MarkCooked(id int64) (models.Recipe, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`UPDATE recipes SET cook_count = cook_count + 1, last_cooked_at = ?, updated_at = ? WHERE id = ?`, now, now, id)
	if err != nil {
		return models.Recipe{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.Recipe{}, ErrNotFound
	}
	return s.GetRecipe(id)
}

func (s *Store) loadRecipeChildren(r *models.Recipe) error {
	r.Categories = []string{}
	r.Tags = []string{}
	r.Ingredients = []models.Ingredient{}
	r.Steps = []models.Step{}

	rows, err := s.db.Query(`SELECT id, position, section, raw_text, quantity, unit, item, note FROM recipe_ingredients WHERE recipe_id = ? ORDER BY position, id`, r.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ing models.Ingredient
		var qty sql.NullFloat64
		if err := rows.Scan(&ing.ID, &ing.Position, &ing.Section, &ing.RawText, &qty, &ing.Unit, &ing.Item, &ing.Note); err != nil {
			_ = rows.Close()
			return err
		}
		ing.RecipeID = r.ID
		if qty.Valid {
			v := qty.Float64
			ing.Quantity = &v
		}
		r.Ingredients = append(r.Ingredients, ing)
	}
	_ = rows.Close()

	rows, err = s.db.Query(`SELECT id, position, section, title, instruction, timer_minutes FROM recipe_steps WHERE recipe_id = ? ORDER BY position, id`, r.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var st models.Step
		if err := rows.Scan(&st.ID, &st.Position, &st.Section, &st.Title, &st.Instruction, &st.TimerMinutes); err != nil {
			_ = rows.Close()
			return err
		}
		st.RecipeID = r.ID
		r.Steps = append(r.Steps, st)
	}
	_ = rows.Close()

	rows, err = s.db.Query(`SELECT name FROM recipe_categories WHERE recipe_id = ? ORDER BY name`, r.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return err
		}
		r.Categories = append(r.Categories, name)
	}
	_ = rows.Close()

	rows, err = s.db.Query(`SELECT name FROM recipe_tags WHERE recipe_id = ? ORDER BY name`, r.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return err
		}
		r.Tags = append(r.Tags, name)
	}
	_ = rows.Close()
	return nil
}

// GetRecipe fetches a full recipe record by ID.
func (s *Store) GetRecipe(id int64) (models.Recipe, error) {
	var r models.Recipe
	var fav int
	err := s.db.QueryRow(
		`SELECT id, slug, name, description, image_path, servings, servings_unit, prep_time, cook_time, total_time, source_url, source_type, youtube_channel, rating, favorite, notes, cook_count, last_cooked_at, created_at, updated_at FROM recipes WHERE id = ?`,
		id,
	).Scan(&r.ID, &r.Slug, &r.Name, &r.Description, &r.ImagePath, &r.Servings, &r.ServingsUnit,
		&r.PrepTime, &r.CookTime, &r.TotalTime, &r.SourceURL, &r.SourceType, &r.YoutubeChannel,
		&r.Rating, &fav, &r.Notes, &r.CookCount, &r.LastCookedAt, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Recipe{}, ErrNotFound
		}
		return models.Recipe{}, err
	}
	r.Favorite = fav != 0
	if err := s.loadRecipeChildren(&r); err != nil {
		return models.Recipe{}, err
	}
	return r, nil
}

// ListRecipes queries recipes with optional search/filter/sort parameters.
func (s *Store) ListRecipes(f models.RecipeFilter) ([]models.Recipe, error) {
	var where []string
	var args []any

	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		where = append(where, `(LOWER(r.name) LIKE ? OR LOWER(r.description) LIKE ? OR LOWER(r.notes) LIKE ? OR EXISTS (SELECT 1 FROM recipe_ingredients ri WHERE ri.recipe_id = r.id AND LOWER(ri.item) LIKE ?) OR EXISTS (SELECT 1 FROM recipe_tags rt WHERE rt.recipe_id = r.id AND LOWER(rt.name) LIKE ?))`)
		args = append(args, like, like, like, like, like)
	}
	if cat := strings.TrimSpace(f.Category); cat != "" {
		where = append(where, `EXISTS (SELECT 1 FROM recipe_categories rc WHERE rc.recipe_id = r.id AND LOWER(rc.name) = ?)`)
		args = append(args, strings.ToLower(cat))
	}
	if tag := strings.TrimSpace(f.Tag); tag != "" {
		where = append(where, `EXISTS (SELECT 1 FROM recipe_tags rt WHERE rt.recipe_id = r.id AND LOWER(rt.name) = ?)`)
		args = append(args, strings.ToLower(tag))
	}
	if st := strings.TrimSpace(f.SourceType); st != "" {
		where = append(where, `r.source_type = ?`)
		args = append(args, st)
	}
	if f.Favorite {
		where = append(where, `r.favorite = 1`)
	}

	query := `SELECT r.id, r.slug, r.name, r.description, r.image_path, r.servings, r.servings_unit, r.prep_time, r.cook_time, r.total_time, r.source_url, r.source_type, r.youtube_channel, r.rating, r.favorite, r.notes, r.cook_count, r.last_cooked_at, r.created_at, r.updated_at FROM recipes r`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	switch f.Sort {
	case "name":
		query += " ORDER BY LOWER(r.name) ASC"
	case "rating":
		query += " ORDER BY r.rating DESC, LOWER(r.name) ASC"
	case "most_cooked":
		query += " ORDER BY r.cook_count DESC, LOWER(r.name) ASC"
	default:
		query += " ORDER BY r.id DESC"
	}

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	var out []models.Recipe
	for rows.Next() {
		var r models.Recipe
		var fav int
		if err := rows.Scan(&r.ID, &r.Slug, &r.Name, &r.Description, &r.ImagePath, &r.Servings, &r.ServingsUnit,
			&r.PrepTime, &r.CookTime, &r.TotalTime, &r.SourceURL, &r.SourceType, &r.YoutubeChannel,
			&r.Rating, &fav, &r.Notes, &r.CookCount, &r.LastCookedAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		r.Favorite = fav != 0
		out = append(out, r)
	}
	_ = rows.Close()

	for i := range out {
		if err := s.loadRecipeChildren(&out[i]); err != nil {
			return nil, err
		}
	}
	if out == nil {
		out = []models.Recipe{}
	}
	return out, nil
}

// RandomRecipe returns a random stored recipe.
func (s *Store) RandomRecipe() (models.Recipe, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM recipes ORDER BY RANDOM() LIMIT 1`).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Recipe{}, ErrNotFound
		}
		return models.Recipe{}, err
	}
	return s.GetRecipe(id)
}

// ListCategories returns all categories with recipe counts.
func (s *Store) ListCategories() ([]models.NamedCount, error) {
	return s.listNamedCounts(`SELECT name, COUNT(*) FROM recipe_categories GROUP BY name ORDER BY LOWER(name) ASC`)
}

// ListTags returns all tags with recipe counts.
func (s *Store) ListTags() ([]models.NamedCount, error) {
	return s.listNamedCounts(`SELECT name, COUNT(*) FROM recipe_tags GROUP BY name ORDER BY LOWER(name) ASC`)
}

func (s *Store) listNamedCounts(query string) ([]models.NamedCount, error) {
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []models.NamedCount
	for rows.Next() {
		var nc models.NamedCount
		if err := rows.Scan(&nc.Name, &nc.Count); err != nil {
			return nil, err
		}
		out = append(out, nc)
	}
	if out == nil {
		out = []models.NamedCount{}
	}
	return out, nil
}

// CountRecipes returns the total number of saved recipes.
func (s *Store) CountRecipes() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM recipes`).Scan(&n)
	return n, err
}

// ListMealPlans fetches entries within [startDate, endDate] inclusive.
func (s *Store) ListMealPlans(startDate, endDate string) ([]models.MealPlanEntry, error) {
	query := `
SELECT mp.id, mp.date, mp.slot, mp.recipe_id, COALESCE(r.name, ''), COALESCE(r.image_path, ''), mp.custom_text, mp.servings
FROM meal_plans mp
LEFT JOIN recipes r ON r.id = mp.recipe_id`
	var args []any
	if startDate != "" && endDate != "" {
		query += ` WHERE mp.date >= ? AND mp.date <= ?`
		args = append(args, startDate, endDate)
	}
	query += ` ORDER BY mp.date ASC, mp.id ASC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []models.MealPlanEntry
	for rows.Next() {
		var e models.MealPlanEntry
		var rid sql.NullInt64
		if err := rows.Scan(&e.ID, &e.Date, &e.Slot, &rid, &e.RecipeName, &e.RecipeImg, &e.CustomText, &e.Servings); err != nil {
			return nil, err
		}
		if rid.Valid {
			v := rid.Int64
			e.RecipeID = &v
		}
		out = append(out, e)
	}
	if out == nil {
		out = []models.MealPlanEntry{}
	}
	return out, nil
}

// AddMealPlan inserts a meal plan entry.
func (s *Store) AddMealPlan(e models.MealPlanEntry) (models.MealPlanEntry, error) {
	if e.Date == "" {
		return models.MealPlanEntry{}, errors.New("date is required")
	}
	if e.Slot == "" {
		e.Slot = "dinner"
	}
	if e.Servings <= 0 {
		e.Servings = 4
	}
	var rid any
	if e.RecipeID != nil && *e.RecipeID > 0 {
		rid = *e.RecipeID
	}
	res, err := s.db.Exec(
		`INSERT INTO meal_plans (date, slot, recipe_id, custom_text, servings) VALUES (?, ?, ?, ?, ?)`,
		e.Date, e.Slot, rid, strings.TrimSpace(e.CustomText), e.Servings,
	)
	if err != nil {
		return models.MealPlanEntry{}, err
	}
	id, _ := res.LastInsertId()
	e.ID = id
	if e.RecipeID != nil && *e.RecipeID > 0 {
		if r, err := s.GetRecipe(*e.RecipeID); err == nil {
			e.RecipeName = r.Name
			e.RecipeImg = r.ImagePath
		}
	}
	return e, nil
}

// DeleteMealPlan removes a meal plan entry by ID.
func (s *Store) DeleteMealPlan(id int64) error {
	res, err := s.db.Exec(`DELETE FROM meal_plans WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListShoppingLists returns all shopping lists with item counts.
func (s *Store) ListShoppingLists() ([]models.ShoppingList, error) {
	rows, err := s.db.Query(`
SELECT sl.id, sl.name, sl.created_at,
  COALESCE(SUM(CASE WHEN si.checked = 0 THEN 1 ELSE 0 END), 0),
  COUNT(si.id)
FROM shopping_lists sl
LEFT JOIN shopping_items si ON si.list_id = sl.id
GROUP BY sl.id
ORDER BY sl.id ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []models.ShoppingList
	for rows.Next() {
		var l models.ShoppingList
		if err := rows.Scan(&l.ID, &l.Name, &l.CreatedAt, &l.UncheckedCount, &l.TotalCount); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	if out == nil {
		out = []models.ShoppingList{}
	}
	return out, nil
}

// CreateShoppingList adds a named list (returning existing if duplicate name).
func (s *Store) CreateShoppingList(name string) (models.ShoppingList, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return models.ShoppingList{}, errors.New("list name is required")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`INSERT OR IGNORE INTO shopping_lists (name, created_at) VALUES (?, ?)`, name, now)
	if err != nil {
		return models.ShoppingList{}, err
	}
	var l models.ShoppingList
	if n, _ := res.RowsAffected(); n > 0 {
		id, _ := res.LastInsertId()
		l = models.ShoppingList{ID: id, Name: name, CreatedAt: now}
		return l, nil
	}
	err = s.db.QueryRow(`SELECT id, name, created_at FROM shopping_lists WHERE name = ?`, name).Scan(&l.ID, &l.Name, &l.CreatedAt)
	return l, err
}

// DefaultShoppingListID returns the first list ID (creating "Groceries" if needed).
func (s *Store) DefaultShoppingListID() (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM shopping_lists ORDER BY id ASC LIMIT 1`).Scan(&id)
	if err == nil {
		return id, nil
	}
	l, err := s.CreateShoppingList("Groceries")
	if err != nil {
		return 0, err
	}
	return l.ID, nil
}

// TotalUncheckedShoppingItems counts unchecked rows across all lists.
func (s *Store) TotalUncheckedShoppingItems() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM shopping_items WHERE checked = 0`).Scan(&n)
	return n, err
}

// ListShoppingItems lists items for a given shopping list sorted by aisle and check state.
func (s *Store) ListShoppingItems(listID int64) ([]models.ShoppingItem, error) {
	rows, err := s.db.Query(
		`SELECT id, list_id, item, quantity, unit, aisle, checked, source_recipe_id, notes FROM shopping_items WHERE list_id = ? ORDER BY checked ASC, aisle ASC, LOWER(item) ASC`,
		listID,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []models.ShoppingItem
	for rows.Next() {
		var it models.ShoppingItem
		var qty sql.NullFloat64
		var src sql.NullInt64
		var checked int
		if err := rows.Scan(&it.ID, &it.ListID, &it.Item, &qty, &it.Unit, &it.Aisle, &checked, &src, &it.Notes); err != nil {
			return nil, err
		}
		if qty.Valid {
			v := qty.Float64
			it.Quantity = &v
		}
		if src.Valid {
			v := src.Int64
			it.SourceRecipeID = &v
		}
		it.Checked = checked != 0
		out = append(out, it)
	}
	if out == nil {
		out = []models.ShoppingItem{}
	}
	return out, nil
}

// AddOrMergeShoppingItem inserts an item or merges its quantity with a matching unchecked item.
func (s *Store) AddOrMergeShoppingItem(it models.ShoppingItem) (models.ShoppingItem, error) {
	if it.ListID <= 0 {
		id, err := s.DefaultShoppingListID()
		if err != nil {
			return models.ShoppingItem{}, err
		}
		it.ListID = id
	}
	it.Item = strings.TrimSpace(it.Item)
	if it.Item == "" {
		return models.ShoppingItem{}, errors.New("item name is required")
	}
	it.Unit = scale.NormalizeUnit(it.Unit)
	if it.Aisle == "" {
		it.Aisle = scale.ClassifyAisle(it.Item)
	}

	var existingID int64
	var existingQty sql.NullFloat64
	err := s.db.QueryRow(
		`SELECT id, quantity FROM shopping_items WHERE list_id = ? AND checked = 0 AND LOWER(item) = ? AND LOWER(unit) = ? LIMIT 1`,
		it.ListID, strings.ToLower(it.Item), strings.ToLower(it.Unit),
	).Scan(&existingID, &existingQty)
	if err == nil {
		var newQty any
		if existingQty.Valid && it.Quantity != nil {
			q := existingQty.Float64 + *it.Quantity
			newQty = q
			it.Quantity = &q
		} else if existingQty.Valid {
			q := existingQty.Float64
			newQty = q
			it.Quantity = &q
		} else if it.Quantity != nil {
			q := *it.Quantity
			newQty = q
		}
		if _, err := s.db.Exec(`UPDATE shopping_items SET quantity = ? WHERE id = ?`, newQty, existingID); err != nil {
			return models.ShoppingItem{}, err
		}
		it.ID = existingID
		return it, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return models.ShoppingItem{}, err
	}

	var qty any
	if it.Quantity != nil && *it.Quantity > 0 {
		qty = *it.Quantity
	}
	var src any
	if it.SourceRecipeID != nil && *it.SourceRecipeID > 0 {
		src = *it.SourceRecipeID
	}
	res, err := s.db.Exec(
		`INSERT INTO shopping_items (list_id, item, quantity, unit, aisle, checked, source_recipe_id, notes) VALUES (?, ?, ?, ?, ?, 0, ?, ?)`,
		it.ListID, it.Item, qty, it.Unit, it.Aisle, src, strings.TrimSpace(it.Notes),
	)
	if err != nil {
		return models.ShoppingItem{}, err
	}
	id, _ := res.LastInsertId()
	it.ID = id
	return it, nil
}

// AddRecipeIngredientsToList scales a recipe's ingredients and merges them into a shopping list.
func (s *Store) AddRecipeIngredientsToList(listID, recipeID int64, servings float64) (int, error) {
	r, err := s.GetRecipe(recipeID)
	if err != nil {
		return 0, err
	}
	factor := 1.0
	if servings > 0 && r.Servings > 0 {
		factor = servings / r.Servings
	}
	added := 0
	for _, ing := range r.Ingredients {
		name := strings.TrimSpace(ing.Item)
		if name == "" {
			name = strings.TrimSpace(ing.RawText)
		}
		if name == "" {
			continue
		}
		var qty *float64
		if ing.Quantity != nil && *ing.Quantity > 0 {
			q := *ing.Quantity * factor
			qty = &q
		}
		srcID := r.ID
		_, err := s.AddOrMergeShoppingItem(models.ShoppingItem{
			ListID:         listID,
			Item:           name,
			Quantity:       qty,
			Unit:           ing.Unit,
			Aisle:          scale.ClassifyAisle(name),
			SourceRecipeID: &srcID,
			Notes:          ing.Note,
		})
		if err != nil {
			return added, err
		}
		added++
	}
	return added, nil
}

// UpdateShoppingItem updates checked state, quantity, item text, or aisle.
func (s *Store) UpdateShoppingItem(id int64, checked *bool, item *string, aisle *string) error {
	var curChecked int
	var curItem, curAisle string
	if err := s.db.QueryRow(`SELECT checked, item, aisle FROM shopping_items WHERE id = ?`, id).Scan(&curChecked, &curItem, &curAisle); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if checked != nil {
		curChecked = boolToInt(*checked)
	}
	if item != nil && strings.TrimSpace(*item) != "" {
		curItem = strings.TrimSpace(*item)
	}
	if aisle != nil && strings.TrimSpace(*aisle) != "" {
		curAisle = strings.TrimSpace(*aisle)
	}
	_, err := s.db.Exec(`UPDATE shopping_items SET checked=?, item=?, aisle=? WHERE id=?`, curChecked, curItem, curAisle, id)
	return err
}

// DeleteShoppingItem removes one item.
func (s *Store) DeleteShoppingItem(id int64) error {
	res, err := s.db.Exec(`DELETE FROM shopping_items WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ClearCheckedShoppingItems deletes all checked items from a list.
func (s *Store) ClearCheckedShoppingItems(listID int64) error {
	_, err := s.db.Exec(`DELETE FROM shopping_items WHERE list_id = ? AND checked = 1`, listID)
	return err
}

// DefaultSettings returns default app preferences.
func DefaultSettings() models.AppSettings {
	return models.AppSettings{
		AIProvider:        "agy",
		AgyPath:           "",
		AgyModel:          "",
		GeminiAPIKey:      "",
		GeminiModel:       "gemini-2.5-flash",
		GeminiDirectVideo: true,
		Theme:             "auto",
		TextScale:         100,
		LANEnabled:        false,
		LANPort:           8765,
	}
}

// GetSettings loads preferences from SQLite with defaults filled in.
func (s *Store) GetSettings() (models.AppSettings, error) {
	cfg := DefaultSettings()
	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return cfg, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return cfg, err
		}
		switch k {
		case "ai_provider":
			if v == "agy" || v == "gemini_api" {
				cfg.AIProvider = v
			}
		case "agy_path":
			cfg.AgyPath = v
		case "agy_model":
			cfg.AgyModel = v
		case "gemini_api_key":
			cfg.GeminiAPIKey = v
		case "gemini_model":
			if v != "" {
				cfg.GeminiModel = v
			}
		case "gemini_direct_video":
			cfg.GeminiDirectVideo = v == "true" || v == "1"
		case "theme":
			if v == "auto" || v == "dark" || v == "light" {
				cfg.Theme = v
			}
		case "text_scale":
			if n, err := strconv.Atoi(v); err == nil && n >= 85 && n <= 200 {
				cfg.TextScale = n
			}
		case "lan_enabled":
			cfg.LANEnabled = v == "true" || v == "1"
		case "lan_port":
			if n, err := strconv.Atoi(v); err == nil && n >= 1024 && n <= 65535 {
				cfg.LANPort = n
			}
		}
	}
	return cfg, nil
}

// SaveSettings writes preferences into the SQLite settings table.
func (s *Store) SaveSettings(cfg models.AppSettings) error {
	if cfg.AIProvider != "gemini_api" {
		cfg.AIProvider = "agy"
	}
	if cfg.GeminiModel == "" {
		cfg.GeminiModel = "gemini-2.5-flash"
	}
	if cfg.Theme != "dark" && cfg.Theme != "light" {
		cfg.Theme = "auto"
	}
	if cfg.TextScale < 85 || cfg.TextScale > 200 {
		cfg.TextScale = 100
	}
	if cfg.LANPort < 1024 || cfg.LANPort > 65535 {
		cfg.LANPort = 8765
	}
	pairs := map[string]string{
		"ai_provider":         cfg.AIProvider,
		"agy_path":            strings.TrimSpace(cfg.AgyPath),
		"agy_model":           strings.TrimSpace(cfg.AgyModel),
		"gemini_api_key":      strings.TrimSpace(cfg.GeminiAPIKey),
		"gemini_model":        strings.TrimSpace(cfg.GeminiModel),
		"gemini_direct_video": strconv.FormatBool(cfg.GeminiDirectVideo),
		"theme":               cfg.Theme,
		"text_scale":          strconv.Itoa(cfg.TextScale),
		"lan_enabled":         strconv.FormatBool(cfg.LANEnabled),
		"lan_port":            strconv.Itoa(cfg.LANPort),
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	keys := make([]string, 0, len(pairs))
	for k := range pairs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, pairs[k]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveImageFromBytes stores an image inside imagesDir and returns the safe filename.
func (s *Store) SaveImageFromBytes(slug, contentType string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", errors.New("empty image")
	}
	ext := ".jpg"
	ct := strings.ToLower(strings.Split(contentType, ";")[0])
	switch ct {
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	case "image/gif":
		ext = ".gif"
	case "image/jpeg", "image/jpg":
		ext = ".jpg"
	}
	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	name := fmt.Sprintf("%s-%s%s", slugify(slug), hex.EncodeToString(buf), ext)
	if err := os.WriteFile(filepath.Join(s.imagesDir, name), data, 0o644); err != nil {
		return "", err
	}
	return name, nil
}

// SafeImagePath validates a requested image filename against traversal.
func (s *Store) SafeImagePath(name string) (string, bool) {
	if name == "" || !reSafeImg.MatchString(name) || strings.Contains(name, "..") {
		return "", false
	}
	p := filepath.Join(s.imagesDir, filepath.Base(name))
	if _, err := os.Stat(p); err != nil {
		return "", false
	}
	return p, true
}

// ExportBackup dumps all recipes, meal plans, shopping lists, and settings to JSON.
func (s *Store) ExportBackup() (models.BackupBundle, error) {
	recipes, err := s.ListRecipes(models.RecipeFilter{Sort: "name"})
	if err != nil {
		return models.BackupBundle{}, err
	}
	plans, err := s.ListMealPlans("", "")
	if err != nil {
		return models.BackupBundle{}, err
	}
	lists, err := s.ListShoppingLists()
	if err != nil {
		return models.BackupBundle{}, err
	}
	var allItems []models.ShoppingItem
	for _, l := range lists {
		items, err := s.ListShoppingItems(l.ID)
		if err != nil {
			return models.BackupBundle{}, err
		}
		allItems = append(allItems, items...)
	}
	settings, err := s.GetSettings()
	if err != nil {
		return models.BackupBundle{}, err
	}
	return models.BackupBundle{
		Version:       1,
		ExportedAt:    time.Now().UTC().Format(time.RFC3339),
		Recipes:       recipes,
		MealPlans:     plans,
		ShoppingLists: lists,
		ShoppingItems: allItems,
		Settings:      settings,
	}, nil
}

// ImportBackup adds recipes from a JSON backup bundle (skipping exact slug duplicates).
func (s *Store) ImportBackup(b models.BackupBundle) (int, error) {
	imported := 0
	for _, r := range b.Recipes {
		if strings.TrimSpace(r.Name) == "" {
			continue
		}
		if _, err := s.CreateRecipe(r); err != nil {
			return imported, err
		}
		imported++
	}
	return imported, nil
}

func normalizeIngTerm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 3 && strings.HasSuffix(s, "s") && !strings.HasSuffix(s, "ss") {
		s = s[:len(s)-1]
	}
	return s
}

func ingredientMatchesTerm(ing models.Ingredient, rawTerm, normTerm string) bool {
	item := strings.ToLower(ing.Item)
	raw := strings.ToLower(ing.RawText)
	if strings.Contains(item, rawTerm) || strings.Contains(raw, rawTerm) {
		return true
	}
	return normTerm != rawTerm && (strings.Contains(item, normTerm) || strings.Contains(raw, normTerm))
}

// FindRecipesByIngredients ranks saved recipes by how many on-hand ingredients they use.
func (s *Store) FindRecipesByIngredients(ingredients []string, exclude []string) ([]models.LocalIngredientMatch, error) {
	type termPair struct {
		display string
		raw     string
		norm    string
	}
	seen := map[string]bool{}
	var terms []termPair
	for _, raw := range ingredients {
		d := strings.TrimSpace(raw)
		if d == "" {
			continue
		}
		l := strings.ToLower(d)
		n := normalizeIngTerm(l)
		if seen[n] {
			continue
		}
		seen[n] = true
		terms = append(terms, termPair{display: d, raw: l, norm: n})
	}
	if len(terms) == 0 {
		return []models.LocalIngredientMatch{}, nil
	}

	var exTerms []termPair
	for _, raw := range exclude {
		d := strings.TrimSpace(raw)
		if d == "" {
			continue
		}
		l := strings.ToLower(d)
		exTerms = append(exTerms, termPair{display: d, raw: l, norm: normalizeIngTerm(l)})
	}

	recipes, err := s.ListRecipes(models.RecipeFilter{})
	if err != nil {
		return nil, err
	}

	var matches []models.LocalIngredientMatch
	for _, r := range recipes {
		excluded := false
		for _, ex := range exTerms {
			for _, ing := range r.Ingredients {
				if ingredientMatchesTerm(ing, ex.raw, ex.norm) {
					excluded = true
					break
				}
			}
			if excluded {
				break
			}
		}
		if excluded {
			continue
		}

		var matched []string
		matchedIngIdx := map[int]bool{}
		for _, tp := range terms {
			hit := false
			for idx, ing := range r.Ingredients {
				if ingredientMatchesTerm(ing, tp.raw, tp.norm) {
					hit = true
					matchedIngIdx[idx] = true
				}
			}
			if hit {
				matched = append(matched, tp.display)
			}
		}
		if len(matched) == 0 {
			continue
		}

		var missing []string
		for idx, ing := range r.Ingredients {
			if matchedIngIdx[idx] {
				continue
			}
			label := strings.TrimSpace(ing.Item)
			if label == "" {
				label = strings.TrimSpace(ing.RawText)
			}
			if label != "" {
				missing = append(missing, label)
			}
		}
		if missing == nil {
			missing = []string{}
		}

		matches = append(matches, models.LocalIngredientMatch{
			Recipe:           r,
			Matched:          matched,
			Missing:          missing,
			MatchCount:       len(matched),
			TotalIngredients: len(r.Ingredients),
			Score:            float64(len(matched)) / float64(len(terms)),
		})
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].MatchCount != matches[j].MatchCount {
			return matches[i].MatchCount > matches[j].MatchCount
		}
		if len(matches[i].Missing) != len(matches[j].Missing) {
			return len(matches[i].Missing) < len(matches[j].Missing)
		}
		return strings.ToLower(matches[i].Recipe.Name) < strings.ToLower(matches[j].Recipe.Name)
	})
	if matches == nil {
		matches = []models.LocalIngredientMatch{}
	}
	return matches, nil
}
