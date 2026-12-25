package importer

import (
	"net/url"
	"strings"
	"testing"
)

func TestParseJSONLDRecipe(t *testing.T) {
	page := `<html><head>
	<script type="application/ld+json">
	{
		"@context": "https://schema.org",
		"@graph": [
			{"@type": "WebSite", "name": "Test"},
			{
				"@type": ["Recipe"],
				"name": "Pan Seared Salmon",
				"description": "Crispy skin salmon.",
				"prepTime": "PT10M",
				"cookTime": "PT12M",
				"recipeYield": ["4 servings"],
				"recipeCategory": "Dinner",
				"keywords": "salmon, quick, weeknight",
				"image": ["https://example.com/salmon.jpg"],
				"recipeIngredient": ["1 1/2 lb salmon fillets", "1 tbsp olive oil"],
				"recipeInstructions": [
					{"@type": "HowToStep", "text": "Sear skin-side down for 6 minutes."}
				]
			}
		]
	}
	</script></head><body></body></html>`

	r, img, ok := ParseJSONLDRecipe(page)
	if !ok {
		t.Fatalf("expected recipe match")
	}
	if r.Name != "Pan Seared Salmon" || r.PrepTime != "10 min" || r.CookTime != "12 min" {
		t.Fatalf("unexpected recipe metadata: %+v", r)
	}
	if img != "https://example.com/salmon.jpg" {
		t.Fatalf("unexpected image: %q", img)
	}
	if len(r.Ingredients) != 2 || len(r.Steps) != 1 || r.Steps[0].TimerMinutes != 6 {
		t.Fatalf("unexpected parsed body: %+v", r)
	}
}

func TestIsYouTubeURL(t *testing.T) {
	u1, _ := url.Parse("https://www.youtube.com/watch?v=dQw4w9WgXcQ")
	u2, _ := url.Parse("https://youtu.be/abc123")
	u3, _ := url.Parse("https://www.youtube.com/shorts/xyz789")
	u4, _ := url.Parse("https://seriouseats.com/recipe")
	if !IsYouTubeURL(u1) || !IsYouTubeURL(u2) || !IsYouTubeURL(u3) || IsYouTubeURL(u4) {
		t.Fatalf("IsYouTubeURL mismatch")
	}
}

func TestCleanSubtitles(t *testing.T) {
	raw := `WEBVTT
Kind: captions
Language: en

00:00:00.000 --> 00:00:02.000
Hello <c>everyone</c>

00:00:02.000 --> 00:00:04.000
Hello everyone
today we make soup.
`
	got := CleanSubtitles(raw)
	if !strings.Contains(got, "Hello everyone") || !strings.Contains(got, "today we make soup.") {
		t.Fatalf("unexpected cleaned subtitles: %q", got)
	}
	if strings.Contains(got, "WEBVTT") || strings.Contains(got, "-->") || strings.Contains(got, "<c>") {
		t.Fatalf("leftover markup in subtitles: %q", got)
	}
}
