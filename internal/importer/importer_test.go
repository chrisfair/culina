package importer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"culina/internal/models"
	"culina/internal/store"
)

func writeScript(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatalf("writeScript: %v", err)
	}
	return p
}

func TestValidateHTTPURL(t *testing.T) {
	if _, err := validateHTTPURL(""); err == nil {
		t.Fatalf("expected empty URL error")
	}
	if _, err := validateHTTPURL("file:///etc/passwd"); err == nil {
		t.Fatalf("expected scheme error")
	}
	if _, err := validateHTTPURL("https://"); err == nil {
		t.Fatalf("expected missing host error")
	}
	if _, err := validateHTTPURL("http://[::1"); err == nil {
		t.Fatalf("expected parse error")
	}
	if u, err := validateHTTPURL("https://example.com/r"); err != nil || u.Host != "example.com" {
		t.Fatalf("expected valid URL, got %v err=%v", u, err)
	}
}

func TestParseJSONLDRecipeVariants(t *testing.T) {
	page := `<html><head>
	<script type="application/ld+json">{bad json}</script>
	<script type="application/ld+json">
	[{
		"@context": "https://schema.org",
		"@type": "Recipe",
		"name": "Pan Seared Salmon",
		"description": "Crispy skin salmon.",
		"prepTime": "PT10M",
		"cookTime": "PT1H12M",
		"totalTime": "25 minutes",
		"recipeYield": 4,
		"recipeCategory": ["Dinner"],
		"keywords": "salmon, quick",
		"image": {"@type": "ImageObject", "contentUrl": "https://example.com/salmon.jpg"},
		"recipeIngredient": ["1 1/2 lb salmon fillets", "", "1 tbsp olive oil"],
		"recipeInstructions": [
			{"@type": "HowToSection", "name": "Fish", "itemListElement": [
				"Pat dry.",
				{"@type": "HowToStep", "name": "Sear skin-side down for 6 minutes."}
			]}
		]
	}]
	</script></head><body></body></html>`

	r, img, ok := ParseJSONLDRecipe(page)
	if !ok {
		t.Fatalf("expected recipe match")
	}
	if r.Name != "Pan Seared Salmon" || r.PrepTime != "10 min" || r.CookTime != "1 hr 12 min" || r.TotalTime != "25 minutes" {
		t.Fatalf("unexpected recipe metadata: %+v", r)
	}
	if img != "https://example.com/salmon.jpg" {
		t.Fatalf("unexpected image: %q", img)
	}
	if len(r.Ingredients) != 2 || len(r.Steps) != 2 || r.Steps[1].TimerMinutes != 6 || r.Steps[0].Section != "Fish" {
		t.Fatalf("unexpected parsed body: %+v", r)
	}

	// String instructions + image URL object + @type array + image array.
	page2 := `<script type="application/ld+json">{"@graph":[{"@type":["Thing","Recipe"],"name":"Toast","image":["","https://example.com/t.png"],"recipeYield":["2 slices"],"recipeInstructions":"Toast bread.\nButter it."}]}</script>`
	r2, img2, ok := ParseJSONLDRecipe(page2)
	if !ok || r2.Servings != 2 || len(r2.Steps) != 2 || img2 != "https://example.com/t.png" {
		t.Fatalf("unexpected page2 parse: %+v %q %v", r2, img2, ok)
	}
	if _, _, ok := ParseJSONLDRecipe(`<script type="application/ld+json">{"@type":"Article"}</script>`); ok {
		t.Fatalf("expected no match for Article")
	}
	if formatISODuration("PT0S") != "" || formatISODuration("") != "" {
		t.Fatalf("unexpected zero duration")
	}
	if extractImageURL(123) != "" || asString(123) != "" || asFirstString([]any{}) != "" {
		t.Fatalf("expected empty fallback values")
	}
	if isRecipeType(42) {
		t.Fatalf("expected false for non-string/slice @type")
	}
	if _, _, _, err := fetchBytes(context.Background(), "http://[::1", 1024); err == nil {
		t.Fatalf("expected fetchBytes URL error")
	}
}

