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
