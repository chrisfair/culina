package api

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"

	"culina/internal/ai"
	"culina/internal/exporter"
	"culina/internal/importer"
	"culina/internal/lanshare"
	"culina/internal/models"
	"culina/internal/scale"
	"culina/internal/store"
)

// Server wires all REST endpoints, local image serving, optional LAN sharing, and embedded SPA assets.
type Server struct {
	store      *store.Store
	frontendFS fs.FS
	handler    http.Handler
	lan        *lanshare.Manager
}

func NewServer(st *store.Store, frontendFS fs.FS) *Server {
	s := &Server{
		store:      st,
		frontendFS: frontendFS,
	}
	s.handler = s.buildHandler()
	s.lan = lanshare.New(s.handler)
	return s
}

// StartLANIfEnabled starts the LAN listener when enabled in SQLite settings.
func (s *Server) StartLANIfEnabled() {
	cfg, err := s.store.GetSettings()
	if err != nil || !cfg.LANEnabled {
		return
	}
	st, err := s.lan.Start(cfg.LANPort)
	if err != nil {
		log.Printf("LAN sharing failed to start: %v", err)
		return
	}
	log.Printf("LAN sharing active: %s", strings.Join(st.URLs, ", "))
}

// Close shuts down optional listeners.
func (s *Server) Close() {
	if s.lan != nil {
		_ = s.lan.Stop()
	}
}

func isRemoteLANRequest(r *http.Request) bool {
	if r == nil || r.RemoteAddr == "" {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false
	}
	return !ip.IsLoopback()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	defer func() { _ = r.Body.Close() }()
	return json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(dst)
}

func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) buildHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/meta", s.handleMeta)
	mux.HandleFunc("/api/lan", s.handleLAN)
	mux.HandleFunc("/api/recipes", s.handleRecipes)
	mux.HandleFunc("/api/recipes/random", s.handleRandomRecipe)
	mux.HandleFunc("/api/recipes/", s.handleRecipeByID)
	mux.HandleFunc("/api/import/url", s.handleImportURL)
	mux.HandleFunc("/api/import/text", s.handleImportText)
	mux.HandleFunc("/api/search/local-ingredients", s.handleSearchLocalIngredients)
	mux.HandleFunc("/api/search/web-ingredients", s.handleSearchWebIngredients)
	mux.HandleFunc("/api/meal-plans", s.handleMealPlans)
	mux.HandleFunc("/api/meal-plans/to-shopping-list", s.handleMealPlansToShopping)
	mux.HandleFunc("/api/meal-plans/", s.handleMealPlanByID)
	mux.HandleFunc("/api/shopping-lists", s.handleShoppingLists)
	mux.HandleFunc("/api/shopping-lists/", s.handleShoppingListByID)
	mux.HandleFunc("/api/shopping-items/", s.handleShoppingItemByID)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/backup", s.handleBackupExport)
	mux.HandleFunc("/api/backup/restore", s.handleBackupRestore)
	mux.HandleFunc("/api/export-all", s.handleExportAll)
	mux.HandleFunc("/images/", s.handleImage)
	mux.HandleFunc("/wails/runtime.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		_, _ = w.Write([]byte("export {};\n"))
	})

	if s.frontendFS != nil {
		fileServer := http.FileServer(http.FS(s.frontendFS))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			path := strings.TrimPrefix(r.URL.Path, "/")
			if path != "" {
				if f, err := s.frontendFS.Open(path); err == nil {
					_ = f.Close()
					fileServer.ServeHTTP(w, r)
					return
				}
			}
			indexBytes, err := fs.ReadFile(s.frontendFS, "index.html")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(indexBytes)
		})
	}
	return mux
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg, _ := s.store.GetSettings()
	cats, _ := s.store.ListCategories()
	tags, _ := s.store.ListTags()
	count, _ := s.store.CountRecipes()
	unchecked, _ := s.store.TotalUncheckedShoppingItems()
	writeJSON(w, http.StatusOK, models.MetaResponse{
		DataDir:        s.store.DataDir(),
		ExportsDir:     s.store.ExportsDir(),
		RecipeCount:    count,
		UncheckedItems: unchecked,
		Categories:     cats,
		Tags:           tags,
		Tools:          ai.CheckTools(cfg),
		LAN:            s.lan.Status(),
	})
}

