package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"culina/internal/models"
)

var (
	youtubeOEmbedBase = "https://www.youtube.com/oembed"
	webVerifyClient   = &http.Client{Timeout: 8 * time.Second}
	reTrailingCite    = regexp.MustCompile(`(\[\d+\]|[\)\.,;])+$`)
)

func isYouTubeHost(host string) bool {
	h := strings.ToLower(strings.TrimPrefix(host, "www."))
	h = strings.TrimPrefix(h, "m.")
	return h == "youtube.com" || h == "youtu.be" || h == "youtube-nocookie.com"
}

const webSearchJSONSchema = `{
  "type": "object",
  "properties": {
    "results": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "title": { "type": "string" },
          "url": { "type": "string" },
          "source_name": { "type": "string" },
          "is_youtube": { "type": "boolean" },
          "summary": { "type": "string" },
          "estimated_time": { "type": "string" },
          "matched_ingredients": { "type": "array", "items": { "type": "string" } },
          "extra_ingredients": { "type": "array", "items": { "type": "string" } }
        },
        "required": ["title", "url", "summary"]
      }
    }
  },
  "required": ["results"]
}`

type webSearchEnvelope struct {
	Results []models.WebRecipeResult `json:"results"`
}

// SearchWebByIngredients searches the live web for recipes using on-hand ingredients.
func SearchWebByIngredients(ctx context.Context, cfg models.AppSettings, req models.IngredientSearchRequest) (models.WebSearchResponse, error) {
	var cleanIngs []string
	for _, ing := range req.Ingredients {
		if t := strings.TrimSpace(ing); t != "" {
			cleanIngs = append(cleanIngs, t)
		}
	}
	if len(cleanIngs) == 0 {
		return models.WebSearchResponse{}, errors.New("enter at least one ingredient to search")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 6
	}
	if limit > 10 {
		limit = 10
	}
	fetchLimit := limit + 4
	if fetchLimit > 10 {
		fetchLimit = 10
	}

	prompt := buildIngredientSearchPrompt(cleanIngs, req, fetchLimit)

	var (
		raw      []models.WebRecipeResult
		provider string
		err      error
	)
	if cfg.AIProvider == "gemini_api" && strings.TrimSpace(cfg.GeminiAPIKey) != "" {
		raw, err = callGeminiWebSearch(ctx, cfg, prompt)
		provider = "Gemini API + Google Search (" + cfg.GeminiModel + ")"
	} else {
		raw, err = callAgyWebSearch(ctx, cfg, prompt)
		provider = "Antigravity CLI (agy)"
	}
	if err != nil {
		return models.WebSearchResponse{}, err
	}
	candidates := sanitizeWebResults(raw, fetchLimit)
	verified := verifyWebResults(ctx, candidates, limit)
	if len(candidates) > 0 && len(verified) == 0 {
		return models.WebSearchResponse{}, errors.New("found candidate recipes, but none were reachable for direct import (dead links or bot-blocked sites); try different ingredients or enable YouTube videos")
	}
	return models.WebSearchResponse{
		Results:  verified,
		Provider: provider,
	}, nil
}

func buildIngredientSearchPrompt(ings []string, req models.IngredientSearchRequest, limit int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Run 1 to 2 web searches and return up to %d distinct, real, publicly accessible recipes that prominently use these on-hand ingredients: %s.\n", limit, strings.Join(ings, ", "))
	if style := strings.TrimSpace(req.Style); style != "" {
		fmt.Fprintf(&b, "- Preferred style or meal type: %s.\n", style)
	}
	if ex := strings.TrimSpace(req.Exclude); ex != "" {
		fmt.Fprintf(&b, "- Avoid / exclude these ingredients: %s.\n", ex)
	}
	if req.StrictPantry {
		b.WriteString("- Prioritize recipes that need only basic pantry staples (salt, pepper, oil, water, basic seasonings) in addition to the listed ingredients.\n")
	}
	if req.IncludeYouTube {
		b.WriteString("- Prefer public, non-paywalled recipe websites with recipe cards alongside 1-2 relevant YouTube cooking videos if good matches exist.\n")
	} else {
		b.WriteString("- Return only public, non-paywalled written recipe websites with recipe cards (no YouTube videos).\n")
	}
	b.WriteString(`Rules:
- Use only web search. Do not run shell commands or read/write local files.
- Return ONLY exact URLs that appeared verbatim in web search results, including exact https://vertexaisearch.cloud.google.com/grounding-api-redirect/... citation URLs (Culina resolves redirect URLs automatically).
- Never guess, shorten, or invent a recipe URL slug from memory or from a recipe title.
- For each result, fill title, url, source_name, is_youtube, summary (1-2 short sentences), estimated_time (if known), matched_ingredients (which of the user's ingredients it uses), and extra_ingredients (key additional items needed).`)
	return b.String()
}

