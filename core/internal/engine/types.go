// Package engine HITHI/ITI hisoblash yadrosi: 10 bosqichli siklning sof (bazaga bog'liq
// bo'lmagan) amalga oshirilishi.
//
// Yadro deterministik: bir xil Input har doim bit-ma-bit bir xil Result beradi. Kirish
// ma'lumotlari Input.Hash() bilan muhrlanadi va natija bilan birga saqlanadi.
package engine

import "math"

// Orientation — indikator qiymatining yaxshilanish yo'nalishi.
type Orientation byte

const (
	Positive Orientation = 'P' // ko'p — yaxshi
	Negative Orientation = 'N' // kam — yaxshi
	Optimal  Orientation = 'U' // optimal nuqtaga yaqin — yaxshi
)

// Indicator — hisobga kiradigan indikator va uning xom paneli.
type Indicator struct {
	Code        string
	Direction   string
	Orientation Orientation
	Optimum     float64     // faqat Optimal uchun
	Values      [][]float64 // [hudud][yil], kuzatuv yo'q — NaN
}

// Goalpost — normallashtirish chegaralari.
type Goalpost struct {
	P5, P95 float64
}

// Instruments — strategik vositalar soni (D, B, N, I).
const Instruments = 4

type Vec4 [Instruments]float64

// Cluster — HITHI darajasi bo'yicha guruh. Min = NaN — eng quyi (qolgan barcha) guruh.
type Cluster struct {
	Code string
	Min  float64
}

type TrendOverride struct {
	Trend  string // "T+" | "T-"
	Reason string
}

// Compass — D-B-N-I strategik kompas konfiguratsiyasi.
type Compass struct {
	Base           map[string]Vec4 // yo'nalish -> bazaviy ulushlar
	Clusters       []Cluster       // Min bo'yicha kamayish tartibida
	Kappa          map[string]Vec4 // klaster -> κ
	Tau            map[string]Vec4 // "T+" | "T-" -> τ
	RefYear        int             // klaster va trend aniqlanadigan yil
	TrendThreshold float64         // o'rtacha yillik o'sish sur'ati (ulush) shundan katta bo'lsa T+
	TrendOverrides map[int]TrendOverride
}

// ITIParams — tengsizlik komponentlarining "o'ta yuqori" chegaralari (Cmax) va daraja chegaralari.
type ITIParams struct {
	GiniMax, TheilMax, CVMax, WilliamsonMax float64
	Levels                                  []Level // Min bo'yicha kamayish tartibida
}

type Level struct {
	Code string
	Min  float64
}

// DefaultITI — oraliq hisobot, 2.2-paragraf.
func DefaultITI() ITIParams {
	return ITIParams{
		GiniMax: 0.30, TheilMax: 0.15, CVMax: 33, WilliamsonMax: 0.30,
		Levels: []Level{
			{"very_low", 75}, {"low", 60}, {"medium", 45}, {"high", 30}, {"critical", math.Inf(-1)},
		},
	}
}

// Input — bitta hisob siklining to'liq kirishi.
type Input struct {
	Methodology string
	Regions     []int     // SOATO, natijalar shu tartibda
	Years       []int     // uzluksiz, o'sish tartibida
	Directions  []string  // HITHI yo'nalishlari tartibi
	Population  []float64 // Williamson vaznlari, Regions tartibida
	Indicators  []Indicator

	// Goalposts — tasdiqlangan chegaralar. Indikator uchun berilmagan bo'lsa,
	// P5/P95 to'ldirilgan paneldan hisoblanadi.
	Goalposts map[string]Goalpost

	Epsilon         float64 // geometrik o'rtachada ballning quyi chegarasi
	MaxImputedShare float64 // to'ldirilgan qiymatlar ulushi shundan oshsa — indikator chiqariladi
	ITI             ITIParams
	Compass         Compass
}

// IndicatorResult — indikator bo'yicha 2–4-bosqichlar natijasi.
type IndicatorResult struct {
	Code          string
	Direction     string
	Goalpost      Goalpost
	GoalpostFixed bool // tasdiqlangan chegara ishlatilgan
	ImputedShare  float64
	Included      bool
	Reason        string      // chiqarilgan bo'lsa — sababi
	Filled        [][]float64 // to'ldirilgan panel
	Imputed       [][]bool
	Scores        [][]float64 // 0–100, NaN — ball yo'q
}

type RegionState struct {
	Region         int
	Cluster        string
	Trend          string
	ComputedTrend  string  // qoida bo'yicha
	Growth         float64 // o'rtacha yillik o'sish sur'ati (CAGR), ulush
	OverrideReason string
}

type ITIYear struct {
	Year                            int
	Gini, Theil, CV, Williamson     float64
	GiniN, TheilN, CVN, WilliamsonN float64
	Value                           float64
	Level                           string
}

type SigmaPoint struct {
	Year     int
	Mean, SD float64 // SD — tanlanma standart og'ishi (n−1)
	CV       float64 // foizda
}

type BetaResult struct {
	Beta, Intercept, R2 float64
	Lambda              float64 // konvergensiya tezligi (yiliga), NaN — aniqlanmagan
	HalfLife            float64 // yil, NaN — aniqlanmagan
	N                   int
}

type Convergence struct {
	Scope string // "HITHI" yoki yo'nalish kodi
	Sigma []SigmaPoint
	// SigmaTrend — CV ning yillar bo'yicha chiziqli qiyaligi (punkt/yil); < 0 — σ-konvergensiya.
	SigmaTrend float64
	Beta       BetaResult
}

type StrategyMix struct {
	Region    int
	Direction string
	Shares    Vec4
}

type Result struct {
	Indicators  []IndicatorResult
	Direction   map[string][][]float64 // yo'nalish -> [hudud][yil]
	HITHI       [][]float64            // [hudud][yil]
	Rank        [][]int                // [hudud][yil], 1 — eng yuqori, 0 — qiymat yo'q
	Cluster     [][]string             // [hudud][yil]
	States      []RegionState
	ITI         []ITIYear
	Convergence []Convergence
	Strategy    []StrategyMix
	InputHash   string
}
