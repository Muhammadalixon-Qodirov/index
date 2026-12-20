package engine

import "math"

// BlankUnreported oxirgi yilda hamma hududga nol yozilgan, undan oldingi yilda esa qiymati bo'lgan
// qatorning oxirgi yilini bo'shatadi. Manba yangi yil ustunini ko'rsatkich hali kiritilmasdan nol bilan
// ochadi (masalan, 2025-yil kollejlari). Nol qolsa, hamma hudud birdan eng past ballga tushib qoladi;
// bo'sh katak esa umumiy qoida bilan to'ldiriladi va natijada belgilab qo'yiladi.
func BlankUnreported(in *Input) (codes []string) {
	last := len(in.Years) - 1
	if last < 1 {
		return nil
	}
	for _, ind := range in.Indicators {
		zeros, before := 0, false
		for _, row := range ind.Values {
			if row[last] == 0 {
				zeros++
			}
			if v := row[last-1]; !math.IsNaN(v) && v != 0 {
				before = true
			}
		}
		if !before || zeros != len(ind.Values) {
			continue
		}
		for _, row := range ind.Values {
			row[last] = math.NaN()
		}
		codes = append(codes, ind.Code)
	}
	return codes
}
