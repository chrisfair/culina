package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"culina/internal/models"
	"culina/internal/store"
)

func doReq(h http.Handler, method, target string, body []byte) *httptest.ResponseRecorder {
	var rd *bytes.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, rd)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func writeFakeAgy(t *testing.T, foundURL string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "agy")
	script := `#!/bin/sh
case "$*" in
  *"Run 1 to 2 web searches"*|*"Search the web"*)
    printf '{"status":"SUCCESS","structured_output":{"results":[{"title":"Found Soup","url":"` + foundURL + `","summary":"Tasty soup."}]}}'
    ;;
  *)
    printf '{"status":"SUCCESS","structured_output":{"name":"AI Recipe","servings":4,"ingredients":[{"raw_text":"1 egg","item":"egg"}],"steps":[{"instruction":"Cook."}]}}'
    ;;
esac
`
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatalf("writeFakeAgy: %v", err)
	}
	return p
}

func TestAPIAllEndpoints(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	foundSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<script type="application/ld+json">{"@type":"Recipe","name":"Found Soup"}</script>`))
	}))
	defer foundSrv.Close()

	fakeAgy := writeFakeAgy(t, foundSrv.URL+"/found")
	_ = st.SaveSettings(models.AppSettings{AgyPath: fakeAgy, AIProvider: "agy"})

	spaFS := fstest.MapFS{
		"index.html": {Data: []byte("<html>SPA</html>")},
		"app.js":     {Data: []byte("console.log('ok')")},
	}
	h := NewServer(st, spaFS).Handler()

	// SPA assets & wails runtime shim.
	if rec := doReq(h, http.MethodGet, "/wails/runtime.js", nil); rec.Code != 200 {
		t.Fatalf("wails runtime: %d", rec.Code)
	}
	if rec := doReq(h, http.MethodGet, "/app.js", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "ok") {
		t.Fatalf("static asset: %d", rec.Code)
	}
	if rec := doReq(h, http.MethodGet, "/some/spa/route", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "SPA") {
		t.Fatalf("spa fallback: %d", rec.Code)
	}

	// Meta & random when empty.
	if rec := doReq(h, http.MethodPost, "/api/meta", nil); rec.Code != 405 {
		t.Fatalf("meta 405: %d", rec.Code)
	}
	if rec := doReq(h, http.MethodGet, "/api/meta", nil); rec.Code != 200 {
		t.Fatalf("meta 200: %d", rec.Code)
	}
	if rec := doReq(h, http.MethodPost, "/api/recipes/random", nil); rec.Code != 405 {
		t.Fatalf("random 405: %d", rec.Code)
	}
	if rec := doReq(h, http.MethodGet, "/api/recipes/random", nil); rec.Code != 404 {
		t.Fatalf("random 404: %d", rec.Code)
	}

	// Recipes CRUD & errors.
	if rec := doReq(h, http.MethodDelete, "/api/recipes", nil); rec.Code != 405 {
		t.Fatalf("recipes 405: %d", rec.Code)
	}
	if rec := doReq(h, http.MethodPost, "/api/recipes", []byte("{bad")); rec.Code != 400 {
		t.Fatalf("recipes bad json: %d", rec.Code)
	}
	if rec := doReq(h, http.MethodPost, "/api/recipes", []byte(`{"name":""}`)); rec.Code != 400 {
		t.Fatalf("recipes empty name: %d", rec.Code)
	}
	q := 2.0
	body, _ := json.Marshal(models.Recipe{
		Name:     "Simple Soup",
		Servings: 4,
		Ingredients: []models.Ingredient{
			{RawText: "2 cups broth", Quantity: &q, Unit: "cup", Item: "broth"},
		},
		Steps: []models.Step{{Instruction: "Simmer for 20 minutes."}},
	})
	rec := doReq(h, http.MethodPost, "/api/recipes", body)
	if rec.Code != 201 {
		t.Fatalf("create recipe: %d %s", rec.Code, rec.Body.String())
	}
	var created models.Recipe
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	idStr := strconv.FormatInt(created.ID, 10)

	if r := doReq(h, http.MethodGet, "/api/recipes?q=broth", nil); r.Code != 200 {
		t.Fatalf("list recipes: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/recipes/random", nil); r.Code != 200 {
		t.Fatalf("random 200: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/recipes/", nil); r.Code != 400 {
		t.Fatalf("missing id: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/recipes/abc", nil); r.Code != 400 {
		t.Fatalf("invalid id: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/recipes/999", nil); r.Code != 404 {
		t.Fatalf("get missing: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/recipes/"+idStr, nil); r.Code != 200 {
		t.Fatalf("get recipe: %d", r.Code)
	}
	if r := doReq(h, http.MethodPut, "/api/recipes/"+idStr, []byte("{bad")); r.Code != 400 {
		t.Fatalf("put bad json: %d", r.Code)
	}
	if r := doReq(h, http.MethodPut, "/api/recipes/999", body); r.Code != 404 {
		t.Fatalf("put missing: %d", r.Code)
	}
	if r := doReq(h, http.MethodPut, "/api/recipes/"+idStr, body); r.Code != 200 {
		t.Fatalf("put recipe: %d", r.Code)
	}
	if r := doReq(h, http.MethodPatch, "/api/recipes/"+idStr, nil); r.Code != 405 {
		t.Fatalf("recipe method 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/recipes/"+idStr+"/cook", nil); r.Code != 405 {
		t.Fatalf("cook 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/recipes/999/cook", nil); r.Code != 404 {
		t.Fatalf("cook 404: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/recipes/"+idStr+"/cook", nil); r.Code != 200 {
		t.Fatalf("cook 200: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/recipes/"+idStr+"/unknown", nil); r.Code != 404 {
		t.Fatalf("unknown subaction: %d", r.Code)
	}

	// Image upload & serving.
	if r := doReq(h, http.MethodGet, "/api/recipes/"+idStr+"/image", nil); r.Code != 405 {
		t.Fatalf("image 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/recipes/999/image", nil); r.Code != 404 {
		t.Fatalf("image 404: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/recipes/"+idStr+"/image", nil); r.Code != 400 {
		t.Fatalf("image bad multipart: %d", r.Code)
	}
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, _ := mw.CreateFormFile("image", "soup.png")
	_, _ = fw.Write([]byte("\x89PNG\r\n\x1a\nfake"))
	_ = mw.Close()
	imgReq := httptest.NewRequest(http.MethodPost, "/api/recipes/"+idStr+"/image", &mpBuf)
	imgReq.Header.Set("Content-Type", mw.FormDataContentType())
	imgRec := httptest.NewRecorder()
	h.ServeHTTP(imgRec, imgReq)
	if imgRec.Code != 200 {
		t.Fatalf("image upload: %d %s", imgRec.Code, imgRec.Body.String())
	}
	var imgOut map[string]string
	_ = json.Unmarshal(imgRec.Body.Bytes(), &imgOut)
	if r := doReq(h, http.MethodGet, "/images/"+imgOut["image_path"], nil); r.Code != 200 {
		t.Fatalf("serve image: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/images/nope.png", nil); r.Code != 404 {
		t.Fatalf("missing image: %d", r.Code)
	}

	// Exports.
	if r := doReq(h, http.MethodGet, "/api/recipes/"+idStr+"/export?format=md", nil); r.Code != 200 || !strings.Contains(r.Body.String(), "# Simple Soup") {
		t.Fatalf("export md: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/recipes/"+idStr+"/export?format=cook", nil); r.Code != 200 || !strings.Contains(r.Body.String(), "@broth") {
		t.Fatalf("export cook: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/recipes/999/export?format=md", nil); r.Code != 404 {
		t.Fatalf("export missing: %d", r.Code)
	}

	// Import URL & text.
	recipeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<script type="application/ld+json">{"@type":"Recipe","name":"URL Pie","recipeIngredient":["1 apple"],"recipeInstructions":"Bake."}</script>`))
	}))
	defer recipeSrv.Close()
	if r := doReq(h, http.MethodGet, "/api/import/url", nil); r.Code != 405 {
		t.Fatalf("import url 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/import/url", []byte("{bad")); r.Code != 400 {
		t.Fatalf("import url 400: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/import/url", []byte(`{"url":"ftp://bad"}`)); r.Code != 502 {
		t.Fatalf("import url 502: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/import/url", []byte(`{"url":"`+recipeSrv.URL+`","save":true}`)); r.Code != 200 {
		t.Fatalf("import url save: %d %s", r.Code, r.Body.String())
	}
	if r := doReq(h, http.MethodGet, "/api/import/text", nil); r.Code != 405 {
		t.Fatalf("import text 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/import/text", []byte("{bad")); r.Code != 400 {
		t.Fatalf("import text 400: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/import/text", []byte(`{"text":"1 egg fry"}`)); r.Code != 200 {
		t.Fatalf("import text 200: %d %s", r.Code, r.Body.String())
	}

	// Ingredient search (local + web).
	if r := doReq(h, http.MethodGet, "/api/search/local-ingredients", nil); r.Code != 405 {
		t.Fatalf("local search 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/search/local-ingredients", []byte("{bad")); r.Code != 400 {
		t.Fatalf("local search 400: %d", r.Code)
	}
	sr := doReq(h, http.MethodPost, "/api/search/local-ingredients", []byte(`{"ingredients":["broth"],"exclude":"peanuts"}`))
	if sr.Code != 200 || !strings.Contains(sr.Body.String(), "Simple Soup") {
		t.Fatalf("local search 200: %d %s", sr.Code, sr.Body.String())
	}
	if r := doReq(h, http.MethodGet, "/api/search/web-ingredients", nil); r.Code != 405 {
		t.Fatalf("web search 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/search/web-ingredients", []byte("{bad")); r.Code != 400 {
		t.Fatalf("web search 400: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/search/web-ingredients", []byte(`{"ingredients":[]}`)); r.Code != 502 {
		t.Fatalf("web search empty 502: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/search/web-ingredients", []byte(`{"ingredients":["broth"]}`)); r.Code != 200 || !strings.Contains(r.Body.String(), "Found Soup") {
		t.Fatalf("web search 200: %d %s", r.Code, r.Body.String())
	}

	// Meal plans.
	if r := doReq(h, http.MethodPut, "/api/meal-plans", nil); r.Code != 405 {
		t.Fatalf("meal plans 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/meal-plans", []byte("{bad")); r.Code != 400 {
		t.Fatalf("meal plans bad json: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/meal-plans", []byte(`{}`)); r.Code != 400 {
		t.Fatalf("meal plans missing date: %d", r.Code)
	}
	mpRec := doReq(h, http.MethodPost, "/api/meal-plans", []byte(`{"date":"2026-12-25","slot":"dinner","recipe_id":`+idStr+`,"servings":4}`))
	if mpRec.Code != 201 {
		t.Fatalf("create meal plan: %d %s", mpRec.Code, mpRec.Body.String())
	}
	var mp models.MealPlanEntry
	_ = json.Unmarshal(mpRec.Body.Bytes(), &mp)
	if r := doReq(h, http.MethodGet, "/api/meal-plans?start=2026-12-01&end=2026-12-31", nil); r.Code != 200 {
		t.Fatalf("list meal plans: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/meal-plans/to-shopping-list", nil); r.Code != 405 {
		t.Fatalf("mp-to-shop 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/meal-plans/to-shopping-list", []byte("{bad")); r.Code != 400 {
		t.Fatalf("mp-to-shop 400: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/meal-plans/to-shopping-list", []byte(`{"start":"2026-12-01","end":"2026-12-31"}`)); r.Code != 200 {
		t.Fatalf("mp-to-shop 200: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/meal-plans/1", nil); r.Code != 405 {
		t.Fatalf("mp delete 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodDelete, "/api/meal-plans/abc", nil); r.Code != 400 {
		t.Fatalf("mp delete 400: %d", r.Code)
	}
	if r := doReq(h, http.MethodDelete, "/api/meal-plans/999", nil); r.Code != 404 {
		t.Fatalf("mp delete 404: %d", r.Code)
	}
	if r := doReq(h, http.MethodDelete, "/api/meal-plans/"+strconv.FormatInt(mp.ID, 10), nil); r.Code != 200 {
		t.Fatalf("mp delete 200: %d", r.Code)
	}

	// Shopping lists & items.
	if r := doReq(h, http.MethodDelete, "/api/shopping-lists", nil); r.Code != 405 {
		t.Fatalf("lists 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/shopping-lists", []byte("{bad")); r.Code != 400 {
		t.Fatalf("lists 400: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/shopping-lists", []byte(`{"name":"Party"}`)); r.Code != 201 {
		t.Fatalf("lists create: %d", r.Code)
	}
	listsRec := doReq(h, http.MethodGet, "/api/shopping-lists", nil)
	var lists []models.ShoppingList
	_ = json.Unmarshal(listsRec.Body.Bytes(), &lists)
	lID := strconv.FormatInt(lists[0].ID, 10)

	if r := doReq(h, http.MethodGet, "/api/shopping-lists/bad", nil); r.Code != 400 {
		t.Fatalf("list action missing: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/shopping-lists/abc/items", nil); r.Code != 400 {
		t.Fatalf("list invalid id: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/shopping-lists/"+lID+"/bogus", nil); r.Code != 404 {
		t.Fatalf("list unknown action: %d", r.Code)
	}
	if r := doReq(h, http.MethodDelete, "/api/shopping-lists/"+lID+"/items", nil); r.Code != 405 {
		t.Fatalf("list items 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/shopping-lists/"+lID+"/items", []byte("{bad")); r.Code != 400 {
		t.Fatalf("list items 400: %d", r.Code)
	}
	itemRec := doReq(h, http.MethodPost, "/api/shopping-lists/"+lID+"/items", []byte(`{"raw_text":"2 lbs apples"}`))
	if itemRec.Code != 201 {
		t.Fatalf("add shopping item: %d", itemRec.Code)
	}
	var item models.ShoppingItem
	_ = json.Unmarshal(itemRec.Body.Bytes(), &item)
	itID := strconv.FormatInt(item.ID, 10)

	if r := doReq(h, http.MethodGet, "/api/shopping-lists/"+lID+"/items", nil); r.Code != 200 {
		t.Fatalf("get shopping items: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/shopping-lists/"+lID+"/from-recipe", nil); r.Code != 405 {
		t.Fatalf("from-recipe 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/shopping-lists/"+lID+"/from-recipe", []byte("{bad")); r.Code != 400 {
		t.Fatalf("from-recipe 400: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/shopping-lists/"+lID+"/from-recipe", []byte(`{"recipe_id":`+idStr+`,"servings":8}`)); r.Code != 200 {
		t.Fatalf("from-recipe 200: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/shopping-items/abc", nil); r.Code != 400 {
		t.Fatalf("item 400: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/shopping-items/"+itID, nil); r.Code != 405 {
		t.Fatalf("item 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPatch, "/api/shopping-items/"+itID, []byte("{bad")); r.Code != 400 {
		t.Fatalf("item patch 400: %d", r.Code)
	}
	if r := doReq(h, http.MethodPatch, "/api/shopping-items/999", []byte(`{"checked":true}`)); r.Code != 404 {
		t.Fatalf("item patch 404: %d", r.Code)
	}
	if r := doReq(h, http.MethodPatch, "/api/shopping-items/"+itID, []byte(`{"checked":true}`)); r.Code != 200 {
		t.Fatalf("item patch 200: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/shopping-lists/"+lID+"/clear-checked", nil); r.Code != 405 {
		t.Fatalf("clear-checked 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/shopping-lists/"+lID+"/clear-checked", nil); r.Code != 200 {
		t.Fatalf("clear-checked 200: %d", r.Code)
	}
	if r := doReq(h, http.MethodDelete, "/api/shopping-items/999", nil); r.Code != 404 {
		t.Fatalf("item delete 404: %d", r.Code)
	}
	if r := doReq(h, http.MethodDelete, "/api/shopping-items/"+itID, nil); r.Code != 404 {
		t.Fatalf("already-cleared item delete 404: %d", r.Code)
	}

	// Settings, backup, export-all.
	if r := doReq(h, http.MethodDelete, "/api/settings", nil); r.Code != 405 {
		t.Fatalf("settings 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/settings", nil); r.Code != 200 {
		t.Fatalf("settings get: %d", r.Code)
	}
	if r := doReq(h, http.MethodPut, "/api/settings", []byte("{bad")); r.Code != 400 {
		t.Fatalf("settings 400: %d", r.Code)
	}
	if r := doReq(h, http.MethodPut, "/api/settings", []byte(`{"ai_provider":"agy","theme":"dark","text_scale":120}`)); r.Code != 200 {
		t.Fatalf("settings put: %d", r.Code)
	}

	// LAN sharing endpoints & remote credential protection.
	if r := doReq(h, http.MethodDelete, "/api/lan", nil); r.Code != 405 {
		t.Fatalf("lan 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/lan", nil); r.Code != 200 {
		t.Fatalf("lan get: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/lan", []byte("{bad")); r.Code != 400 {
		t.Fatalf("lan bad json: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/lan", []byte(`{"enabled":true,"port":80}`)); r.Code != 400 {
		t.Fatalf("lan invalid port: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/lan", []byte(`{"enabled":true,"port":18791}`)); r.Code != 200 {
		t.Fatalf("lan start: %d %s", r.Code, r.Body.String())
	}
	if r := doReq(h, http.MethodPost, "/api/lan", []byte(`{"enabled":false,"port":18791}`)); r.Code != 200 {
		t.Fatalf("lan stop: %d", r.Code)
	}
	srvObj := NewServer(st, spaFS)
	_ = st.SaveSettings(models.AppSettings{GeminiAPIKey: "secret-key", AgyPath: fakeAgy, LANEnabled: false, LANPort: 8765})
	srvObj.StartLANIfEnabled()
	_ = st.SaveSettings(models.AppSettings{GeminiAPIKey: "secret-key", AgyPath: fakeAgy, LANEnabled: true, LANPort: 18792})
	srvObj.StartLANIfEnabled()
	defer srvObj.Close()

	// Remote LAN GET masks GeminiAPIKey; remote PUT preserves AgyPath & GeminiAPIKey.
	remGet := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	remGet.RemoteAddr = "192.168.1.50:54321"
	remGetRec := httptest.NewRecorder()
	srvObj.Handler().ServeHTTP(remGetRec, remGet)
	if strings.Contains(remGetRec.Body.String(), "secret-key") {
		t.Fatalf("remote LAN GET leaked GeminiAPIKey: %s", remGetRec.Body.String())
	}
	remPut := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader([]byte(`{"ai_provider":"agy","gemini_api_key":"evil","agy_path":"/evil","lan_enabled":true,"lan_port":18794}`)))
	remPut.RemoteAddr = "192.168.1.50:54321"
	remPutRec := httptest.NewRecorder()
	srvObj.Handler().ServeHTTP(remPutRec, remPut)
	if saved, err := st.GetSettings(); err != nil || saved.GeminiAPIKey != "secret-key" || saved.AgyPath != fakeAgy {
		t.Fatalf("remote LAN PUT overwrote local creds: %+v err=%v", saved, err)
	}
	// Disable via POST /api/lan with port 0 (falls back to saved cfg.LANPort).
	if r := doReq(srvObj.Handler(), http.MethodPost, "/api/lan", []byte(`{"enabled":false,"port":0}`)); r.Code != 200 {
		t.Fatalf("lan disable port 0: %d", r.Code)
	}
	if !isRemoteLANRequest(&http.Request{RemoteAddr: "192.168.1.20"}) || isRemoteLANRequest(&http.Request{RemoteAddr: "127.0.0.1:9999"}) || isRemoteLANRequest(&http.Request{RemoteAddr: "not-an-ip"}) || isRemoteLANRequest(nil) {
		t.Fatalf("isRemoteLANRequest edge case failed")
	}
	if r := doReq(h, http.MethodPost, "/api/backup", nil); r.Code != 405 {
		t.Fatalf("backup 405: %d", r.Code)
	}
	bakRec := doReq(h, http.MethodGet, "/api/backup", nil)
	if bakRec.Code != 200 {
		t.Fatalf("backup get: %d", bakRec.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/backup/restore", nil); r.Code != 405 {
		t.Fatalf("restore 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/backup/restore", []byte("{bad")); r.Code != 400 {
		t.Fatalf("restore 400: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/backup/restore", bakRec.Body.Bytes()); r.Code != 200 {
		t.Fatalf("restore 200: %d", r.Code)
	}
	if r := doReq(h, http.MethodGet, "/api/export-all", nil); r.Code != 405 {
		t.Fatalf("export-all 405: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/export-all", []byte(`{"format":"md"}`)); r.Code != 200 {
		t.Fatalf("export-all md: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/export-all", []byte(`{"format":"cook"}`)); r.Code != 200 {
		t.Fatalf("export-all cook: %d", r.Code)
	}

	// Delete recipe + 404.
	if r := doReq(h, http.MethodDelete, "/api/recipes/999", nil); r.Code != 404 {
		t.Fatalf("delete missing: %d", r.Code)
	}
	if r := doReq(h, http.MethodDelete, "/api/recipes/"+idStr, nil); r.Code != 200 {
		t.Fatalf("delete ok: %d", r.Code)
	}

	// Empty SPA FS -> 404 on missing index.html.
	hEmpty := NewServer(st, fstest.MapFS{}).Handler()
	if r := doReq(hEmpty, http.MethodGet, "/", nil); r.Code != 404 {
		t.Fatalf("missing index.html: %d", r.Code)
	}

	// Additional 400 validation paths.
	if r := doReq(h, http.MethodPut, "/api/recipes/"+idStr, []byte(`{"name":""}`)); r.Code != 400 {
		t.Fatalf("put empty name: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/shopping-lists", []byte(`{"name":""}`)); r.Code != 400 {
		t.Fatalf("create empty list: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/shopping-lists/"+lID+"/items", []byte(`{"raw_text":""}`)); r.Code != 400 {
		t.Fatalf("add empty item: %d", r.Code)
	}
	if r := doReq(h, http.MethodPost, "/api/shopping-lists/"+lID+"/from-recipe", []byte(`{"recipe_id":999}`)); r.Code != 400 {
		t.Fatalf("from-recipe missing: %d", r.Code)
	}
	// Missing file key in multipart form.
	var emptyMP bytes.Buffer
	emw := multipart.NewWriter(&emptyMP)
	_ = emw.Close()
	req2 := httptest.NewRequest(http.MethodPost, "/api/recipes/"+strconv.FormatInt(created.ID, 10)+"/image", &emptyMP)
	req2.Header.Set("Content-Type", emw.FormDataContentType())
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != 404 && rec2.Code != 400 {
		t.Fatalf("expected 400/404 missing file: %d", rec2.Code)
	}

	// Closed DB exercises 500 error branches across handlers.
	emptyBin := t.TempDir()
	t.Setenv("PATH", emptyBin)
	t.Setenv("HOME", emptyBin)
	_ = st.Close()
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/recipes", ""},
		{http.MethodGet, "/api/recipes/random", ""},
		{http.MethodGet, "/api/recipes/1", ""},
		{http.MethodDelete, "/api/recipes/1", ""},
		{http.MethodPost, "/api/recipes/1/cook", ""},
		{http.MethodPost, "/api/search/local-ingredients", `{"ingredients":["salt"]}`},
		{http.MethodGet, "/api/meal-plans", ""},
		{http.MethodDelete, "/api/meal-plans/1", ""},
		{http.MethodPost, "/api/meal-plans/to-shopping-list", `{"start":"2026-01-01","end":"2026-01-02"}`},
		{http.MethodGet, "/api/shopping-lists", ""},
		{http.MethodGet, "/api/shopping-lists/1/items", ""},
		{http.MethodPost, "/api/shopping-lists/1/clear-checked", ""},
		{http.MethodPatch, "/api/shopping-items/1", `{"checked":true}`},
		{http.MethodDelete, "/api/shopping-items/1", ""},
		{http.MethodGet, "/api/settings", ""},
		{http.MethodPut, "/api/settings", `{"ai_provider":"agy"}`},
		{http.MethodGet, "/api/backup", ""},
		{http.MethodPost, "/api/backup/restore", `{"recipes":[{"name":"A"}]}`},
		{http.MethodPost, "/api/export-all", `{"format":"md"}`},
		{http.MethodPost, "/api/import/text", `{"text":"1 egg fry"}`},
		{http.MethodPost, "/api/import/url", `{"url":"http://127.0.0.1:1/nope"}`},
		{http.MethodPost, "/api/lan", `{"enabled":true,"port":18793}`},
	} {
		r := doReq(h, tc.method, tc.path, []byte(tc.body))
		if r.Code < 400 {
			t.Fatalf("%s %s on closed DB returned %d", tc.method, tc.path, r.Code)
		}
	}
}
