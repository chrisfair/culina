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
	"strings"
	"time"

	"culina/internal/models"
)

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

	prompt := buildIngredientSearchPrompt(cleanIngs, req, limit)

	if cfg.AIProvider == "gemini_api" && strings.TrimSpace(cfg.GeminiAPIKey) != "" {
		res, err := callGeminiWebSearch(ctx, cfg, prompt)
		if err != nil {
			return models.WebSearchResponse{}, err
		}
		return models.WebSearchResponse{
			Results:  sanitizeWebResults(res, limit),
			Provider: "Gemini API + Google Search (" + cfg.GeminiModel + ")",
		}, nil
	}

	res, err := callAgyWebSearch(ctx, cfg, prompt)
	if err != nil {
		return models.WebSearchResponse{}, err
	}
	return models.WebSearchResponse{
		Results:  sanitizeWebResults(res, limit),
		Provider: "Antigravity CLI (agy)",
	}, nil
}

func buildIngredientSearchPrompt(ings []string, req models.IngredientSearchRequest, limit int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Search the web for %d real, publicly accessible recipes that prominently use these on-hand ingredients: %s.\n", limit, strings.Join(ings, ", "))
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
		b.WriteString("- Mix reputable non-paywalled recipe websites with 1-2 relevant YouTube cooking videos if good matches exist.\n")
	} else {
		b.WriteString("- Return only non-paywalled written recipe websites (no YouTube videos).\n")
	}
	b.WriteString(`Rules:
- Use only web search. Do not run shell commands or read/write local files.
- Only return real URLs found in web search results; never invent URLs.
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

	endpoint := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", model, cfg.GeminiAPIKey)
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
		rawURL := strings.TrimSpace(r.URL)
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
		isYT := host == "youtube.com" || host == "youtu.be" || host == "youtube-nocookie.com"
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
