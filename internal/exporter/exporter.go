package exporter

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"culina/internal/models"
	"culina/internal/scale"
)

var reSafeName = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// SafeSlug produces a safe lowercase filename stem.
func SafeSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = reSafeName.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "recipe"
	}
	return s
}

// ToMarkdown renders a recipe into Markdown with YAML frontmatter.
func ToMarkdown(r models.Recipe) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "title: %q\n", r.Name)
	if r.Servings > 0 {
		unit := r.ServingsUnit
		if unit == "" {
			unit = "servings"
		}
		fmt.Fprintf(&b, "servings: %s %s\n", scale.FormatQuantity(r.Servings), unit)
	}
	if r.PrepTime != "" {
		fmt.Fprintf(&b, "prep_time: %q\n", r.PrepTime)
	}
	if r.CookTime != "" {
		fmt.Fprintf(&b, "cook_time: %q\n", r.CookTime)
	}
	if r.TotalTime != "" {
		fmt.Fprintf(&b, "total_time: %q\n", r.TotalTime)
	}
	if r.SourceURL != "" {
		fmt.Fprintf(&b, "source: %q\n", r.SourceURL)
	}
	if r.YoutubeChannel != "" {
		fmt.Fprintf(&b, "channel: %q\n", r.YoutubeChannel)
	}
	if len(r.Categories) > 0 {
		fmt.Fprintf(&b, "categories: [%s]\n", strings.Join(r.Categories, ", "))
	}
	if len(r.Tags) > 0 {
		fmt.Fprintf(&b, "tags: [%s]\n", strings.Join(r.Tags, ", "))
	}
	b.WriteString("---\n\n")

	fmt.Fprintf(&b, "# %s\n\n", r.Name)
	if r.Description != "" {
		fmt.Fprintf(&b, "%s\n\n", r.Description)
	}

	b.WriteString("## Ingredients\n\n")
	lastSection := ""
	for _, ing := range r.Ingredients {
		if ing.Section != "" && ing.Section != lastSection {
			fmt.Fprintf(&b, "\n### %s\n\n", ing.Section)
			lastSection = ing.Section
		}
		line := strings.TrimSpace(ing.RawText)
		if line == "" {
			var parts []string
			if ing.Quantity != nil && *ing.Quantity > 0 {
				parts = append(parts, scale.FormatQuantity(*ing.Quantity))
			}
			if ing.Unit != "" {
				parts = append(parts, ing.Unit)
			}
			parts = append(parts, ing.Item)
			line = strings.Join(parts, " ")
			if ing.Note != "" {
				line += " (" + ing.Note + ")"
			}
		}
		fmt.Fprintf(&b, "- %s\n", line)
	}

	b.WriteString("\n## Instructions\n\n")
	lastSection = ""
	num := 1
	for _, st := range r.Steps {
		if st.Section != "" && st.Section != lastSection {
			fmt.Fprintf(&b, "\n### %s\n\n", st.Section)
			lastSection = st.Section
		}
		if st.Title != "" {
			fmt.Fprintf(&b, "%d. **%s**: %s", num, st.Title, st.Instruction)
		} else {
			fmt.Fprintf(&b, "%d. %s", num, st.Instruction)
		}
		if st.TimerMinutes > 0 {
			fmt.Fprintf(&b, " *(%d min)*", st.TimerMinutes)
		}
		b.WriteByte('\n')
		num++
	}

	if r.Notes != "" {
		b.WriteString("\n## Notes\n\n")
		b.WriteString(r.Notes)
		b.WriteByte('\n')
	}
	return b.String()
}

// ToCooklang renders a recipe in Cooklang (.cook) format.
func ToCooklang(r models.Recipe) string {
	var b strings.Builder
	if r.SourceURL != "" {
		fmt.Fprintf(&b, ">> source: %s\n", r.SourceURL)
	}
	if r.Servings > 0 {
		fmt.Fprintf(&b, ">> servings: %s\n", scale.FormatQuantity(r.Servings))
	}
	if r.TotalTime != "" {
		fmt.Fprintf(&b, ">> time: %s\n", r.TotalTime)
	}
	if len(r.Tags) > 0 {
		fmt.Fprintf(&b, ">> tags: %s\n", strings.Join(r.Tags, ", "))
	}
	if b.Len() > 0 {
		b.WriteByte('\n')
	}

	if len(r.Ingredients) > 0 {
		b.WriteString("-- Ingredients\n")
		for _, ing := range r.Ingredients {
			name := strings.TrimSpace(ing.Item)
			if name == "" {
				name = ing.RawText
			}
			qty := ""
			if ing.Quantity != nil && *ing.Quantity > 0 {
				qty = scale.FormatQuantity(*ing.Quantity)
			}
			if qty != "" && ing.Unit != "" {
				fmt.Fprintf(&b, "@%s{%s%%%s}", name, qty, ing.Unit)
			} else if qty != "" {
				fmt.Fprintf(&b, "@%s{%s}", name, qty)
			} else {
				fmt.Fprintf(&b, "@%s{}", name)
			}
			if ing.Note != "" {
				fmt.Fprintf(&b, " (%s)", ing.Note)
			}
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}

	for i, st := range r.Steps {
		if i > 0 {
			b.WriteByte('\n')
		}
		text := strings.TrimSpace(st.Instruction)
		if st.TimerMinutes > 0 {
			fmt.Fprintf(&b, "%s (~{%d%%minutes})\n", text, st.TimerMinutes)
		} else {
			fmt.Fprintf(&b, "%s\n", text)
		}
	}

	if r.Notes != "" {
		fmt.Fprintf(&b, "\n-- Notes\n%s\n", r.Notes)
	}
	return b.String()
}

// WriteExportFile safely writes an exported file inside exportsDir.
func WriteExportFile(exportsDir, filename, content string) (string, error) {
	if err := os.MkdirAll(exportsDir, 0o755); err != nil {
		return "", err
	}
	base := filepath.Base(filename)
	target := filepath.Join(exportsDir, base)
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		return "", err
	}
	return target, nil
}
