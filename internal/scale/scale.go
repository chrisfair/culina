package scale

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"culina/internal/models"
)

var unicodeFractions = map[rune]string{
	'¼': "1/4",
	'½': "1/2",
	'¾': "3/4",
	'⅓': "1/3",
	'⅔': "2/3",
	'⅛': "1/8",
	'⅜': "3/8",
	'⅝': "5/8",
	'⅞': "7/8",
	'⅕': "1/5",
	'⅖': "2/5",
	'⅗': "3/5",
	'⅘': "4/5",
	'⅙': "1/6",
	'⅚': "5/6",
}

var unitAliases = map[string]string{
	"tsp":         "tsp",
	"tsps":        "tsp",
	"t":           "tsp",
	"teaspoon":    "tsp",
	"teaspoons":   "tsp",
	"tbsp":        "tbsp",
	"tbsps":       "tbsp",
	"tbs":         "tbsp",
	"tablespoon":  "tbsp",
	"tablespoons": "tbsp",
	"cup":         "cup",
	"cups":        "cup",
	"c":           "cup",
	"oz":          "oz",
	"ounce":       "oz",
	"ounces":      "oz",
	"lb":          "lb",
	"lbs":         "lb",
	"pound":       "lb",
	"pounds":      "lb",
	"g":           "g",
	"gram":        "g",
	"grams":       "g",
	"kg":          "kg",
	"kilogram":    "kg",
	"kilograms":   "kg",
	"ml":          "ml",
	"milliliter":  "ml",
	"milliliters": "ml",
	"l":           "l",
	"liter":       "l",
	"liters":      "l",
	"pt":          "pt",
	"pint":        "pt",
	"pints":       "pt",
	"qt":          "qt",
	"quart":       "qt",
	"quarts":      "qt",
	"gal":         "gal",
	"gallon":      "gal",
	"gallons":     "gal",
	"clove":       "clove",
	"cloves":      "clove",
	"slice":       "slice",
	"slices":      "slice",
	"piece":       "piece",
	"pieces":      "piece",
	"can":         "can",
	"cans":        "can",
	"jar":         "jar",
	"jars":        "jar",
	"bunch":       "bunch",
	"bunches":     "bunch",
	"sprig":       "sprig",
	"sprigs":      "sprig",
	"pinch":       "pinch",
	"pinches":     "pinch",
	"dash":        "dash",
	"dashes":      "dash",
	"stick":       "stick",
	"sticks":      "stick",
	"pkg":         "pkg",
	"package":     "pkg",
	"packages":    "pkg",
	"head":        "head",
	"heads":       "head",
	"stalk":       "stalk",
	"stalks":      "stalk",
}

var (
	reQtyPrefix  = regexp.MustCompile(`^(\d+\s+\d+/\d+|\d+/\d+|\d+(?:\.\d+)?)(?:\s*(?:-|–|to)\s*(\d+\s+\d+/\d+|\d+/\d+|\d+(?:\.\d+)?))?\s+(.*)$`)
	reParenNote  = regexp.MustCompile(`\(([^)]+)\)\s*$`)
	reTimerMin   = regexp.MustCompile(`(?i)\b(\d+)(?:\s*(?:-|–|to)\s*(\d+))?\s*(?:minutes?|mins?)\b`)
	reTimerHour  = regexp.MustCompile(`(?i)\b(\d+(?:\.\d+)?)\s*(?:hours?|hrs?)\b`)
	reMultiSpace = regexp.MustCompile(`\s+`)
)

