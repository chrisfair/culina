package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"culina/internal/models"
)

func writeFakeScript(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatalf("writeFakeScript: %v", err)
	}
	return p
}

func TestResolveAndCheckTools(t *testing.T) {
	dir := t.TempDir()
	fakeAgy := writeFakeScript(t, dir, "agy", `if [ "$1" = "--version" ]; then echo "9.9.9"; exit 0; fi`)
	fakeYt := writeFakeScript(t, dir, "yt-dlp", `if [ "$1" = "--version" ]; then echo "2026.01.01"; exit 0; fi`)
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)

	st := CheckTools(models.AppSettings{AgyPath: fakeAgy})
	if !st.Agy.Found || st.Agy.Version != "9.9.9" || !st.YtDlp.Found || st.YtDlp.Version != "2026.01.01" {
		t.Fatalf("unexpected tool status: %+v", st)
	}
	_ = fakeYt

	// Missing tools branch.
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	t.Setenv("HOME", empty)
	st2 := CheckTools(models.AppSettings{})
	if st2.Agy.Found || st2.YtDlp.Found || st2.Agy.Hint == "" || st2.YtDlp.Hint == "" {
		t.Fatalf("expected missing tool hints, got %+v", st2)
	}

	// HOME/.local/bin/agy fallback.
	localBin := filepath.Join(empty, ".local", "bin")
	_ = os.MkdirAll(localBin, 0o755)
	_ = writeFakeScript(t, localBin, "agy", `exit 1`)
	if p, ok := ResolveAgyPath(""); !ok || p != filepath.Join(localBin, "agy") {
		t.Fatalf("expected ~/.local/bin/agy fallback, got %q %v", p, ok)
	}
	if v := runVersion(filepath.Join(localBin, "agy")); v != "" {
		t.Fatalf("expected empty version on nonzero exit, got %q", v)
	}
}

func TestParseAgyOutputAndRecipeJSON(t *testing.T) {
	envelope := []byte(`{
		"status": "SUCCESS",
		"response": "{}",
		"structured_output": {
			"name": "Simple Toast",
			"servings": 0,
			"ingredients": [
				{"raw_text": "   ", "item": ""},
				{"raw_text": "2 slices sourdough bread", "item": "", "quantity": 2, "unit": "slices"},
				{"raw_text": "1 tbsp butter", "item": "butter"}
			],
			"steps": [
				{"instruction": "   "},
				{"instruction": "Toast for 3 minutes."}
			]
		}
	}`)
	r, err := parseAgyOutput(envelope)
	if err != nil {
		t.Fatalf("parseAgyOutput: %v", err)
	}
	if r.Name != "Simple Toast" || r.Servings != 4 || r.ServingsUnit != "servings" || len(r.Ingredients) != 2 || r.Ingredients[0].Unit != "slice" {
		t.Fatalf("unexpected recipe: %+v", r)
	}
	if r.Steps[0].TimerMinutes != 3 {
		t.Fatalf("expected timer 3, got %d", r.Steps[0].TimerMinutes)
	}

	// Response fallback when structured_output is null.
	fallback := []byte(`{"status":"SUCCESS","response":"Here:\n{\"name\":\"Soup\",\"ingredients\":[],\"steps\":[]}"}`)
	if r, err := parseAgyOutput(fallback); err != nil || r.Name != "Soup" {
		t.Fatalf("fallback parse failed: %+v err=%v", r, err)
	}
	if _, err := parseAgyOutput(nil); err == nil {
		t.Fatalf("expected empty output error")
	}
	if _, err := parseAgyOutput([]byte("not-json")); err == nil {
		t.Fatalf("expected invalid envelope error")
	}
	if _, err := parseAgyOutput([]byte(`{"status":"FAILED","error":"authentication required"}`)); err == nil {
		t.Fatalf("expected auth error")
	}
	if _, err := parseAgyOutput([]byte(`{"status":"FAILED"}`)); err == nil {
		t.Fatalf("expected generic status error")
	}
	if _, err := parseRecipeJSON(`{"name":""}`); err == nil {
		t.Fatalf("expected missing title error")
	}
	if _, err := parseRecipeJSON(`not json`); err == nil {
		t.Fatalf("expected parse error")
	}
}

