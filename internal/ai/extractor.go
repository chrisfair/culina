package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"culina/internal/models"
	"culina/internal/scale"
)

const recipeJSONSchema = `{
  "type": "object",
  "properties": {
    "name": { "type": "string" },
    "description": { "type": "string" },
    "servings": { "type": "number" },
    "servings_unit": { "type": "string" },
    "prep_time": { "type": "string" },
    "cook_time": { "type": "string" },
    "total_time": { "type": "string" },
    "categories": { "type": "array", "items": { "type": "string" } },
    "tags": { "type": "array", "items": { "type": "string" } },
    "notes": { "type": "string" },
    "ingredients": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "section": { "type": "string" },
          "raw_text": { "type": "string" },
          "quantity": { "type": "number" },
          "unit": { "type": "string" },
          "item": { "type": "string" },
          "note": { "type": "string" }
        },
        "required": ["raw_text", "item"]
      }
    },
    "steps": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "section": { "type": "string" },
          "title": { "type": "string" },
          "instruction": { "type": "string" },
          "timer_minutes": { "type": "integer" }
        },
        "required": ["instruction"]
      }
    }
  },
  "required": ["name", "ingredients", "steps"]
}`

type extractedPayload struct {
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Servings     float64  `json:"servings"`
	ServingsUnit string   `json:"servings_unit"`
	PrepTime     string   `json:"prep_time"`
	CookTime     string   `json:"cook_time"`
	TotalTime    string   `json:"total_time"`
	Categories   []string `json:"categories"`
	Tags         []string `json:"tags"`
	Notes        string   `json:"notes"`
	Ingredients  []struct {
		Section  string   `json:"section"`
		RawText  string   `json:"raw_text"`
		Quantity *float64 `json:"quantity"`
		Unit     string   `json:"unit"`
		Item     string   `json:"item"`
		Note     string   `json:"note"`
	} `json:"ingredients"`
	Steps []struct {
		Section      string `json:"section"`
		Title        string `json:"title"`
		Instruction  string `json:"instruction"`
		TimerMinutes int    `json:"timer_minutes"`
	} `json:"steps"`
}

func (p extractedPayload) toRecipe() models.Recipe {
	r := models.Recipe{
		Name:         strings.TrimSpace(p.Name),
		Description:  strings.TrimSpace(p.Description),
		Servings:     p.Servings,
		ServingsUnit: strings.TrimSpace(p.ServingsUnit),
		PrepTime:     strings.TrimSpace(p.PrepTime),
		CookTime:     strings.TrimSpace(p.CookTime),
		TotalTime:    strings.TrimSpace(p.TotalTime),
		Categories:   p.Categories,
		Tags:         p.Tags,
		Notes:        strings.TrimSpace(p.Notes),
		Ingredients:  []models.Ingredient{},
		Steps:        []models.Step{},
	}
	if r.Servings <= 0 {
		r.Servings = 4
	}
	if r.ServingsUnit == "" {
		r.ServingsUnit = "servings"
	}
	for i, ing := range p.Ingredients {
		item := strings.TrimSpace(ing.Item)
		raw := strings.TrimSpace(ing.RawText)
		if raw == "" && item == "" {
			continue
		}
		var qty *float64
		if ing.Quantity != nil && *ing.Quantity > 0 {
			v := *ing.Quantity
			qty = &v
		}
		parsed := scale.ParseIngredient(raw)
		if qty == nil {
			qty = parsed.Quantity
		}
		unit := scale.NormalizeUnit(ing.Unit)
		if unit == "" {
			unit = parsed.Unit
		}
		if item == "" {
			item = parsed.Item
		}
		note := strings.TrimSpace(ing.Note)
		if note == "" {
			note = parsed.Note
		}
		r.Ingredients = append(r.Ingredients, models.Ingredient{
			Position: i,
			Section:  strings.TrimSpace(ing.Section),
			RawText:  raw,
			Quantity: qty,
			Unit:     unit,
			Item:     item,
			Note:     note,
		})
	}
	for i, st := range p.Steps {
		instr := strings.TrimSpace(st.Instruction)
		if instr == "" {
			continue
		}
		tm := st.TimerMinutes
		if tm <= 0 {
			tm = scale.DetectTimerMinutes(instr)
		}
		r.Steps = append(r.Steps, models.Step{
			Position:     i,
			Section:      strings.TrimSpace(st.Section),
			Title:        strings.TrimSpace(st.Title),
			Instruction:  instr,
			TimerMinutes: tm,
		})
	}
	return r
}

// ResolveAgyPath locates the official Antigravity CLI binary.
func ResolveAgyPath(configured string) (string, bool) {
	if configured = strings.TrimSpace(configured); configured != "" {
		if st, err := os.Stat(configured); err == nil && !st.IsDir() {
			return configured, true
		}
	}
	if p, err := exec.LookPath("agy"); err == nil {
		return p, true
	}
	var cands []string
	if home, err := os.UserHomeDir(); err == nil {
		cands = append(cands,
			filepath.Join(home, ".local", "bin", "agy"),
			filepath.Join(home, ".local", "bin", "agy.exe"),
		)
	}
	cands = append(cands, "/opt/homebrew/bin/agy", "/usr/local/bin/agy")
	for _, cand := range cands {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand, true
		}
	}
	return "", false
}

