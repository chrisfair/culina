package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"culina/internal/ai"
	"culina/internal/models"
	"culina/internal/store"
)

var (
	reSubTag       = regexp.MustCompile(`<[^>]+>`)
	reSubTimestamp = regexp.MustCompile(`^\d{2}:\d{2}(?::\d{2})?[.,]\d{3}\s*-->`)
	reSubIndex     = regexp.MustCompile(`^\d+$`)
)

// IsYouTubeURL reports whether u points to a YouTube video or Short.
func IsYouTubeURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	host = strings.TrimPrefix(host, "www.")
	host = strings.TrimPrefix(host, "m.")
	return host == "youtube.com" || host == "youtu.be" || host == "youtube-nocookie.com"
}

type ytDlpMeta struct {
	Title       string `json:"title"`
	Uploader    string `json:"uploader"`
	Channel     string `json:"channel"`
	Description string `json:"description"`
	Thumbnail   string `json:"thumbnail"`
	Duration    int    `json:"duration"`
	Chapters    []struct {
		StartTime float64 `json:"start_time"`
		Title     string  `json:"title"`
	} `json:"chapters"`
}

// ImportYouTube fetches metadata, thumbnail, and subtitles via yt-dlp, then extracts a recipe via AI.
func ImportYouTube(ctx context.Context, st *store.Store, cfg models.AppSettings, youtubeURL string) (models.ImportResult, error) {
	ytBin, ok := ai.ResolveYtDlpPath()
	if !ok {
		return models.ImportResult{}, errors.New("yt-dlp not found. Install it (sudo pacman -S yt-dlp) to import YouTube recipes")
	}

	tmpDir, err := os.MkdirTemp("", "culina-yt-*")
	if err != nil {
		return models.ImportResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	runCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	args := []string{
		"--dump-single-json",
		"--skip-download",
		"--write-subs",
		"--write-auto-subs",
		"--sub-langs", "en.*,en",
		"--sub-format", "vtt/srt/best",
		"--no-playlist",
		"--no-warnings",
		"-o", filepath.Join(tmpDir, "video.%(ext)s"),
		youtubeURL,
	}
	cmd := exec.CommandContext(runCtx, ytBin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return models.ImportResult{}, fmt.Errorf("yt-dlp failed: %s", msg)
	}

	var meta ytDlpMeta
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &meta); err != nil {
		return models.ImportResult{}, fmt.Errorf("failed to parse yt-dlp metadata: %w", err)
	}

	transcript := readBestSubtitle(tmpDir)
	var chaptersBuf strings.Builder
	for _, ch := range meta.Chapters {
		m := int(ch.StartTime) / 60
		s := int(ch.StartTime) % 60
		fmt.Fprintf(&chaptersBuf, "%02d:%02d %s\n", m, s, ch.Title)
	}

	channel := meta.Channel
	if channel == "" {
		channel = meta.Uploader
	}

	var warnings []string
	if transcript == "" && strings.TrimSpace(meta.Description) == "" {
		warnings = append(warnings, "No English captions or description were available; recipe relies on available metadata/video.")
	}

	recipe, provider, err := ai.ExtractFromYouTube(
		ctx,
		cfg,
		youtubeURL,
		meta.Title,
		channel,
		meta.Description,
		chaptersBuf.String(),
		transcript,
	)
	if err != nil {
		return models.ImportResult{}, err
	}

	recipe.SourceURL = youtubeURL
	recipe.SourceType = "youtube"
	recipe.YoutubeChannel = channel
	if meta.Thumbnail != "" && st != nil {
		recipe.ImagePath = downloadImageToStore(ctx, st, recipe.Name, meta.Thumbnail)
	}

	return models.ImportResult{
		Recipe:   recipe,
		Provider: provider,
		Warnings: warnings,
	}, nil
}

func readBestSubtitle(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var bestPath string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		if strings.HasSuffix(name, ".vtt") || strings.HasSuffix(name, ".srt") {
			bestPath = filepath.Join(dir, e.Name())
			break
		}
	}
	if bestPath == "" {
		return ""
	}
	data, err := os.ReadFile(bestPath)
	if err != nil {
		return ""
	}
	return CleanSubtitles(string(data))
}

// CleanSubtitles strips WEBVTT/SRT headers, timestamps, tags, and duplicate rolling lines.
func CleanSubtitles(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	var out []string
	last := ""
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || line == "WEBVTT" || strings.HasPrefix(line, "Kind:") || strings.HasPrefix(line, "Language:") || strings.HasPrefix(line, "NOTE") {
			continue
		}
		if reSubTimestamp.MatchString(line) || reSubIndex.MatchString(line) {
			continue
		}
		line = reSubTag.ReplaceAllString(line, "")
		line = strings.ReplaceAll(line, "&nbsp;", " ")
		line = strings.ReplaceAll(line, "&amp;", "&")
		line = strings.TrimSpace(reWS.ReplaceAllString(line, " "))
		if line == "" || line == last {
			continue
		}
		// Skip lines that merely duplicate the suffix of the previous cue line.
		if last != "" && strings.HasSuffix(last, line) {
			continue
		}
		out = append(out, line)
		last = line
	}
	return strings.Join(out, " ")
}