func TestExtractFromTextAndYouTube(t *testing.T) {
	ctx := context.Background()
	if _, _, err := ExtractFromText(ctx, models.AppSettings{}, "src", "  "); err == nil {
		t.Fatalf("expected empty text error")
	}

	dir := t.TempDir()
	okAgy := writeFakeScript(t, dir, "agy", `printf '{"status":"SUCCESS","structured_output":{"name":"Fake Dish","servings":2,"ingredients":[{"raw_text":"1 egg","item":"egg"}],"steps":[{"instruction":"Cook."}]}}'`)
	authAgy := writeFakeScript(t, dir, "agy-auth", `echo "please sign in" >&2; exit 1`)
	failAgy := writeFakeScript(t, dir, "agy-fail", `exit 1`)

	bigText := strings.Repeat("a", 37000)
	r, prov, err := ExtractFromText(ctx, models.AppSettings{AgyPath: okAgy, AgyModel: "flash"}, "test", bigText)
	if err != nil || r.Name != "Fake Dish" || !strings.Contains(prov, "agy") {
		t.Fatalf("ExtractFromText agy: %+v %q err=%v", r, prov, err)
	}
	if _, _, err := ExtractFromText(ctx, models.AppSettings{AgyPath: authAgy}, "test", "eggs"); err == nil {
		t.Fatalf("expected auth error from failing agy")
	}
	if _, _, err := ExtractFromText(ctx, models.AppSettings{AgyPath: failAgy}, "test", "eggs"); err == nil {
		t.Fatalf("expected generic error from failing agy")
	}

	// YouTube via agy with long description/transcript.
	r, prov, err = ExtractFromYouTube(ctx, models.AppSettings{AgyPath: okAgy}, "https://youtu.be/abc", "Title", "Chan", strings.Repeat("d", 9000), "00:00 Intro", strings.Repeat("t", 27000))
	if err != nil || r.Name != "Fake Dish" || !strings.Contains(prov, "agy") {
		t.Fatalf("ExtractFromYouTube agy: %+v %q err=%v", r, prov, err)
	}

	// Missing agy.
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	t.Setenv("HOME", empty)
	if _, _, err := ExtractFromText(ctx, models.AppSettings{}, "test", "eggs"); err == nil {
		t.Fatalf("expected missing agy error")
	}

	// Gemini API via httptest.
	origBase := geminiEndpointBase
	defer func() { geminiEndpointBase = origBase }()

	calls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls++
		switch req.Header.Get("X-Mode") {
		default:
		}
		if calls == 2 {
			// Simulate direct video failure to exercise fallback to transcript.
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("video failed"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"name\":\"Gemini Dish\",\"ingredients\":[{\"raw_text\":\"1 egg\",\"item\":\"egg\"}],\"steps\":[{\"instruction\":\"Fry.\"}]}"}]}}]}`))
	}))
	defer ts.Close()
	geminiEndpointBase = ts.URL

	gCfg := models.AppSettings{AIProvider: "gemini_api", GeminiAPIKey: "fake", GeminiModel: "", GeminiDirectVideo: true}
	r, prov, err = ExtractFromText(ctx, gCfg, "src", "1 egg fry")
	if err != nil || r.Name != "Gemini Dish" || !strings.Contains(prov, "Gemini API") {
		t.Fatalf("ExtractFromText gemini: %+v %q err=%v", r, prov, err)
	}
	// Call 2 fails direct video, call 3 succeeds on transcript fallback.
	r, prov, err = ExtractFromYouTube(ctx, gCfg, "https://youtu.be/abc", "T", "C", "D", "", "Tr")
	if err != nil || r.Name != "Gemini Dish" || !strings.Contains(prov, "transcript") {
		t.Fatalf("ExtractFromYouTube gemini fallback: %+v %q err=%v", r, prov, err)
	}
	// Call 4 succeeds direct video.
	r, prov, err = ExtractFromYouTube(ctx, gCfg, "https://youtu.be/abc", "T", "C", "D", "", "Tr")
	if err != nil || r.Name != "Gemini Dish" || !strings.Contains(prov, "direct video") {
		t.Fatalf("ExtractFromYouTube gemini direct: %+v %q err=%v", r, prov, err)
	}

	// Gemini error cases.
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer errSrv.Close()
	geminiEndpointBase = errSrv.URL
	if _, _, err := ExtractFromText(ctx, gCfg, "src", "egg"); err == nil {
		t.Fatalf("expected HTTP 500 error")
	}

	emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"candidates":[]}`))
	}))
	defer emptySrv.Close()
	geminiEndpointBase = emptySrv.URL
	if _, _, err := ExtractFromText(ctx, gCfg, "src", "egg"); err == nil {
		t.Fatalf("expected empty candidates error")
	}

	badJSONSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{not-json`))
	}))
	defer badJSONSrv.Close()
	geminiEndpointBase = badJSONSrv.URL
	if _, _, err := ExtractFromText(ctx, gCfg, "src", "egg"); err == nil {
		t.Fatalf("expected invalid Gemini response error")
	}
}

func TestSearchWebByIngredients(t *testing.T) {
	ctx := context.Background()
	if _, err := SearchWebByIngredients(ctx, models.AppSettings{}, models.IngredientSearchRequest{}); err == nil {
		t.Fatalf("expected empty ingredients error")
	}

	verifySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/chicken":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<script type="application/ld+json">{"@type":"Recipe","name":"Skillet Chicken"}</script>`))
		case "/plain":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body><p>Simple skillet chicken recipe.</p></body></html>`))
		case "/redirect-ok":
			http.Redirect(w, r, "/chicken", http.StatusFound)
		case "/redirect-yt":
			http.Redirect(w, r, "https://www.youtube.com/watch?v=okvid", http.StatusFound)
		case "/redirect-badyt":
			http.Redirect(w, r, "https://www.youtube.com/watch?v=badvid", http.StatusFound)
		case "/redirect-empty":
			w.WriteHeader(http.StatusFound)
		case "/blocked":
			w.Header().Set("cf-mitigated", "challenge")
			w.WriteHeader(http.StatusForbidden)
		case "/cf-body":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><title>Just a moment...</title></html>`))
		case "/oembed":
			if strings.Contains(r.URL.Query().Get("url"), "okvid") {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"title":"YT Ok"}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer verifySrv.Close()

	origOEmbed := youtubeOEmbedBase
	youtubeOEmbedBase = verifySrv.URL + "/oembed"
	defer func() { youtubeOEmbedBase = origOEmbed }()

	dir := t.TempDir()
	okAgy := writeFakeScript(t, dir, "agy", `printf '{"status":"SUCCESS","structured_output":{"results":[
		{"title":"Dead Link","url":"`+verifySrv.URL+`/missing","summary":"404"},
		{"title":"Blocked Site","url":"`+verifySrv.URL+`/blocked","summary":"403"},
		{"title":"CF Challenge","url":"`+verifySrv.URL+`/cf-body","summary":"cf"},
		{"title":"Plain Chicken","url":"`+verifySrv.URL+`/plain","summary":"plain html"},
		{"title":"Skillet Chicken","url":"`+verifySrv.URL+`/chicken[1]","summary":"Simple dinner."},
		{"title":"Redirect Chicken","url":"`+verifySrv.URL+`/redirect-ok","summary":"deduped"},
		{"title":"Redirect YT","url":"`+verifySrv.URL+`/redirect-yt","summary":"video","source_name":"vertexaisearch.cloud.google.com"}
	]}}'`)
	allDeadAgy := writeFakeScript(t, dir, "agy-dead", `printf '{"status":"SUCCESS","structured_output":{"results":[{"title":"Dead","url":"`+verifySrv.URL+`/missing","summary":"gone"}]}}'`)
	authAgy := writeFakeScript(t, dir, "agy-auth", `echo "auth required" >&2; exit 1`)
	failAgy := writeFakeScript(t, dir, "agy-fail", `exit 1`)

	res, err := SearchWebByIngredients(ctx, models.AppSettings{AgyPath: okAgy, AgyModel: "flash"}, models.IngredientSearchRequest{
		Ingredients:    []string{"chicken", "garlic"},
		Style:          "Dinner",
		Exclude:        "nuts",
		StrictPantry:   true,
		IncludeYouTube: true,
		Limit:          99,
	})
	if err != nil {
		t.Fatalf("SearchWebByIngredients agy err: %v", err)
	}
	if len(res.Results) != 3 {
		t.Fatalf("expected 3 verified unique results, got %d: %+v", len(res.Results), res.Results)
	}
	// JSON-LD and verified YouTube should rank ahead of plain HTML.
	if res.Results[0].Title != "Skillet Chicken" || res.Results[0].URL != verifySrv.URL+"/chicken" {
		t.Fatalf("expected Skillet Chicken first with citation stripped, got %+v", res.Results[0])
	}
	if !res.Results[1].IsYouTube || res.Results[1].SourceName != "youtube.com" || res.Results[1].URL != "https://www.youtube.com/watch?v=okvid" {
		t.Fatalf("expected resolved YouTube second, got %+v", res.Results[1])
	}
	if res.Results[2].Title != "Plain Chicken" {
		t.Fatalf("expected Plain Chicken third, got %+v", res.Results[2])
	}
	if _, err := SearchWebByIngredients(ctx, models.AppSettings{AgyPath: allDeadAgy}, models.IngredientSearchRequest{Ingredients: []string{"chicken"}}); err == nil || !strings.Contains(err.Error(), "none were reachable") {
		t.Fatalf("expected unreachable error when all candidates fail, got %v", err)
	}
	if _, err := SearchWebByIngredients(ctx, models.AppSettings{AgyPath: authAgy}, models.IngredientSearchRequest{Ingredients: []string{"egg"}}); err == nil {
		t.Fatalf("expected auth error")
	}
	if _, err := SearchWebByIngredients(ctx, models.AppSettings{AgyPath: failAgy}, models.IngredientSearchRequest{Ingredients: []string{"egg"}}); err == nil {
		t.Fatalf("expected fail error")
	}

	// Missing agy.
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	t.Setenv("HOME", empty)
	if _, err := SearchWebByIngredients(ctx, models.AppSettings{}, models.IngredientSearchRequest{Ingredients: []string{"egg"}}); err == nil {
		t.Fatalf("expected missing agy error")
	}

	// Direct YouTube verification (valid and invalid).
	if !verifyYouTubeURL(ctx, "https://www.youtube.com/watch?v=okvid") {
		t.Fatalf("expected okvid valid")
	}
	if verifyYouTubeURL(ctx, "https://www.youtube.com/watch?v=badvid") {
		t.Fatalf("expected badvid invalid")
	}
	if _, _, ok := probeWebResult(ctx, models.WebRecipeResult{URL: "https://www.youtube.com/watch?v=badvid"}); ok {
		t.Fatalf("expected dead youtube video rejected")
	}
	if r, prio, ok := probeWebResult(ctx, models.WebRecipeResult{URL: "https://www.youtube.com/watch?v=okvid", SourceName: "vertexaisearch.cloud.google.com"}); !ok || prio != 2 || r.SourceName != "youtube.com" {
		t.Fatalf("expected direct valid youtube result normalized, got %+v prio=%d ok=%v", r, prio, ok)
	}
	if got := verifyWebResults(ctx, nil, 6); len(got) != 0 {
		t.Fatalf("expected empty verifyWebResults for nil input")
	}
	if got := verifyWebResults(ctx, []models.WebRecipeResult{{URL: verifySrv.URL + "/chicken"}, {URL: verifySrv.URL + "/plain"}}, 1); len(got) != 1 {
		t.Fatalf("expected limit 1 from verifyWebResults, got %d", len(got))
	}
	if _, _, ok := probeWebResult(ctx, models.WebRecipeResult{URL: "http://[::1"}); ok {
		t.Fatalf("expected invalid URL rejected")
	}
	if _, _, ok := probeWebResult(ctx, models.WebRecipeResult{URL: "http://127.0.0.1:1"}); ok {
		t.Fatalf("expected unreachable URL rejected")
	}
	if _, _, ok := probeWebResult(ctx, models.WebRecipeResult{URL: verifySrv.URL + "/redirect-empty"}); ok {
		t.Fatalf("expected empty redirect location rejected")
	}
	if _, _, ok := probeWebResult(ctx, models.WebRecipeResult{URL: verifySrv.URL + "/redirect-badyt"}); ok {
		t.Fatalf("expected redirect to dead youtube rejected")
	}
	youtubeOEmbedBase = "http://[::1"
	if verifyYouTubeURL(ctx, "https://www.youtube.com/watch?v=okvid") {
		t.Fatalf("expected invalid oembed endpoint false")
	}
	youtubeOEmbedBase = "http://127.0.0.1:1"
	if verifyYouTubeURL(ctx, "https://www.youtube.com/watch?v=okvid") {
		t.Fatalf("expected unreachable oembed endpoint false")
	}
	youtubeOEmbedBase = verifySrv.URL + "/oembed"

	// parseAgyWebSearchOutput edge cases.
	if _, err := parseAgyWebSearchOutput(nil); err == nil {
		t.Fatalf("expected empty error")
	}
	if _, err := parseAgyWebSearchOutput([]byte("bad")); err == nil {
		t.Fatalf("expected invalid json error")
	}
	if _, err := parseAgyWebSearchOutput([]byte(`{"status":"FAILED"}`)); err == nil {
		t.Fatalf("expected failed status error")
	}
	if r, err := parseAgyWebSearchOutput([]byte(`{"status":"SUCCESS","response":"{\"results\":[{\"title\":\"Fallback\",\"url\":\"https://example.com/f\",\"summary\":\"ok\"}]}"}`)); err != nil || len(r) != 1 {
		t.Fatalf("expected fallback web search parse, got %+v err=%v", r, err)
	}
	if _, err := parseWebSearchJSON("nope"); err == nil {
		t.Fatalf("expected parseWebSearchJSON error")
	}

	// Gemini API google_search.
	origBase := geminiEndpointBase
	defer func() { geminiEndpointBase = origBase }()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"results\":[{\"title\":\"Web Chicken\",\"url\":\"` + verifySrv.URL + `/chicken\",\"summary\":\"Good meal.\"}]}"}]}}]}`))
	}))
	defer ts.Close()
	geminiEndpointBase = ts.URL

	res, err = SearchWebByIngredients(ctx, models.AppSettings{AIProvider: "gemini_api", GeminiAPIKey: "fake"}, models.IngredientSearchRequest{
		Ingredients:    []string{"chicken"},
		IncludeYouTube: false,
	})
	if err != nil || len(res.Results) != 1 || !strings.Contains(res.Provider, "Google Search") {
		t.Fatalf("gemini web search: %+v err=%v", res, err)
	}

	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer errSrv.Close()
	geminiEndpointBase = errSrv.URL
	if _, err := SearchWebByIngredients(ctx, models.AppSettings{AIProvider: "gemini_api", GeminiAPIKey: "fake"}, models.IngredientSearchRequest{Ingredients: []string{"egg"}}); err == nil {
		t.Fatalf("expected gemini search HTTP error")
	}
	emptySearchSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"candidates":[]}`))
	}))
	defer emptySearchSrv.Close()
	geminiEndpointBase = emptySearchSrv.URL
	if _, err := SearchWebByIngredients(ctx, models.AppSettings{AIProvider: "gemini_api", GeminiAPIKey: "fake"}, models.IngredientSearchRequest{Ingredients: []string{"egg"}}); err == nil {
		t.Fatalf("expected gemini search empty candidates error")
	}
	badSearchSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{not-json`))
	}))
	defer badSearchSrv.Close()
	geminiEndpointBase = badSearchSrv.URL
	if _, err := SearchWebByIngredients(ctx, models.AppSettings{AIProvider: "gemini_api", GeminiAPIKey: "fake"}, models.IngredientSearchRequest{Ingredients: []string{"egg"}}); err == nil {
		t.Fatalf("expected gemini search invalid JSON error")
	}
}

func TestParseAndSanitizeWebSearch(t *testing.T) {
	envelope := []byte(`{
		"status": "SUCCESS",
		"response": "",
		"structured_output": {
			"results": [
				{"title": "", "url": "https://example.com/empty", "summary": "skip"},
				{"title": "Bad Scheme", "url": "javascript:alert(1)", "summary": "Should be filtered out."},
				{"title": "Lemon Garlic Chicken", "url": "https://www.youtube.com/watch?v=abc123", "summary": "One-pan skillet meal.", "matched_ingredients": ["chicken", "garlic"]},
				{"title": "Duplicate Lemon Garlic Chicken", "url": "https://www.youtube.com/watch?v=abc123", "summary": "Duplicate URL should be removed."},
				{"title": "Simple Rice Bowl", "url": "https://example.com/rice-bowl", "summary": "Quick weeknight bowl."}
			]
		}
	}`)
	raw, err := parseAgyWebSearchOutput(envelope)
	if err != nil {
		t.Fatalf("parseAgyWebSearchOutput: %v", err)
	}
	got := sanitizeWebResults(raw, 1)
	if len(got) != 1 {
		t.Fatalf("expected limit 1, got %d", len(got))
	}
	got = sanitizeWebResults(raw, 6)
	if len(got) != 2 {
		t.Fatalf("expected 2 sanitized results, got %d: %+v", len(got), got)
	}
	if !got[0].IsYouTube || got[0].SourceName != "youtube.com" {
		t.Fatalf("expected YouTube detection on result 0, got %+v", got[0])
	}
	if got[1].IsYouTube || got[1].SourceName != "example.com" {
		t.Fatalf("expected example.com on result 1, got %+v", got[1])
	}
}