// NormalizeUnicodeFractions converts glyphs like "½" to ASCII fractions with spacing.
func NormalizeUnicodeFractions(s string) string {
	var b strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		if frac, ok := unicodeFractions[r]; ok {
			if i > 0 && runes[i-1] >= '0' && runes[i-1] <= '9' {
				b.WriteByte(' ')
			}
			b.WriteString(frac)
			if i+1 < len(runes) && runes[i+1] != ' ' && runes[i+1] != '\t' {
				b.WriteByte(' ')
			}
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(reMultiSpace.ReplaceAllString(b.String(), " "))
}

// ParseNumber parses mixed fractions ("1 1/2"), simple fractions ("3/4"), or decimals ("2.5").
func ParseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	parts := strings.Fields(s)
	if len(parts) == 2 {
		whole, err1 := strconv.ParseFloat(parts[0], 64)
		frac, ok2 := parseSimpleFraction(parts[1])
		if err1 == nil && ok2 {
			return whole + frac, true
		}
	}
	if frac, ok := parseSimpleFraction(s); ok {
		return frac, true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func parseSimpleFraction(s string) (float64, bool) {
	idx := strings.IndexByte(s, '/')
	if idx <= 0 || idx >= len(s)-1 {
		return 0, false
	}
	num, err1 := strconv.ParseFloat(strings.TrimSpace(s[:idx]), 64)
	den, err2 := strconv.ParseFloat(strings.TrimSpace(s[idx+1:]), 64)
	if err1 != nil || err2 != nil || den == 0 {
		return 0, false
	}
	return num / den, true
}

// NormalizeUnit maps unit variations to canonical short labels.
func NormalizeUnit(u string) string {
	clean := strings.TrimRight(strings.ToLower(strings.TrimSpace(u)), ".")
	if clean == "" {
		return ""
	}
	if canon, ok := unitAliases[clean]; ok {
		return canon
	}
	return clean
}

// ParseIngredient turns a raw ingredient line into structured fields.
func ParseIngredient(raw string) models.Ingredient {
	orig := strings.TrimSpace(reMultiSpace.ReplaceAllString(raw, " "))
	orig = strings.TrimLeft(orig, "-*• ")
	if orig == "" {
		return models.Ingredient{}
	}
	working := NormalizeUnicodeFractions(orig)

	var qty *float64
	var rangeNote string
	rest := working
	if m := reQtyPrefix.FindStringSubmatch(working); len(m) == 4 {
		if q1, ok := ParseNumber(m[1]); ok {
			val := q1
			qty = &val
			if m[2] != "" {
				rangeNote = fmt.Sprintf("(%s–%s)", m[1], m[2])
			}
			rest = strings.TrimSpace(m[3])
		}
	}

	unit := ""
	tokens := strings.Fields(rest)
	if qty != nil && len(tokens) >= 2 {
		cand := strings.TrimRight(strings.ToLower(tokens[0]), ".,")
		if canon, ok := unitAliases[cand]; ok {
			// Avoid mis-parsing single-letter "c" or "t" unless followed by text.
			unit = canon
			rest = strings.TrimSpace(strings.Join(tokens[1:], " "))
		}
	}

	note := ""
	if m := reParenNote.FindStringSubmatch(rest); len(m) == 2 {
		note = strings.TrimSpace(m[1])
		rest = strings.TrimSpace(rest[:len(rest)-len(m[0])])
	} else if comma := strings.IndexByte(rest, ','); comma > 0 && comma < len(rest)-1 {
		note = strings.TrimSpace(rest[comma+1:])
		rest = strings.TrimSpace(rest[:comma])
	}
	if rangeNote != "" {
		cleanRange := strings.Trim(rangeNote, "()")
		if note != "" {
			note = cleanRange + ", " + note
		} else {
			note = cleanRange
		}
	}

	item := strings.TrimSpace(rest)
	if item == "" {
		item = orig
	}

	return models.Ingredient{
		RawText:  orig,
		Quantity: qty,
		Unit:     unit,
		Item:     item,
		Note:     note,
	}
}

type fracEntry struct {
	val  float64
	text string
}

var commonFractions = []fracEntry{
	{1.0 / 8.0, "1/8"},
	{1.0 / 6.0, "1/6"},
	{1.0 / 4.0, "1/4"},
	{1.0 / 3.0, "1/3"},
	{3.0 / 8.0, "3/8"},
	{1.0 / 2.0, "1/2"},
	{5.0 / 8.0, "5/8"},
	{2.0 / 3.0, "2/3"},
	{3.0 / 4.0, "3/4"},
	{5.0 / 6.0, "5/6"},
	{7.0 / 8.0, "7/8"},
}

// FormatQuantity formats a floating-point quantity into readable kitchen fractions.
func FormatQuantity(q float64) string {
	if q <= 0 {
		return ""
	}
	whole := math.Floor(q + 1e-9)
	rem := q - whole
	if rem < 0.04 {
		return strconv.FormatInt(int64(whole), 10)
	}
	if rem > 0.96 {
		return strconv.FormatInt(int64(whole)+1, 10)
	}
	bestText := ""
	bestDiff := 0.025
	for _, f := range commonFractions {
		d := math.Abs(rem - f.val)
		if d < bestDiff {
			bestDiff = d
			bestText = f.text
		}
	}
	if bestText != "" {
		if whole > 0 {
			return fmt.Sprintf("%d %s", int64(whole), bestText)
		}
		return bestText
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", q), "0"), ".")
}

// DetectTimerMinutes finds a cooking duration in minutes inside an instruction line.
func DetectTimerMinutes(instruction string) int {
	if m := reTimerHour.FindStringSubmatch(instruction); len(m) == 2 {
		if hrs, err := strconv.ParseFloat(m[1], 64); err == nil && hrs > 0 && hrs <= 24 {
			return int(math.Round(hrs * 60))
		}
	}
	if m := reTimerMin.FindStringSubmatch(instruction); len(m) >= 2 {
		if min, err := strconv.Atoi(m[1]); err == nil && min > 0 && min <= 600 {
			return min
		}
	}
	return 0
}

var aisleKeywords = []struct {
	aisle string
	words []string
}{
	{"Produce", []string{
		"onion", "garlic", "shallot", "scallion", "leek", "tomato", "potato", "carrot",
		"celery", "pepper", "jalapeno", "chili", "spinach", "kale", "lettuce", "arugula",
		"broccoli", "cauliflower", "cabbage", "zucchini", "squash", "eggplant", "cucumber",
		"avocado", "mushroom", "ginger", "lemon", "lime", "orange", "apple", "banana",
		"berry", "strawberry", "blueberry", "raspberry", "cilantro", "parsley", "basil",
		"thyme", "rosemary", "mint", "dill", "chive", "sage", "corn", "bean sprout", "herb",
	}},
	{"Meat & Seafood", []string{
		"chicken", "beef", "steak", "pork", "bacon", "ham", "sausage", "prosciutto",
		"lamb", "turkey", "duck", "veal", "salmon", "tuna", "shrimp", "prawn", "cod",
		"tilapia", "crab", "lobster", "scallop", "clam", "mussel", "anchovy", "fish",
		"ground chuck", "brisket", "ribs", "pancetta",
	}},
	{"Dairy & Eggs", []string{
		"milk", "cream", "butter", "egg", "cheese", "parmesan", "mozzarella", "cheddar",
		"feta", "ricotta", "mascarpone", "yogurt", "sour cream", "buttermilk", "half-and-half",
		"ghee", "creme fraiche", "pecorino", "gruyere", "brie",
	}},
	{"Bakery", []string{
		"bread", "baguette", "sourdough", "bun", "roll", "tortilla", "pita", "naan",
		"bagel", "croissant", "brioche", "english muffin", "ciabatta",
	}},
	{"Frozen", []string{
		"frozen", "ice cream", "sorbet", "puff pastry", "phyllo",
	}},
	{"Spices & Oils", []string{
		"olive oil", "vegetable oil", "canola oil", "sesame oil", "avocado oil", "coconut oil",
		"vinegar", "salt", "black pepper", "white pepper", "peppercorn", "paprika", "cumin", "coriander",
		"cinnamon", "nutmeg", "cloves", "cardamom", "turmeric", "oregano", "cayenne",
		"chili powder", "curry powder", "bay leaf", "bay leaves", "vanilla", "soy sauce",
		"fish sauce", "worcestershire", "hot sauce", "sriracha", "mustard", "mayonnaise",
		"ketchup", "miso", "tahini", "red pepper flake", "seasoning",
	}},
	{"Pantry", []string{
		"flour", "sugar", "brown sugar", "powdered sugar", "honey", "maple syrup", "rice",
		"pasta", "spaghetti", "penne", "macaroni", "noodle", "quinoa", "oats", "barley",
		"lentil", "chickpea", "black bean", "kidney bean", "cannellini", "broth", "stock",
		"coconut milk", "tomato paste", "tomato sauce", "crushed tomato", "diced tomato",
		"baking powder", "baking soda", "yeast", "cornstarch", "cocoa", "chocolate",
		"peanut butter", "almond", "walnut", "pecan", "cashew", "raisin", "breadcrumbs",
		"panko", "capers", "olives",
	}},
	{"Beverages", []string{
		"wine", "beer", "coffee", "espresso", "tea", "juice", "water", "soda", "brandy", "rum",
	}},
}

// ClassifyAisle returns a grocery aisle label using keyword matching.
func ClassifyAisle(item string) string {
	lower := strings.ToLower(strings.TrimSpace(item))
	if lower == "" {
		return "Other"
	}
	for _, group := range aisleKeywords {
		for _, kw := range group.words {
			if strings.Contains(lower, kw) {
				// Avoid "black pepper" or "pepper flakes" hitting Produce "pepper".
				if group.aisle == "Produce" && kw == "pepper" &&
					(strings.Contains(lower, "black pepper") || strings.Contains(lower, "peppercorn") || strings.Contains(lower, "pepper flake") || strings.Contains(lower, "white pepper")) {
					continue
				}
				return group.aisle
			}
		}
	}
	return "Other"
}