func callAgyWebSearch(ctx context.Context, cfg models.AppSettings, prompt string) ([]models.WebRecipeResult, error) {
	agyBin, ok := ResolveAgyPath(cfg.AgyPath)
	if !ok {
		return nil, errors.New("agy CLI not found. Install Antigravity CLI and run 'agy' once to sign in, or configure a Gemini API key in Settings")
	}

	schemaFile, err := os.CreateTemp("", "culina-search-schema-*.json")
	if err != nil {
		return nil, err
	}
	schemaPath := schemaFile.Name()
	defer func() { _ = os.Remove(schemaPath) }()
	if _, err := schemaFile.WriteString(webSearchJSONSchema); err != nil {
		_ = schemaFile.Close()
		return nil, err
	}
	_ = schemaFile.Close()

	args := []string{
		"-p", prompt,
		"--output-format", "json",
		"--json-schema", schemaPath,
		"--disable-slash-commands",
		"--no-server",
		"--print-timeout", "180s",
	}
	if m := strings.TrimSpace(cfg.AgyModel); m != "" {
		args = append(args, "--model", m)
	}

	runCtx, cancel := context.WithTimeout(ctx, 195*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, agyBin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errText := strings.TrimSpace(stderr.String())
		if strings.Contains(strings.ToLower(errText), "auth") || strings.Contains(strings.ToLower(errText), "sign in") {
			return nil, errors.New("Antigravity CLI is not signed in. Run 'agy' once in a terminal to sign in with Google, or configure a Gemini API key in Settings")
		}
		if errText == "" {
			errText = err.Error()
		}
		return nil, fmt.Errorf("agy search failed: %s", errText)
	}

	return parseAgyWebSearchOutput(stdout.Bytes())
}

func parseAgyWebSearchOutput(raw []byte) ([]models.WebRecipeResult, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("agy returned empty output")
	}
	var env agyEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return nil, fmt.Errorf("invalid agy JSON envelope: %w", err)
	}
	if env.Status != "" && env.Status != "SUCCESS" {
		msg := strings.TrimSpace(env.Error)
		if msg == "" {
			msg = env.Status
		}
		return nil, fmt.Errorf("agy search error: %s", msg)
	}
	if len(env.StructuredOutput) > 0 && string(env.StructuredOutput) != "null" {
		var w webSearchEnvelope
		if err := json.Unmarshal(env.StructuredOutput, &w); err == nil && len(w.Results) > 0 {
			return w.Results, nil
		}
	}
	return parseWebSearchJSON(env.Response)
}

func callGeminiWebSearch(ctx context.Context, cfg models.AppSettings, prompt string) ([]models.WebRecipeResult, error) {
	model := strings.TrimSpace(cfg.GeminiModel)
	if model == "" {
		model = "gemini-2.5-flash"
	}
	// Do not combine responseMimeType: "application/json" with google_search tool.
	reqBody := map[string]any{
		"contents": []map[string]any{
			{
				"parts": []map[string]any{
					{"text": prompt + "\n\nRespond ONLY with valid JSON matching this schema:\n" + webSearchJSONSchema},
				},
			},
		},
		"tools": []map[string]any{
			{"google_search": map[string]any{}},
		},
	}
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf("%s/%s:generateContent?key=%s", geminiEndpointBase, model, cfg.GeminiAPIKey)
	runCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(runCtx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	respData, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Gemini API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respData)))
	}

	var gResp struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respData, &gResp); err != nil {
		return nil, fmt.Errorf("invalid Gemini search response: %w", err)
	}
	if len(gResp.Candidates) == 0 || len(gResp.Candidates[0].Content.Parts) == 0 {
		return nil, errors.New("Gemini API returned no search results")
	}
	return parseWebSearchJSON(gResp.Candidates[0].Content.Parts[0].Text)
}

func parseWebSearchJSON(raw string) ([]models.WebRecipeResult, error) {
	s := strings.TrimSpace(raw)
	if start := strings.IndexByte(s, '{'); start >= 0 {
		if end := strings.LastIndexByte(s, '}'); end > start {
			s = s[start : end+1]
		}
	}
	var w webSearchEnvelope
	if err := json.Unmarshal([]byte(s), &w); err != nil {
		return nil, fmt.Errorf("failed to parse web search JSON: %w", err)
	}
	return w.Results, nil
}

