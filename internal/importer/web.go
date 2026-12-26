package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"culina/internal/ai"
	"culina/internal/models"
	"culina/internal/scale"
	"culina/internal/store"
)

const maxWebBytes = 5 << 20

var (
	reJSONLD      = regexp.MustCompile(`(?is)<script[^>]+type=["']application/ld\+json["'][^>]*>(.*?)</script>`)
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style|noscript|svg|header|footer|nav)[^>]*>.*?</(script|style|noscript|svg|header|footer|nav)>`)
	reHTMLTag     = regexp.MustCompile(`(?s)<[^>]+>`)
	reWS          = regexp.MustCompile(`[ \t\r\f\v]+`)
	reBlankLines  = regexp.MustCompile(`\n{3,}`)
	reISODur      = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)
	reFirstNum    = regexp.MustCompile(`(\d+(?:\.\d+)?)`)
)

// ImportURL routes YouTube URLs to the YouTube extractor and other HTTP(S) URLs to the web recipe scraper.
func ImportURL(ctx context.Context, st *store.Store, cfg models.AppSettings, rawURL string) (models.ImportResult, error) {
	u, err := validateHTTPURL(rawURL)
	if err != nil {
		return models.ImportResult{}, err
	}
	if IsYouTubeURL(u) {
		return ImportYouTube(ctx, st, cfg, u.String())
	}
	return ImportWebURL(ctx, st, cfg, u.String())
}

func validateHTTPURL(rawURL string) (*url.URL, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, errors.New("URL is required")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("only http and https URLs are supported")
	}
	if u.Host == "" {
		return nil, errors.New("URL is missing a host")
	}
	return u, nil
}

func fetchBytes(ctx context.Context, targetURL string, limit int64) ([]byte, string, string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, "", "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	finalURL := targetURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return nil, "", finalURL, fmt.Errorf("HTTP %d: recipe page not found at %s", resp.StatusCode, finalURL)
	}
	if resp.StatusCode == http.StatusForbidden {
		return nil, "", finalURL, fmt.Errorf("HTTP 403: %s blocks automated fetching (open it in your browser and use Import -> Paste Text)", finalURL)
	}
	if resp.StatusCode >= 400 {
		return nil, "", finalURL, fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, finalURL)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, "", finalURL, err
	}
	return data, resp.Header.Get("Content-Type"), finalURL, nil
}

func downloadImageToStore(ctx context.Context, st *store.Store, slug, imgURL string) string {
	u, err := validateHTTPURL(imgURL)
	if err != nil {
		return ""
	}
	data, ct, _, err := fetchBytes(ctx, u.String(), 8<<20)
	if err != nil || len(data) == 0 {
		return ""
	}
	if !strings.HasPrefix(strings.ToLower(ct), "image/") {
		// Still allow common image URL extensions when CDNs omit Content-Type.
		lower := strings.ToLower(u.Path)
		switch {
		case strings.HasSuffix(lower, ".png"):
			ct = "image/png"
		case strings.HasSuffix(lower, ".webp"):
			ct = "image/webp"
		case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
			ct = "image/jpeg"
		default:
			return ""
		}
	}
	name, err := st.SaveImageFromBytes(slug, ct, data)
	if err != nil {
		return ""
	}
	return name
}

// ImportWebURL scrapes JSON-LD schema.org/Recipe data, falling back to AI text extraction.
func ImportWebURL(ctx context.Context, st *store.Store, cfg models.AppSettings, targetURL string) (models.ImportResult, error) {
	body, _, finalURL, err := fetchBytes(ctx, targetURL, maxWebBytes)
	if err != nil {
		return models.ImportResult{}, err
	}
	if finalU, perr := url.Parse(finalURL); perr == nil && IsYouTubeURL(finalU) {
		return ImportYouTube(ctx, st, cfg, finalURL)
	}
	pageHTML := string(body)
	if r, imgURL, ok := ParseJSONLDRecipe(pageHTML); ok {
		r.SourceURL = finalURL
		r.SourceType = "web"
		if imgURL != "" && st != nil {
			r.ImagePath = downloadImageToStore(ctx, st, r.Name, imgURL)
		}
		return models.ImportResult{
			Recipe:   r,
			Provider: "schema.org JSON-LD",
		}, nil
	}

	plain := stripHTMLToText(pageHTML)
	if plain == "" {
		return models.ImportResult{}, errors.New("could not find recipe data or readable text on that page")
	}
	if len(plain) > 25000 {
		plain = plain[:25000]
	}
	r, provider, err := ai.ExtractFromText(ctx, cfg, finalURL, plain)
	if err != nil {
		return models.ImportResult{}, err
	}
	r.SourceURL = finalURL
	r.SourceType = "web"
	return models.ImportResult{
		Recipe:   r,
		Provider: provider + " (page fallback)",
		Warnings: []string{"No schema.org Recipe metadata was found; extracted from page text."},
	}, nil
}

// ParseJSONLDRecipe scans HTML for a JSON-LD Recipe object.
func ParseJSONLDRecipe(pageHTML string) (models.Recipe, string, bool) {
	matches := reJSONLD.FindAllStringSubmatch(pageHTML, -1)
	for _, m := range matches {
		raw := strings.TrimSpace(html.UnescapeString(m[1]))
		if raw == "" {
			continue
		}
		var doc any
		if err := json.Unmarshal([]byte(raw), &doc); err != nil {
			continue
		}
		if obj := findRecipeNode(doc); obj != nil {
			r, img := mapJSONLDToRecipe(obj)
			if r.Name != "" {
				return r, img, true
			}
		}
	}
	return models.Recipe{}, "", false
}

func isRecipeType(t any) bool {
	switch v := t.(type) {
	case string:
		return strings.EqualFold(v, "Recipe") || strings.EqualFold(v, "https://schema.org/Recipe") || strings.EqualFold(v, "http://schema.org/Recipe")
	case []any:
		for _, item := range v {
			if isRecipeType(item) {
				return true
			}
		}
	}
	return false
}

func findRecipeNode(node any) map[string]any {
	switch v := node.(type) {
	case map[string]any:
		if isRecipeType(v["@type"]) {
			return v
		}
		if graph, ok := v["@graph"]; ok {
			if found := findRecipeNode(graph); found != nil {
				return found
			}
		}
	case []any:
		for _, item := range v {
			if found := findRecipeNode(item); found != nil {
				return found
			}
		}
	}
	return nil
}

func mapJSONLDToRecipe(obj map[string]any) (models.Recipe, string) {
	r := models.Recipe{
		Name:         cleanText(asString(obj["name"])),
		Description:  cleanText(asString(obj["description"])),
		PrepTime:     formatISODuration(asString(obj["prepTime"])),
		CookTime:     formatISODuration(asString(obj["cookTime"])),
		TotalTime:    formatISODuration(asString(obj["totalTime"])),
		Servings:     4,
		ServingsUnit: "servings",
		Categories:   asStringList(obj["recipeCategory"]),
		Tags:         parseKeywords(obj["keywords"]),
		Ingredients:  []models.Ingredient{},
		Steps:        []models.Step{},
	}

	if yieldStr := asFirstString(obj["recipeYield"]); yieldStr != "" {
		if m := reFirstNum.FindStringSubmatch(yieldStr); len(m) == 2 {
			if n, err := strconv.ParseFloat(m[1], 64); err == nil && n > 0 {
				r.Servings = n
			}
		}
	}

	for i, rawIng := range asStringList(obj["recipeIngredient"]) {
		rawIng = cleanText(rawIng)
		if rawIng == "" {
			continue
		}
		ing := scale.ParseIngredient(rawIng)
		ing.Position = i
		r.Ingredients = append(r.Ingredients, ing)
	}

	r.Steps = parseInstructions(obj["recipeInstructions"])
	for i := range r.Steps {
		r.Steps[i].Position = i
		if r.Steps[i].TimerMinutes <= 0 {
			r.Steps[i].TimerMinutes = scale.DetectTimerMinutes(r.Steps[i].Instruction)
		}
	}

	imgURL := extractImageURL(obj["image"])
	return r, imgURL
}

func parseInstructions(v any) []models.Step {
	var out []models.Step
	switch val := v.(type) {
	case string:
		for _, line := range strings.Split(cleanText(val), "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				out = append(out, models.Step{Instruction: line})
			}
		}
	case []any:
		for _, item := range val {
			switch it := item.(type) {
			case string:
				t := cleanText(it)
				if t != "" {
					out = append(out, models.Step{Instruction: t})
				}
			case map[string]any:
				typ := strings.ToLower(asString(it["@type"]))
				if typ == "howtosection" {
					secName := cleanText(asString(it["name"]))
					sub := parseInstructions(it["itemListElement"])
					for i := range sub {
						sub[i].Section = secName
					}
					out = append(out, sub...)
					continue
				}
				text := cleanText(asString(it["text"]))
				if text == "" {
					text = cleanText(asString(it["name"]))
				}
				if text != "" {
					out = append(out, models.Step{
						Title:       cleanText(asString(it["name"])),
						Instruction: text,
					})
				}
			}
		}
	}
	return out
}

func formatISODuration(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	m := reISODur.FindStringSubmatch(s)
	if len(m) == 0 {
		return s
	}
	days, _ := strconv.Atoi(m[1])
	hours, _ := strconv.Atoi(m[2])
	mins, _ := strconv.Atoi(m[3])
	hours += days * 24
	var parts []string
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%d hr", hours))
	}
	if mins > 0 {
		parts = append(parts, fmt.Sprintf("%d min", mins))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " ")
}

func extractImageURL(v any) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case []any:
		for _, item := range val {
			if u := extractImageURL(item); u != "" {
				return u
			}
		}
	case map[string]any:
		if u := asString(val["url"]); u != "" {
			return strings.TrimSpace(u)
		}
		if u := asString(val["contentUrl"]); u != "" {
			return strings.TrimSpace(u)
		}
	}
	return ""
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if n, ok := v.(float64); ok {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return ""
}

func asFirstString(v any) string {
	if s := asString(v); s != "" {
		return s
	}
	if arr, ok := v.([]any); ok && len(arr) > 0 {
		return asString(arr[0])
	}
	return ""
}

func asStringList(v any) []string {
	var out []string
	switch val := v.(type) {
	case string:
		if s := cleanText(val); s != "" {
			out = append(out, s)
		}
	case []any:
		for _, item := range val {
			if s := cleanText(asString(item)); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func parseKeywords(v any) []string {
	var out []string
	for _, entry := range asStringList(v) {
		for _, part := range strings.Split(entry, ",") {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func cleanText(s string) string {
	s = html.UnescapeString(s)
	s = reHTMLTag.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(reWS.ReplaceAllString(lines[i], " "))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func stripHTMLToText(pageHTML string) string {
	s := reScriptStyle.ReplaceAllString(pageHTML, " ")
	s = reHTMLTag.ReplaceAllString(s, "\n")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\r", "")
	lines := strings.Split(s, "\n")
	var kept []string
	for _, line := range lines {
		line = strings.TrimSpace(reWS.ReplaceAllString(line, " "))
		if line != "" {
			kept = append(kept, line)
		}
	}
	return strings.TrimSpace(reBlankLines.ReplaceAllString(strings.Join(kept, "\n"), "\n\n"))
}
