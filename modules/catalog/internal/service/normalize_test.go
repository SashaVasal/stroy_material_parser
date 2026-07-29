package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Golden table of real store names. Grow this table with every parser you add:
// it is the contract that keeps search quality from regressing.
func TestNormalizeName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "dims with cyrillic х and comma",
			in:   "Саморез ГД 3,5х35 (уп.200шт)",
			want: "саморез гипсокартон-дерево 3.5x35 уп.200 шт",
		},
		{
			name: "dims with asterisk",
			in:   "Саморез гипсокартон-дерево 3.5*35 мм",
			want: "саморез гипсокартон-дерево 3.5x35 мм",
		},
		{
			name: "dims with latin x and spaces",
			in:   "Саморез г/к 3,5 x 35 черный",
			want: "саморез г к 3.5x35 черный",
		},
		{
			name: "triple dims lumber",
			in:   "Доска обрезная 50х150х6000",
			want: "доска обрезная 50x150x6000",
		},
		{
			name: "brand transliteration",
			in:   "Гипсокартон КНАУФ 12,5 мм",
			want: "гипсокартон knauf 12.5 мм",
		},
		{
			name: "unit glued to number",
			in:   "ГКЛ 12.5мм",
			want: "гипсокартон 12.5 мм",
		},
		{
			name: "unit glued to dims (metalltorg)",
			in:   "Саморез ШСГМ черный фосфат частая резьба 3,5х35мм (упак. 250шт) SteelRex",
			want: "саморез шсгм черный фосфат частая резьба 3.5x35 мм упак. 250 шт steelrex",
		},
		{
			name: "triple dims with spaces and commas",
			in:   "Фанера ФК (6 х 1,525 х 1,525 м = 2,33 м2) 3/4 сорт",
			want: "фанера фк 6x1.525x1.525 м = 2.33 м2 3 4 сорт",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, NormalizeName(tt.in))
		})
	}
}

func TestExtractAttrs(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want map[string]any
	}{
		{
			name: "screw dims and pack",
			in:   NormalizeName("Саморез ГД 3,5х35 (уп.200шт)"),
			want: map[string]any{"d": 3.5, "len": 35.0, "pack": 200},
		},
		{
			name: "lumber triple",
			in:   NormalizeName("Доска 50х150х6000"),
			want: map[string]any{"d": 50.0, "len": 150.0, "h": 6000.0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ExtractAttrs(tt.in))
		})
	}
}