func sanitizeWebResults(in []models.WebRecipeResult, limit int) []models.WebRecipeResult {
	seen := map[string]bool{}
	out := make([]models.WebRecipeResult, 0, len(in))
	for _, r := range in {
		title := strings.TrimSpace(r.Title)
		rawURL := reTrailingCite.ReplaceAllString(strings.TrimSpace(r.URL), "")
		if title == "" || rawURL == "" {
			continue
		}
		u, err := url.Parse(rawURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			continue
		}
		normURL := u.String()
		if seen[normURL] {
			continue
		}
		seen[normURL] = true

		host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
		host = strings.TrimPrefix(host, "m.")
		isYT := isYouTubeHost(host)
		source := strings.TrimSpace(r.SourceName)
		if source == "" {
			source = host
		}
		if r.MatchedIngredients == nil {
			r.MatchedIngredients = []string{}
		}
		if r.ExtraIngredients == nil {
			r.ExtraIngredients = []string{}
		}

		out = append(out, models.WebRecipeResult{
			Title:              title,
			URL:                normURL,
			SourceName:         source,
			IsYouTube:          isYT || r.IsYouTube,
			Summary:            strings.TrimSpace(r.Summary),
			EstimatedTime:      strings.TrimSpace(r.EstimatedTime),
			MatchedIngredients: r.MatchedIngredients,
			ExtraIngredients:   r.ExtraIngredients,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

type probedResult struct {
	result   models.WebRecipeResult
	priority int
	ok       bool
}

func verifyWebResults(ctx context.Context, candidates []models.WebRecipeResult, limit int) []models.WebRecipeResult {
	if len(candidates) == 0 {
		return []models.WebRecipeResult{}
	}
	probed := make([]probedResult, len(candidates))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, c := range candidates {
		wg.Add(1)
		go func(idx int, item models.WebRecipeResult) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			r, prio, ok := probeWebResult(ctx, item)
			probed[idx] = probedResult{result: r, priority: prio, ok: ok}
		}(i, c)
	}
	wg.Wait()

	out := make([]models.WebRecipeResult, 0, len(candidates))
	seen := map[string]bool{}
	for _, wantPrio := range []int{2, 1} {
		for _, p := range probed {
			if !p.ok || p.priority != wantPrio {
				continue
			}
			if seen[p.result.URL] {
				continue
			}
			seen[p.result.URL] = true
			out = append(out, p.result)
			if limit > 0 && len(out) >= limit {
				return out
			}
		}
	}
	return out
}

func probeWebResult(ctx context.Context, r models.WebRecipeResult) (models.WebRecipeResult, int, bool) {
	u, err := url.Parse(r.URL)
	if err != nil {
		return r, 0, false
	}
	if isYouTubeHost(u.Hostname()) {
		if !verifyYouTubeURL(ctx, u.String()) {
			return r, 0, false
		}
		r.IsYouTube = true
		lowerSrc := strings.ToLower(r.SourceName)
		if r.SourceName == "" || strings.Contains(lowerSrc, "vertexaisearch") || strings.Contains(lowerSrc, "google.com") {
			r.SourceName = "youtube.com"
		}
		return r, 2, true
	}

	client := *webVerifyClient
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if isYouTubeHost(req.URL.Hostname()) {
			return http.ErrUseLastResponse
		}
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return r, 0, false
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := client.Do(req)
	if err != nil {
		return r, 0, false
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := strings.TrimSpace(resp.Header.Get("Location"))
		if loc == "" {
			return r, 0, false
		}
		nextU, err := resp.Request.URL.Parse(loc)
		if err != nil || !isYouTubeHost(nextU.Hostname()) {
			return r, 0, false
		}
		nextURL := nextU.String()
		if !verifyYouTubeURL(ctx, nextURL) {
			return r, 0, false
		}
		r.URL = nextURL
		r.IsYouTube = true
		r.SourceName = "youtube.com"
		return r, 2, true
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return r, 0, false
	}
	if resp.Header.Get("cf-mitigated") != "" {
		return r, 0, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return r, 0, false
	}
	lowerBody := strings.ToLower(string(body))
	if strings.Contains(lowerBody, "<title>just a moment") || strings.Contains(lowerBody, "cf-browser-verification") {
		return r, 0, false
	}

	r.URL = resp.Request.URL.String()
	host := strings.ToLower(strings.TrimPrefix(resp.Request.URL.Hostname(), "www."))
	host = strings.TrimPrefix(host, "m.")
	r.IsYouTube = isYouTubeHost(host)
	lowerSrc := strings.ToLower(r.SourceName)
	if r.SourceName == "" || strings.Contains(lowerSrc, "vertexaisearch") || strings.Contains(lowerSrc, "google.com") {
		r.SourceName = host
	}
	prio := 1
	if strings.Contains(lowerBody, "application/ld+json") && strings.Contains(lowerBody, "recipe") {
		prio = 2
	}
	return r, prio, true
}

func verifyYouTubeURL(ctx context.Context, ytURL string) bool {
	endpoint := youtubeOEmbedBase + "?url=" + url.QueryEscape(ytURL) + "&format=json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}
	resp, err := webVerifyClient.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16<<10))
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}
