package analyzer

import "math"

type Formula struct {
}

func (f Formula) DeltaI(curr, prev int64) int64 {
	if curr >= prev {
		return curr - prev
	}
	return curr
}

func (f Formula) DeltaF(curr, prev float64) float64 {
	if curr >= prev {
		return curr - prev
	}
	return curr
}

func (f Formula) CalculateMOS(score int64) float64 {
	r := float64(score)

	if r <= 0 {
		return 1.0
	}
	if r >= 100 {
		return 4.5
	}

	// Công thức quy đổi chuẩn ITU-T G.107
	mos := 1.0 + 0.035*r + r*(r-60)*(100-r)*0.000007

	return math.Round(mos*100) / 100
}
