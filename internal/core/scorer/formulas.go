package scorer

import (
	"math"
	"webrtc-log-analyzer/internal/core/analyzer"
)

const (
	FormulaLinearEqual = "linear_equal"
	FormulaWeightedSLA = "weighted_sla"
	FormulaEModelG107  = "emodel_g107"
)

// LinearEqualFormula averages 7 linearly normalized audio quality dimensions equally.
type LinearEqualFormula struct{}

func (LinearEqualFormula) Info() FormulaInfo {
	return FormulaInfo{
		ID:          FormulaLinearEqual,
		Name:        "Equal-Weight Linear",
		Description: "Trung bình cộng đều 7 thông số (Loss, RTT, Jitter, JB Delay, Active Concealment, Bitrate, Audio Activity)",
	}
}

func (f LinearEqualFormula) ScoreMinute(m *analyzer.MinuteAudioMetric) ScoreResult {
	info := f.Info()
	if m == nil || !m.IsActive {
		return idleScoreResult(info)
	}

	b := computeBreakdown(m)
	avg := (b.PacketLoss + b.RTT + b.Jitter + b.JitterBufferDelay + b.Concealment + b.Bitrate + b.AudioActivity) / 7.0
	score := round2(clamp(avg, 0.0, 100.0))
	mos := rFactorToMOS(score)

	return ScoreResult{
		FormulaID:   info.ID,
		FormulaName: info.Name,
		Score:       score,
		MOS:         mos,
		Grade:       gradeFromScore(score),
		IsActive:    true,
		Bottleneck:  findBottleneck(b, true),
		Breakdown:   b,
	}
}

// WeightedSLAFormula weights primary voice-degrading metrics higher and applies a bottleneck penalty.
type WeightedSLAFormula struct{}

func (WeightedSLAFormula) Info() FormulaInfo {
	return FormulaInfo{
		ID:          FormulaWeightedSLA,
		Name:        "Weighted SLA + Bottleneck",
		Description: "Trọng số theo ảnh hưởng nghe/nói (Loss 25%, Conceal 20%, RTT 20%, JB 15%, Jitter 10%, Bitrate 10%) + 25% phạt điểm nghẽn",
	}
}

func (f WeightedSLAFormula) ScoreMinute(m *analyzer.MinuteAudioMetric) ScoreResult {
	info := f.Info()
	if m == nil || !m.IsActive {
		return idleScoreResult(info)
	}

	b := computeBreakdown(m)
	weighted := 0.25*b.PacketLoss +
		0.20*b.Concealment +
		0.20*b.RTT +
		0.15*b.JitterBufferDelay +
		0.10*b.Jitter +
		0.10*b.Bitrate

	minCore := math.Min(math.Min(b.PacketLoss, b.Concealment), math.Min(b.RTT, b.JitterBufferDelay))
	score := round2(clamp(0.75*weighted+0.25*minCore, 0.0, 100.0))
	mos := rFactorToMOS(score)

	return ScoreResult{
		FormulaID:   info.ID,
		FormulaName: info.Name,
		Score:       score,
		MOS:         mos,
		Grade:       gradeFromScore(score),
		IsActive:    true,
		Bottleneck:  findBottleneck(b, false),
		Breakdown:   b,
	}
}

// EModelG107Formula computes VoIP R-factor and MOS using a WebRTC-adapted ITU-T G.107 E-model.
type EModelG107Formula struct{}

func (EModelG107Formula) Info() FormulaInfo {
	return FormulaInfo{
		ID:          FormulaEModelG107,
		Name:        "ITU-T G.107 E-model",
		Description: "Mô hình chuẩn viễn thông E-model tính suy hao phi tuyến từ độ trễ hiệu dụng (RTT/2 + JitterBuffer) và mất gói/concealment",
	}
}

func (f EModelG107Formula) ScoreMinute(m *analyzer.MinuteAudioMetric) ScoreResult {
	info := f.Info()
	if m == nil || !m.IsActive {
		return idleScoreResult(info)
	}

	b := computeBreakdown(m)

	jbOverhead := math.Max(m.AvgJitterBufferDelayMs, m.JitterMs*2.0)
	effectiveDelay := (m.AudioRTTMs / 2.0) + jbOverhead + 10.0

	var delayImpairment float64
	if effectiveDelay < 160.0 {
		delayImpairment = effectiveDelay / 40.0
	} else {
		delayImpairment = (effectiveDelay - 120.0) / 10.0
	}

	effectiveLossPct := math.Max(m.PacketLossRatePct, m.ActiveConcealmentRatePct)
	lossImpairment := 95.0 * (effectiveLossPct / (effectiveLossPct + 24.0))

	rFactor := clamp(94.2-delayImpairment-lossImpairment, 0.0, 100.0)
	score := round2(rFactor)
	mos := rFactorToMOS(rFactor)

	return ScoreResult{
		FormulaID:   info.ID,
		FormulaName: info.Name,
		Score:       score,
		MOS:         mos,
		Grade:       gradeFromScore(score),
		IsActive:    true,
		Bottleneck:  findBottleneck(b, false),
		Breakdown:   b,
	}
}

