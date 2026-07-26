package service

import (
	"regexp"
	"strconv"
	"strings"
)

// ExtractAttrs pulls structured attributes out of a normalized name.
// Attributes let search match "саморез 3.5 35" regardless of word order:
// dims (d, len, h), pack count, weight. Extend as real data demands.
func ExtractAttrs(normName string) map[string]any {
	attrs := map[string]any{}

	if m := reDims2.FindStringSubmatch(normName); m != nil {
		if d, err := strconv.ParseFloat(m[1], 64); err == nil {
			attrs["d"] = d
		}
		if l, err := strconv.ParseFloat(m[2], 64); err == nil {
			attrs["len"] = l
		}
		if len(m) > 3 && m[3] != "" {
			if h, err := strconv.ParseFloat(m[3], 64); err == nil {
				attrs["h"] = h
			}
		}
	}

	if m := rePack.FindStringSubmatch(normName); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			attrs["pack"] = n
		}
	}

	if m := reWeight.FindStringSubmatch(normName); m != nil {
		if w, err := strconv.ParseFloat(m[1], 64); err == nil {
			if strings.HasPrefix(m[2], "г") && m[2] != "г" { // грамм vs кг handled below
				attrs["weight_kg"] = w / 1000
			} else if m[2] == "кг" {
				attrs["weight_kg"] = w
			} else if m[2] == "г" {
				attrs["weight_kg"] = w / 1000
			}
		}
	}

	return attrs
}

var (
	// canonical dims after NormalizeName: 3.5x35 or 50x150x6000
	reDims2  = regexp.MustCompile(`(\d+(?:\.\d+)?)x(\d+(?:\.\d+)?)(?:x(\d+(?:\.\d+)?))?`)
	rePack   = regexp.MustCompile(`(?:упаковка|уп\.?)\s*(\d+)\s*шт`)
	reWeight = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(кг|г)\b`)
)
