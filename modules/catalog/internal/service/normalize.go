package service

import (
	"regexp"
	"strings"
)

// NormalizeName brings a product name (or a user query) to canonical form.
// The SAME function is applied to catalog data at indexing time and to user
// queries at search time — never let the two diverge.
//
// Steps:
//  1. lowercase, ё→е
//  2. unify dimension separators: "3,5х35", "3.5*35", "3.5 x 35" → "3.5x35"
//     (handles both cyrillic х and latin x/X, * and ×)
//  3. decimal comma → dot inside numbers
//  4. expand domain abbreviations (гд / г/к / гкл → гипсокартон, ...)
//  5. transliterate known brands to one canonical spelling
//  6. collapse whitespace and punctuation noise
func NormalizeName(raw string) string {
	s := strings.ToLower(raw)
	s = strings.ReplaceAll(s, "ё", "е")

	// decimal comma → dot: "3,5" → "3.5"
	s = reDecimalComma.ReplaceAllString(s, "$1.$2")

	// dimensions: any of х/x/×/* between numbers, spaces allowed → canonical "x"
	s = reDims.ReplaceAllString(s, "${1}x${2}")
	// run twice to catch triples like 50х150х6000
	s = reDims.ReplaceAllString(s, "${1}x${2}")

	// units glued to numbers: "35мм" → "35 мм"
	s = reNumUnit.ReplaceAllString(s, "$1 $2")

	// punctuation → spaces (keep dots inside numbers and the x in dims)
	s = rePunct.ReplaceAllString(s, " ")

	// abbreviations and brands (word-boundary replacement over tokens)
	tokens := strings.Fields(s)
	out := make([]string, 0, len(tokens))
	for _, t := range tokens {
		if repl, ok := abbreviations[t]; ok {
			out = append(out, repl)
			continue
		}
		if repl, ok := brands[t]; ok {
			out = append(out, repl)
			continue
		}
		out = append(out, t)
	}
	return strings.Join(out, " ")
}

var (
	reDecimalComma = regexp.MustCompile(`(\d),(\d)`)
	// number [space] х|x|×|* [space] number
	reDims    = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*[хx×*]\s*(\d+(?:\.\d+)?)`)
	reNumUnit = regexp.MustCompile(`(\d)(мм|см|м|кг|г|л|мл|шт|вт|квт)\b`)
	rePunct   = regexp.MustCompile(`[,;:()\[\]"'«»/\\+]+`)
)

// abbreviations: domain dictionary, replenished from zero-result search logs.
// Keys are already-lowercased single tokens.
var abbreviations = map[string]string{
	"гд":           "гипсокартон-дерево",
	"гкл":          "гипсокартон",
	"гклв":         "гипсокартон влагостойкий",
	"г.к":          "гипсокартон",
	"мет":          "металл",
	"оцинк":        "оцинкованный",
	"оцинк.":       "оцинкованный",
	"нерж":         "нержавеющий",
	"проф":         "профиль",
	"утепл":        "утеплитель",
	"эл":           "электрический",
	"саморез-гд":   "саморез гипсокартон-дерево",
	"уп":           "упаковка",
	"комплект":     "комплект",
	"п/п":          "полипропилен",
	"пп":           "полипропилен",
	"пвх":          "пвх",
	"мдф":          "мдф",
	"осб":          "osb",
	"осп":          "osb",
	"двп":          "двп",
	"дсп":          "дсп",
	"цсп":          "цсп",
	"м/п":          "металлопластиковый",
	"вагонка-евро": "евровагонка",
}

// brands: transliteration to one canonical spelling (cyrillic → latin original).
var brands = map[string]string{
	"кнауф":       "knauf",
	"церезит":     "ceresit",
	"ветонит":     "vetonit",
	"технониколь": "технониколь",
	"изовер":      "isover",
	"изорок":      "isoroc",
	"макита":      "makita",
	"бош":         "bosch",
	"патриот":     "patriot",
}