func idleScoreResult(info FormulaInfo) ScoreResult {
	return ScoreResult{
		FormulaID:   info.ID,
		FormulaName: info.Name,
		Score:       0,
		MOS:         0,
		Grade:       "Idle",
		IsActive:    false,
		Bottleneck:  "idle",
	}
}

func computeBreakdown(m *analyzer.MinuteAudioMetric) MetricBreakdown {
	jbScore := 100.0
	if m.PacketsReceived > 0 || m.AvgJitterBufferDelayMs > 0 {
		jbScore = linearScore(m.AvgJitterBufferDelayMs, 80.0, 400.0)
	}

	return MetricBreakdown{
		PacketLoss:        round2(linearScore(m.PacketLossRatePct, 0.0, 10.0)),
		RTT:               round2(linearScore(m.AudioRTTMs, 80.0, 500.0)),
		Jitter:            round2(linearScore(m.JitterMs, 15.0, 100.0)),
		JitterBufferDelay: round2(jbScore),
		Concealment:       round2(linearScore(m.ActiveConcealmentRatePct, 1.0, 15.0)),
		Bitrate:           round2(scoreBitrate(m.InboundBitrateKbps, m.OutboundBitrateKbps, m.PacketsReceived, m.PacketsSent)),
		AudioActivity:     round2(scoreAudioActivity(m.AudioLevel, m.TotalAudioEnergy, m.PacketsReceived, m.PacketsSent)),
	}
}

func scoreBitrate(inKbps, outKbps float64, pktsRecv, pktsSent int64) float64 {
	if pktsRecv == 0 && pktsSent == 0 {
		return 0.0
	}
	activeMax := math.Max(inKbps, outKbps)
	switch {
	case activeMax >= 24.0:
		return 100.0
	case activeMax >= 12.0:
		return 80.0 + ((activeMax-12.0)/12.0)*20.0
	case activeMax > 0:
		return (activeMax / 12.0) * 80.0
	default:
		return 0.0
	}
}

func scoreAudioActivity(audioLevel, totalEnergy float64, pktsRecv, pktsSent int64) float64 {
	if pktsRecv == 0 && pktsSent == 0 {
		return 0.0
	}
	if totalEnergy <= 0 && audioLevel <= 0 {
		return 50.0
	}
	if audioLevel >= 0.01 || totalEnergy >= 0.01 {
		return 100.0
	}
	return 80.0
}

func findBottleneck(b MetricBreakdown, includeActivity bool) string {
	dims := []struct {
		name  string
		score float64
	}{
		{"packetLoss", b.PacketLoss},
		{"concealment", b.Concealment},
		{"rtt", b.RTT},
		{"jitterBufferDelay", b.JitterBufferDelay},
		{"jitter", b.Jitter},
		{"bitrate", b.Bitrate},
	}
	if includeActivity {
		dims = append(dims, struct {
			name  string
			score float64
		}{"audioActivity", b.AudioActivity})
	}

	minName := "none"
	minVal := 100.0
	for _, d := range dims {
		if d.score < minVal {
			minVal = d.score
			minName = d.name
		}
	}
	return minName
}

func rFactorToMOS(r float64) float64 {
	r = clamp(r, 0.0, 100.0)
	if r <= 0 {
		return 1.0
	}
	mos := 1.0 + 0.035*r + r*(r-60.0)*(100.0-r)*7e-6
	return round2(clamp(mos, 1.0, 4.5))
}

func gradeFromScore(score float64) string {
	switch {
	case score >= 90:
		return "Excellent"
	case score >= 80:
		return "Good"
	case score >= 65:
		return "Fair"
	case score >= 50:
		return "Poor"
	default:
		return "Bad"
	}
}

func linearScore(val, goodMax, badMin float64) float64 {
	if val <= goodMax {
		return 100.0
	}
	if val >= badMin {
		return 0.0
	}
	return ((badMin - val) / (badMin - goodMax)) * 100.0
}

func clamp(v, minVal, maxVal float64) float64 {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