// ResolveYtDlpPath locates yt-dlp.
func ResolveYtDlpPath() (string, bool) {
	if p, err := exec.LookPath("yt-dlp"); err == nil {
		return p, true
	}
	for _, cand := range []string{"/opt/homebrew/bin/yt-dlp", "/usr/local/bin/yt-dlp"} {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand, true
		}
	}
	return "", false
}

func runVersion(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > 0 {
		return strings.TrimSpace(lines[0])
	}
	return ""
}

// CheckTools reports whether agy and yt-dlp are available locally.
func CheckTools(cfg models.AppSettings) models.ToolStatus {
	st := models.ToolStatus{
		Agy:   models.ToolInfo{Name: "agy"},
		YtDlp: models.ToolInfo{Name: "yt-dlp"},
	}
	if p, ok := ResolveAgyPath(cfg.AgyPath); ok {
		st.Agy.Found = true
		st.Agy.Path = p
		st.Agy.Version = runVersion(p)
	} else {
		st.Agy.Hint = "Install Antigravity CLI (agy) and run it once to sign in, or switch to a Gemini API key."
	}
	if p, ok := ResolveYtDlpPath(); ok {
		st.YtDlp.Found = true
		st.YtDlp.Path = p
		st.YtDlp.Version = runVersion(p)
	} else {
		st.YtDlp.Hint = "Install yt-dlp (pacman -S yt-dlp) to pull YouTube metadata, thumbnails, and captions."
	}
	return st
}

// ExtractFromText extracts a structured recipe from raw text using the configured AI provider.
func ExtractFromText(ctx context.Context, cfg models.AppSettings, sourceLabel, text string) (models.Recipe, string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return models.Recipe{}, "", errors.New("no text provided for extraction")
	}
	if len(text) > 36000 {
		text = text[:36000]
	}
	prompt := buildPrompt(sourceLabel, text)
	if cfg.AIProvider == "gemini_api" && strings.TrimSpace(cfg.GeminiAPIKey) != "" {
		r, err := callGeminiAPI(ctx, cfg, prompt, "")
		return r, "Gemini API (" + cfg.GeminiModel + ")", err
	}
	r, err := callAgyCLI(ctx, cfg, prompt)
	return r, "Antigravity CLI (agy)", err
}

// ExtractFromYouTube extracts a structured recipe from a YouTube video using Gemini direct video or transcript.
func ExtractFromYouTube(ctx context.Context, cfg models.AppSettings, youtubeURL, title, channel, description, chapters, transcript string) (models.Recipe, string, error) {
	var contextBuf strings.Builder
	if title != "" {
		fmt.Fprintf(&contextBuf, "Video title: %s\n", title)
	}
	if channel != "" {
		fmt.Fprintf(&contextBuf, "Channel: %s\n", channel)
	}
	if chapters != "" {
		fmt.Fprintf(&contextBuf, "\nChapters:\n%s\n", chapters)
	}
	if description != "" {
		desc := description
		if len(desc) > 8000 {
			desc = desc[:8000]
		}
		fmt.Fprintf(&contextBuf, "\nVideo description:\n%s\n", desc)
	}
	if transcript != "" {
		tr := transcript
		if len(tr) > 26000 {
			tr = tr[:26000]
		}
		fmt.Fprintf(&contextBuf, "\nTranscript:\n%s\n", tr)
	}

	prompt := buildPrompt("YouTube cooking video ("+youtubeURL+")", contextBuf.String())

	if cfg.AIProvider == "gemini_api" && strings.TrimSpace(cfg.GeminiAPIKey) != "" {
		if cfg.GeminiDirectVideo && youtubeURL != "" {
			if r, err := callGeminiAPI(ctx, cfg, prompt, youtubeURL); err == nil {
				return r, "Gemini API direct video (" + cfg.GeminiModel + ")", nil
			}
		}
		r, err := callGeminiAPI(ctx, cfg, prompt, "")
		return r, "Gemini API transcript (" + cfg.GeminiModel + ")", err
	}

	r, err := callAgyCLI(ctx, cfg, prompt)
	return r, "Antigravity CLI (agy)", err
}

func buildPrompt(sourceLabel, content string) string {
	return fmt.Sprintf(`Extract a complete, practical cooking recipe from the source below.
Rules:
- Do not use any tools or read/write local files. Only analyze the text included in this prompt.
- Preserve exact measurements when stated; estimate only if clearly implied, and put caveats in the ingredient note or recipe notes.
- Give each ingredient a clean raw_text, numeric quantity (omit if unmeasured like "salt to taste"), short unit (tsp, tbsp, cup, oz, lb, g, ml, clove, etc.), item name, and optional note.
- Break instructions into clear numbered steps. Set timer_minutes when a step states a wait/cook time.
- Suggest 1-2 short categories (e.g., Dinner, Baking, Soup, Dessert) and 2-5 concise tags.

Source: %s

---
%s
---`, sourceLabel, content)
}

