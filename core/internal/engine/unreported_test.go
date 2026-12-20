package engine

import (
	"math"
	"slices"
	"testing"
)

func TestBlankUnreported(t *testing.T) {
	in := &Input{Years: []int{2024, 2025}, Indicators: []Indicator{
		{Code: "kiritilmagan", Values: [][]float64{{5, 0}, {7, 0}}},
		{Code: "bitta hududda nol", Values: [][]float64{{5, 0}, {7, 3}}},
		{Code: "doim nol", Values: [][]float64{{0, 0}, {0, 0}}},
		{Code: "qisman bo'sh", Values: [][]float64{{5, 0}, {7, math.NaN()}}},
	}}
	if got := BlankUnreported(in); !slices.Equal(got, []string{"kiritilmagan"}) {
		t.Fatalf("bo'shatildi: %v", got)
	}
	for _, row := range in.Indicators[0].Values {
		if !math.IsNaN(row[1]) || math.IsNaN(row[0]) {
			t.Errorf("faqat oxirgi yil bo'shashi kerak: %v", row)
		}
	}
	if in.Indicators[1].Values[0][1] != 0 || in.Indicators[2].Values[0][1] != 0 {
		t.Error("haqiqiy nol o'chib ketdi")
	}
}
