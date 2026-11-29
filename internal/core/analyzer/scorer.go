package analyzer

import (
	"math"
)

type MetricScores100 struct {
	PacketLossScore        float64 `json:"packetLossScore" bson:"packetLossScore"`
	BitrateScore           float64 `json:"bitrateScore" bson:"bitrateScore"`
	JitterScore            float64 `json:"jitterScore" bson:"jitterScore"`
	JitterBufferDelayScore float64 `json:"jitterBufferDelayScore" bson:"jitterBufferDelayScore"`
	ConcealmentScore       float64 `json:"concealmentScore" bson:"concealmentScore"`
	AudioActivityScore     float64 `json:"audioActivityScore" bson:"audioActivityScore"`
	RTTScore               float64 `json:"rttScore" bson:"rttScore"`
	AverageScore           float64 `json:"averageScore" bson:"averageScore"`
}

// CalculateMOS computes Mean Opinion Score (1.0 - 4.5) using a simplified ITU-T G.107 E-model.
func CalculateMOS(rttMs, jitterMs, packetLossPct float64) float64 {
	// One-way effective latency: half RTT + jitter buffer overhead + codec/packetization baseline (10ms)
	effectiveDelay := (rttMs / 2.0) + (jitterMs * 2.0) + 10.0

	var delayImpairment float64
	if effectiveDelay < 160.0 {
		delayImpairment = effectiveDelay / 40.0
	} else {
		delayImpairment = (effectiveDelay - 120.0) / 10.0
	}

	lossImpairment := 95.0 * (packetLossPct / (packetLossPct + 24.0))

	rFactor := 94.2 - delayImpairment - lossImpairment
	rFactor = clamp(rFactor, 0.0, 100.0)

	if rFactor <= 0 {
		return 1.0
	}
	mos := 1.0 + 0.035*rFactor + rFactor*(rFactor-60.0)*(100.0-rFactor)*7e-6
	return round2(clamp(mos, 1.0, 4.5))
}

// ScoreMetrics100 scores each audio metric dimension on a 0-100 scale and computes their average.
func ScoreMetrics100(m ReportDelta) MetricScores100 {
	lossScore := scorePacketLoss(m.PacketLossRatePct)
	rttScore := scoreRTT(m.AudioRTTMs)
	jitterScore := scoreJitter(m.AvgJitterMs)
	jbScore := scoreJitterBufferDelay(m.AvgJitterBufferDelayMs, m.TotalPacketsReceived)
	concealScore := scoreConcealment(m.ActiveConcealmentPct)
	bitrateScore := scoreBitrate(m.InboundBitrateKbps, m.OutboundBitrateKbps, m.TotalPacketsReceived, m.TotalPacketsSent)
	activityScore := scoreAudioActivity(m.AvgAudioLevel, m.TotalAudioEnergy, m.TotalPacketsReceived, m.TotalPacketsSent)

	avg := (lossScore + rttScore + jitterScore + jbScore + concealScore + bitrateScore + activityScore) / 7.0

	return MetricScores100{
		PacketLossScore:        round2(lossScore),
		BitrateScore:           round2(bitrateScore),
		JitterScore:            round2(jitterScore),
		JitterBufferDelayScore: round2(jbScore),
		ConcealmentScore:       round2(concealScore),
		AudioActivityScore:     round2(activityScore),
		RTTScore:               round2(rttScore),
		AverageScore:           round2(avg),
	}
}

// scorePacketLoss maps 0% loss -> 100, >= 10% loss -> 0.
func scorePacketLoss(lossPct float64) float64 {
	return linearScore(lossPct, 0.0, 10.0)
}

// scoreRTT maps <= 80ms -> 100, >= 500ms -> 0.
func scoreRTT(rttMs float64) float64 {
	return linearScore(rttMs, 80.0, 500.0)
}

// scoreJitter maps <= 15ms -> 100, >= 100ms -> 0.
func scoreJitter(jitterMs float64) float64 {
	return linearScore(jitterMs, 15.0, 100.0)
}

// scoreJitterBufferDelay maps <= 80ms -> 100, >= 400ms -> 0.
func scoreJitterBufferDelay(delayMs float64, pktsRecv int64) float64 {
	if pktsRecv == 0 && delayMs == 0 {
		return 100.0
	}
	return linearScore(delayMs, 80.0, 400.0)
}

// scoreConcealment maps <= 1% active speech concealment -> 100, >= 15% -> 0.
func scoreConcealment(activeConcealPct float64) float64 {
	return linearScore(activeConcealPct, 1.0, 15.0)
}

// scoreBitrate evaluates Opus audio throughput (healthy voice stream is typically >= 16-32 kbps).
func scoreBitrate(inKbps, outKbps float64, pktsRecv, pktsSent int64) float64 {
	if pktsRecv == 0 && pktsSent == 0 {
		return 0.0
	}
	activeMax := math.Max(inKbps, outKbps)
	switch {
	case activeMax >= 24.0:
		return 100.0
	case activeMax >= 12.0:
		// 12 kbps -> 80, 24 kbps -> 100
		return 80.0 + ((activeMax-12.0)/12.0)*20.0
	case activeMax > 0:
		return (activeMax / 12.0) * 80.0
	default:
		return 0.0
	}
}

// scoreAudioActivity checks whether audio energy / microphone or speaker signal is present.
func scoreAudioActivity(audioLevel, totalEnergy float64, pktsRecv, pktsSent int64) float64 {
	if pktsRecv == 0 && pktsSent == 0 {
		return 0.0
	}
	if totalEnergy <= 0 && audioLevel <= 0 {
		// Packets flowed, but audio signal is completely silent
		return 50.0
	}
	if audioLevel >= 0.01 || totalEnergy >= 0.01 {
		return 100.0
	}
	// Very low but detectable audio energy (e.g., quiet background or low mic gain)
	return 80.0
}

// linearScore returns 100 when val <= goodMax, 0 when val >= badMin, and interpolates linearly in between.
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