type agyEnvelope struct {
	Status           string          `json:"status"`
	Response         string          `json:"response"`
	Error            string          `json:"error"`
	StructuredOutput json.RawMessage `json:"structured_output"`
}

func callAgyCLI(ctx context.Context, cfg models.AppSettings, prompt string) (models.Recipe, error) {
	agyBin, ok := ResolveAgyPath(cfg.AgyPath)
	if !ok {
		return models.Recipe{}, errors.New("agy CLI not found. Install Antigravity CLI and run 'agy' once to sign in, or configure a Gemini API key in Settings")
	}

	schemaFile, err := os.CreateTemp("", "culina-schema-*.json")
	if err != nil {
		return models.Recipe{}, err
	}
	schemaPath := schemaFile.Name()
	defer func() { _ = os.Remove(schemaPath) }()
	if _, err := schemaFile.WriteString(recipeJSONSchema); err != nil {
		_ = schemaFile.Close()
		return models.Recipe{}, err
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
			return models.Recipe{}, errors.New("Antigravity CLI is not signed in. Run 'agy' once in a terminal to sign in with Google, or configure a Gemini API key in Settings")
		}
		if errText == "" {
			errText = err.Error()
		}
		return models.Recipe{}, fmt.Errorf("agy failed: %s", errText)
	}

	return parseAgyOutput(stdout.Bytes())
}

func parseAgyOutput(raw []byte) (models.Recipe, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return models.Recipe{}, errors.New("agy returned empty output")
	}
	var env agyEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return models.Recipe{}, fmt.Errorf("invalid agy JSON envelope: %w", err)
	}
	if env.Status != "" && env.Status != "SUCCESS" {
		msg := strings.TrimSpace(env.Error)
		if msg == "" {
			msg = env.Status
		}
		if strings.Contains(strings.ToLower(msg), "auth") {
			return models.Recipe{}, errors.New("Antigravity CLI requires authentication. Run 'agy' once in a terminal to sign in with Google, or use a Gemini API key in Settings")
		}
		return models.Recipe{}, fmt.Errorf("agy error: %s", msg)
	}

	if len(env.StructuredOutput) > 0 && string(env.StructuredOutput) != "null" {
		var p extractedPayload
		if err := json.Unmarshal(env.StructuredOutput, &p); err == nil && p.Name != "" {
			return p.toRecipe(), nil
		}
	}
	return parseRecipeJSON(env.Response)
}

func parseRecipeJSON(raw string) (models.Recipe, error) {
	s := strings.TrimSpace(raw)
	if start := strings.IndexByte(s, '{'); start >= 0 {
		if end := strings.LastIndexByte(s, '}'); end > start {
			s = s[start : end+1]
		}
	}
	var p extractedPayload
	if err := json.Unmarshal([]byte(s), &p); err != nil {
		return models.Recipe{}, fmt.Errorf("failed to parse extracted recipe JSON: %w", err)
	}
	if strings.TrimSpace(p.Name) == "" {
		return models.Recipe{}, errors.New("extracted recipe is missing a title")
	}
	return p.toRecipe(), nil
}

var geminiEndpointBase = "https://generativelanguage.googleapis.com/v1beta/models"

func callGeminiAPI(ctx context.Context, cfg models.AppSettings, prompt, youtubeURL string) (models.Recipe, error) {
	model := strings.TrimSpace(cfg.GeminiModel)
	if model == "" {
		model = "gemini-2.5-flash"
	}
	parts := []map[string]any{}
	if youtubeURL != "" {
		parts = append(parts, map[string]any{
			"fileData": map[string]any{
				"fileUri": youtubeURL,
			},
		})
	}
	parts = append(parts, map[string]any{
		"text": prompt + "\n\nRespond ONLY with JSON matching this schema:\n" + recipeJSONSchema,
	})

	reqBody := map[string]any{
		"contents": []map[string]any{
			{"parts": parts},
		},
		"generationConfig": map[string]any{
			"responseMimeType": "application/json",
		},
	}
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return models.Recipe{}, err
	}

	endpoint := fmt.Sprintf("%s/%s:generateContent?key=%s", geminiEndpointBase, model, cfg.GeminiAPIKey)
	runCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(runCtx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return models.Recipe{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return models.Recipe{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	respData, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return models.Recipe{}, err
	}
	if resp.StatusCode >= 400 {
		return models.Recipe{}, fmt.Errorf("Gemini API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respData)))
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
		return models.Recipe{}, fmt.Errorf("invalid Gemini response: %w", err)
	}
	if len(gResp.Candidates) == 0 || len(gResp.Candidates[0].Content.Parts) == 0 {
		return models.Recipe{}, errors.New("Gemini API returned no content")
	}
	return parseRecipeJSON(gResp.Candidates[0].Content.Parts[0].Text)
}