func (s *Server) handleLAN(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.lan.Status())
	case http.MethodPost:
		var req struct {
			Enabled bool `json:"enabled"`
			Port    int  `json:"port"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		cfg, err := s.store.GetSettings()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		port := req.Port
		if port == 0 {
			port = cfg.LANPort
		}
		var status models.LANStatus
		if req.Enabled {
			status, err = s.lan.Start(port)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			cfg.LANEnabled = true
			cfg.LANPort = status.Port
		} else {
			_ = s.lan.Stop()
			status = s.lan.Status()
			cfg.LANEnabled = false
			if port >= 1024 && port <= 65535 {
				cfg.LANPort = port
			}
		}
		if err := s.store.SaveSettings(cfg); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, status)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleRecipes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		list, err := s.store.ListRecipes(models.RecipeFilter{
			Query:      q.Get("q"),
			Category:   q.Get("category"),
			Tag:        q.Get("tag"),
			SourceType: q.Get("source_type"),
			Favorite:   q.Get("favorite") == "1" || q.Get("favorite") == "true",
			Sort:       q.Get("sort"),
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var rec models.Recipe
		if err := decodeJSON(r, &rec); err != nil {
			writeError(w, http.StatusBadRequest, "invalid recipe payload")
			return
		}
		created, err := s.store.CreateRecipe(rec)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleRandomRecipe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	rec, err := s.store.RandomRecipe()
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no recipes saved yet")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleRecipeByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/recipes/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusBadRequest, "missing recipe id")
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid recipe id")
		return
	}

	if len(parts) == 2 {
		switch parts[1] {
		case "cook":
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			rec, err := s.store.MarkCooked(id)
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "recipe not found")
				return
			}
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, rec)
			return
		case "image":
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			rec, err := s.store.GetRecipe(id)
			if err != nil {
				writeError(w, http.StatusNotFound, "recipe not found")
				return
			}
			if err := r.ParseMultipartForm(10 << 20); err != nil {
				writeError(w, http.StatusBadRequest, "invalid multipart upload")
				return
			}
			file, header, err := r.FormFile("image")
			if err != nil {
				writeError(w, http.StatusBadRequest, "missing image file")
				return
			}
			defer func() { _ = file.Close() }()
			data, err := io.ReadAll(io.LimitReader(file, 10<<20))
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			ct := header.Header.Get("Content-Type")
			if ct == "" {
				ct = http.DetectContentType(data)
			}
			filename, err := s.store.SaveImageFromBytes(rec.Slug, ct, data)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if err := s.store.SetRecipeImage(id, filename); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"image_path": filename})
			return
		case "export":
			rec, err := s.store.GetRecipe(id)
			if err != nil {
				writeError(w, http.StatusNotFound, "recipe not found")
				return
			}
			format := strings.ToLower(r.URL.Query().Get("format"))
			var content, ext, ct string
			if format == "cook" || format == "cooklang" {
				content = exporter.ToCooklang(rec)
				ext = ".cook"
				ct = "text/plain; charset=utf-8"
			} else {
				content = exporter.ToMarkdown(rec)
				ext = ".md"
				ct = "text/markdown; charset=utf-8"
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Content-Disposition", `attachment; filename="`+exporter.SafeSlug(rec.Name)+ext+`"`)
			_, _ = w.Write([]byte(content))
			return
		default:
			writeError(w, http.StatusNotFound, "unknown endpoint")
			return
		}
	}

	switch r.Method {
	case http.MethodGet:
		rec, err := s.store.GetRecipe(id)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "recipe not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rec)
	case http.MethodPut:
		var rec models.Recipe
		if err := decodeJSON(r, &rec); err != nil {
			writeError(w, http.StatusBadRequest, "invalid recipe payload")
			return
		}
		updated, err := s.store.UpdateRecipe(id, rec)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "recipe not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := s.store.DeleteRecipe(id); errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "recipe not found")
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleImportURL(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		URL  string `json:"url"`
		Save bool   `json:"save"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	cfg, _ := s.store.GetSettings()
	res, err := importer.ImportURL(r.Context(), s.store, cfg, req.URL)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if req.Save {
		saved, err := s.store.CreateRecipe(res.Recipe)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		res.Recipe = saved
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleImportText(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	cfg, _ := s.store.GetSettings()
	rec, provider, err := ai.ExtractFromText(r.Context(), cfg, "Pasted recipe text", req.Text)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	rec.SourceType = "manual"
	writeJSON(w, http.StatusOK, models.ImportResult{
		Recipe:   rec,
		Provider: provider,
	})
}

func (s *Server) handleSearchLocalIngredients(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req models.IngredientSearchRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	var excludes []string
	for _, part := range strings.Split(req.Exclude, ",") {
		if t := strings.TrimSpace(part); t != "" {
			excludes = append(excludes, t)
		}
	}
	matches, err := s.store.FindRecipesByIngredients(req.Ingredients, excludes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, matches)
}

func (s *Server) handleSearchWebIngredients(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req models.IngredientSearchRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	cfg, _ := s.store.GetSettings()
	res, err := ai.SearchWebByIngredients(r.Context(), cfg, req)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMealPlans(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		list, err := s.store.ListMealPlans(q.Get("start"), q.Get("end"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var entry models.MealPlanEntry
		if err := decodeJSON(r, &entry); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		created, err := s.store.AddMealPlan(entry)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleMealPlanByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	idStr := strings.TrimPrefix(r.URL.Path, "/api/meal-plans/")
	id, err := strconv.ParseInt(strings.Trim(idStr, "/"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.store.DeleteMealPlan(id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "meal plan entry not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMealPlansToShopping(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Start  string `json:"start"`
		End    string `json:"end"`
		ListID int64  `json:"list_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	listID := req.ListID
	if listID <= 0 {
		var err error
		listID, err = s.store.DefaultShoppingListID()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	plans, err := s.store.ListMealPlans(req.Start, req.End)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	totalAdded := 0
	for _, p := range plans {
		if p.RecipeID == nil || *p.RecipeID <= 0 {
			continue
		}
		n, err := s.store.AddRecipeIngredientsToList(listID, *p.RecipeID, p.Servings)
		if err == nil {
			totalAdded += n
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"added": totalAdded})
}

func (s *Server) handleShoppingLists(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		lists, err := s.store.ListShoppingLists()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, lists)
	case http.MethodPost:
		var req struct {
			Name string `json:"name"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		l, err := s.store.CreateShoppingList(req.Name)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, l)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleShoppingListByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/shopping-lists/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) < 2 {
		writeError(w, http.StatusBadRequest, "missing list action")
		return
	}
	listID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid list id")
		return
	}
	switch parts[1] {
	case "items":
		if r.Method == http.MethodGet {
			items, err := s.store.ListShoppingItems(listID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, items)
			return
		}
		if r.Method == http.MethodPost {
			var req struct {
				RawText string   `json:"raw_text"`
				Item    string   `json:"item"`
				Qty     *float64 `json:"quantity"`
				Unit    string   `json:"unit"`
				Aisle   string   `json:"aisle"`
			}
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON")
				return
			}
			it := models.ShoppingItem{ListID: listID, Item: req.Item, Quantity: req.Qty, Unit: req.Unit, Aisle: req.Aisle}
			if strings.TrimSpace(req.RawText) != "" && strings.TrimSpace(req.Item) == "" {
				parsed := scale.ParseIngredient(req.RawText)
				it.Item = parsed.Item
				it.Quantity = parsed.Quantity
				it.Unit = parsed.Unit
				it.Notes = parsed.Note
			}
			saved, err := s.store.AddOrMergeShoppingItem(it)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, saved)
			return
		}
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	case "from-recipe":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			RecipeID int64   `json:"recipe_id"`
			Servings float64 `json:"servings"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		added, err := s.store.AddRecipeIngredientsToList(listID, req.RecipeID, req.Servings)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"added": added})
	case "clear-checked":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if err := s.store.ClearCheckedShoppingItems(listID); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeError(w, http.StatusNotFound, "unknown endpoint")
	}
}

func (s *Server) handleShoppingItemByID(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimPrefix(r.URL.Path, "/api/shopping-items/")
	id, err := strconv.ParseInt(strings.Trim(idStr, "/"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid item id")
		return
	}
	switch r.Method {
	case http.MethodPatch:
		var req struct {
			Checked *bool   `json:"checked"`
			Item    *string `json:"item"`
			Aisle   *string `json:"aisle"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if err := s.store.UpdateShoppingItem(id, req.Checked, req.Item, req.Aisle); errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "item not found")
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case http.MethodDelete:
		if err := s.store.DeleteShoppingItem(id); errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "item not found")
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cfg, err := s.store.GetSettings()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if isRemoteLANRequest(r) {
			cfg.GeminiAPIKey = ""
		}
		writeJSON(w, http.StatusOK, cfg)
	case http.MethodPut:
		var cfg models.AppSettings
		if err := decodeJSON(r, &cfg); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if existing, err := s.store.GetSettings(); err == nil && isRemoteLANRequest(r) {
			cfg.AgyPath = existing.AgyPath
			cfg.GeminiAPIKey = existing.GeminiAPIKey
		}
		if err := s.store.SaveSettings(cfg); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		saved, _ := s.store.GetSettings()
		if saved.LANEnabled {
			_, _ = s.lan.Start(saved.LANPort)
		} else {
			_ = s.lan.Stop()
		}
		writeJSON(w, http.StatusOK, saved)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleBackupExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	bundle, err := s.store.ExportBackup()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="culina-backup.json"`)
	_ = json.NewEncoder(w).Encode(bundle)
}

func (s *Server) handleBackupRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var bundle models.BackupBundle
	if err := decodeJSON(r, &bundle); err != nil {
		writeError(w, http.StatusBadRequest, "invalid backup JSON")
		return
	}
	n, err := s.store.ImportBackup(bundle)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"imported": n})
}

func (s *Server) handleExportAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Format string `json:"format"` // "md" | "cook"
	}
	_ = decodeJSON(r, &req)
	recipes, err := s.store.ListRecipes(models.RecipeFilter{Sort: "name"})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	count := 0
	for _, rec := range recipes {
		ext := ".md"
		content := exporter.ToMarkdown(rec)
		if req.Format == "cook" || req.Format == "cooklang" {
			ext = ".cook"
			content = exporter.ToCooklang(rec)
		}
		if _, err := exporter.WriteExportFile(s.store.ExportsDir(), exporter.SafeSlug(rec.Name)+ext, content); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		count++
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"exported": count,
		"dir":      s.store.ExportsDir(),
	})
}

func (s *Server) handleImage(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/images/")
	fullPath, ok := s.store.SafeImagePath(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, fullPath)
}