func TestImportWebURLAndFallback(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	dir := t.TempDir()
	fakeAgy := writeScript(t, dir, "agy", `printf '{"status":"SUCCESS","structured_output":{"name":"Fallback Stew","servings":4,"ingredients":[{"raw_text":"2 carrots","item":"carrots"}],"steps":[{"instruction":"Simmer 20 minutes."}]}}'`)

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/recipe":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<script type="application/ld+json">{"@type":"Recipe","name":"Test Pie","image":"` + srvURL + `/img.webp","recipeIngredient":["2 apples"],"recipeInstructions":[{"@type":"HowToStep","text":"Bake 30 minutes."}]}</script>`))
		case "/img.webp":
			// Omit Content-Type to exercise extension fallback.
			_, _ = w.Write([]byte("fakewebp"))
		case "/img.png":
			_, _ = w.Write([]byte("fakepng"))
		case "/img.jpg":
			_, _ = w.Write([]byte("fakejpg"))
		case "/img.txt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("notanimage"))
		case "/plain":
			_, _ = w.Write([]byte(`<html><script>bad()</script><body><p>Boil 2 carrots for 15 minutes.</p></body></html>`))
		case "/empty":
			_, _ = w.Write([]byte(`<html><script>only script</script></html>`))
		case "/forbidden":
			w.WriteHeader(http.StatusForbidden)
		case "/servererr":
			w.WriteHeader(http.StatusInternalServerError)
		case "/to-yt":
			http.Redirect(w, r, "https://www.youtube.com/watch?v=redir1", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	// Structured JSON-LD recipe + image download.
	res, err := ImportURL(ctx, st, models.AppSettings{}, srvURL+"/recipe")
	if err != nil || res.Recipe.Name != "Test Pie" || res.Recipe.ImagePath == "" {
		t.Fatalf("ImportURL json-ld: %+v err=%v", res, err)
	}
	if downloadImageToStore(ctx, st, "p", srvURL+"/img.png") == "" || downloadImageToStore(ctx, st, "j", srvURL+"/img.jpg") == "" {
		t.Fatalf("expected extension fallback image saves")
	}
	if downloadImageToStore(ctx, st, "bad", srvURL+"/img.txt") != "" || downloadImageToStore(ctx, st, "404", srvURL+"/missing") != "" {
		t.Fatalf("expected empty image path on invalid/404")
	}

	// Plain HTML page falls back to AI extraction.
	res2, err := ImportWebURL(ctx, st, models.AppSettings{AgyPath: fakeAgy}, srvURL+"/plain")
	if err != nil || res2.Recipe.Name != "Fallback Stew" || len(res2.Warnings) == 0 {
		t.Fatalf("ImportWebURL fallback: %+v err=%v", res2, err)
	}
	if _, err := ImportWebURL(ctx, st, models.AppSettings{AgyPath: fakeAgy}, srvURL+"/empty"); err == nil {
		t.Fatalf("expected empty text error")
	}
	if _, err := ImportWebURL(ctx, st, models.AppSettings{}, srvURL+"/404"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected friendly 404 error, got %v", err)
	}
	if _, err := ImportWebURL(ctx, st, models.AppSettings{}, srvURL+"/forbidden"); err == nil || !strings.Contains(err.Error(), "Paste Text") {
		t.Fatalf("expected friendly 403 error, got %v", err)
	}
	if _, err := ImportWebURL(ctx, st, models.AppSettings{}, srvURL+"/servererr"); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("expected HTTP 500 error, got %v", err)
	}
	if _, err := ImportURL(ctx, st, models.AppSettings{}, "ftp://bad"); err == nil {
		t.Fatalf("expected scheme error")
	}

	// Redirect to YouTube delegates to ImportYouTube (verify missing yt-dlp error).
	origClient := http.DefaultClient
	defer func() { http.DefaultClient = origClient }()
	t.Setenv("PATH", t.TempDir())
	http.DefaultClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Hostname() == "www.youtube.com" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       http.NoBody,
					Request:    req,
				}, nil
			}
			return http.DefaultTransport.RoundTrip(req)
		}),
	}
	if _, err := ImportWebURL(ctx, st, models.AppSettings{AgyPath: fakeAgy}, srvURL+"/to-yt"); err == nil || !strings.Contains(err.Error(), "yt-dlp not found") {
		t.Fatalf("expected redirect to YouTube to hit ImportYouTube, got %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestImportYouTube(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	// Missing yt-dlp.
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	if _, err := ImportYouTube(ctx, st, models.AppSettings{}, "https://youtu.be/abc"); err == nil {
		t.Fatalf("expected missing yt-dlp error")
	}

	thumbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("thumbdata"))
	}))
	defer thumbSrv.Close()

	binDir := t.TempDir()
	fakeAgy := writeScript(t, binDir, "agy", `printf '{"status":"SUCCESS","structured_output":{"name":"YT Pasta","servings":4,"ingredients":[{"raw_text":"1 lb pasta","item":"pasta"}],"steps":[{"instruction":"Boil 8 minutes."}]}}'`)
	_ = writeScript(t, binDir, "yt-dlp", `
prev=""
out_tmpl=""
for arg in "$@"; do
  if [ "$prev" = "-o" ]; then out_tmpl="$arg"; fi
  prev="$arg"
done
dir="${out_tmpl%/*}"
printf 'WEBVTT\n\n00:00:00.000 --> 00:00:02.000\nBoil pasta.\n' > "$dir/video.en.vtt"
printf '{"title":"Pasta","uploader":"Chef","description":"Easy pasta","thumbnail":"`+thumbSrv.URL+`","duration":120,"chapters":[{"start_time":0,"title":"Intro"}]}'
`)
	t.Setenv("PATH", binDir)
	if got := readBestSubtitle(t.TempDir()); got != "" {
		t.Fatalf("expected empty subtitle on empty dir, got %q", got)
	}
	subDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(subDir, "video.en.vtt"), []byte("WEBVTT\n\n00:00:00.000 --> 00:00:02.000\nStir well.\n"), 0o644)
	if got := readBestSubtitle(subDir); !strings.Contains(got, "Stir well.") {
		t.Fatalf("expected subtitle text, got %q", got)
	}

	res, err := ImportURL(ctx, st, models.AppSettings{AgyPath: fakeAgy}, "https://www.youtube.com/watch?v=abc")
	if err != nil || res.Recipe.Name != "YT Pasta" || res.Recipe.SourceType != "youtube" || res.Recipe.YoutubeChannel != "Chef" || res.Recipe.ImagePath == "" {
		t.Fatalf("ImportYouTube: %+v err=%v", res, err)
	}

	// Empty description & no subtitles produces warning.
	_ = writeScript(t, binDir, "yt-dlp", `printf '{"title":"Empty","uploader":"","description":"","thumbnail":"","duration":10}'`)
	res, err = ImportYouTube(ctx, st, models.AppSettings{AgyPath: fakeAgy}, "https://youtu.be/empty")
	if err != nil || len(res.Warnings) == 0 {
		t.Fatalf("expected warning for missing subs/description, got %+v err=%v", res, err)
	}

	// Invalid metadata JSON error.
	_ = writeScript(t, binDir, "yt-dlp", `printf 'not-json'`)
	if _, err := ImportYouTube(ctx, st, models.AppSettings{AgyPath: fakeAgy}, "https://youtu.be/badjson"); err == nil {
		t.Fatalf("expected metadata parse error")
	}

	// yt-dlp failure error.
	_ = writeScript(t, binDir, "yt-dlp", `echo "boom" >&2; exit 1`)
	if _, err := ImportYouTube(ctx, st, models.AppSettings{AgyPath: fakeAgy}, "https://youtu.be/fail"); err == nil {
		t.Fatalf("expected yt-dlp failure error")
	}
}

func TestIsYouTubeURL(t *testing.T) {
	u1, _ := url.Parse("https://www.youtube.com/watch?v=dQw4w9WgXcQ")
	u2, _ := url.Parse("https://youtu.be/abc123")
	u3, _ := url.Parse("https://www.youtube.com/shorts/xyz789")
	u4, _ := url.Parse("https://seriouseats.com/recipe")
	if IsYouTubeURL(nil) || !IsYouTubeURL(u1) || !IsYouTubeURL(u2) || !IsYouTubeURL(u3) || IsYouTubeURL(u4) {
		t.Fatalf("IsYouTubeURL mismatch")
	}
}

func TestCleanSubtitles(t *testing.T) {
	raw := `WEBVTT
Kind: captions
Language: en

1
00:00:00.000 --> 00:00:02.000
Hello <c>everyone</c>

2
00:00:02.000 --> 00:00:04.000
Hello everyone
everyone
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
