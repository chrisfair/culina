package ai

import "testing"

func TestParseAgyOutputStructured(t *testing.T) {
	envelope := []byte(`{
		"status": "SUCCESS",
		"response": "{}",
		"structured_output": {
			"name": "Simple Toast",
			"servings": 2,
			"ingredients": [{"raw_text": "2 slices sourdough bread", "item": "sourdough bread", "quantity": 2, "unit": "slices"}],
			"steps": [{"instruction": "Toast for 3 minutes."}]
		}
	}`)
	r, err := parseAgyOutput(envelope)
	if err != nil {
		t.Fatalf("parseAgyOutput: %v", err)
	}
	if r.Name != "Simple Toast" || r.Servings != 2 || len(r.Ingredients) != 1 || r.Ingredients[0].Unit != "slice" {
		t.Fatalf("unexpected recipe: %+v", r)
	}
	if r.Steps[0].TimerMinutes != 3 {
		t.Fatalf("expected timer 3, got %d", r.Steps[0].TimerMinutes)
	}
}

func TestParseAgyOutputAuthError(t *testing.T) {
	envelope := []byte(`{"status":"FAILED","error":"authentication required"}`)
	if _, err := parseAgyOutput(envelope); err == nil {
		t.Fatalf("expected auth error")
	}
}

func TestParseAndSanitizeWebSearch(t *testing.T) {
	envelope := []byte(`{
		"status": "SUCCESS",
		"response": "",
		"structured_output": {
			"results": [
				{
					"title": "Bad Scheme",
					"url": "javascript:alert(1)",
					"summary": "Should be filtered out."
				},
				{
					"title": "Lemon Garlic Chicken",
					"url": "https://www.youtube.com/watch?v=abc123",
					"summary": "One-pan skillet meal.",
					"matched_ingredients": ["chicken", "garlic"]
				},
				{
					"title": "Duplicate Lemon Garlic Chicken",
					"url": "https://www.youtube.com/watch?v=abc123",
					"summary": "Duplicate URL should be removed."
				},
				{
					"title": "Simple Rice Bowl",
					"url": "https://example.com/rice-bowl",
					"summary": "Quick weeknight bowl."
				}
			]
		}
	}`)
	raw, err := parseAgyWebSearchOutput(envelope)
	if err != nil {
		t.Fatalf("parseAgyWebSearchOutput: %v", err)
	}
	got := sanitizeWebResults(raw, 6)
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
