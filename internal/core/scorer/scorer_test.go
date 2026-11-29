package scorer

import (
	"strings"
	"testing"
	"webrtc-log-analyzer/internal/core/analyzer"
	"webrtc-log-analyzer/internal/core/model"
)

func TestRegistry_BuiltInFormulasAndSelection(t *testing.T) {
	reg := NewDefaultRegistry()
	list := reg.List()
	if len(list) != 3 {
		t.Fatalf("expected 3 built-in formulas, got %d", len(list))
	}

	for _, id := range []string{FormulaLinearEqual, FormulaWeightedSLA, FormulaEModelG107} {
		if _, err := reg.Get(id); err != nil {
			t.Errorf("expected formula %s to be registered: %v", id, err)
		}
	}
	if _, err := reg.Get("non_existent"); err == nil {
		t.Errorf("expected error for unknown formula")
	}
}

func TestFormulas_SensitivityComparisonOnLossAndDelay(t *testing.T) {
	reg := NewDefaultRegistry()

	healthy := &analyzer.MinuteAudioMetric{
		PCID:                     "pc-1",
		MinuteTS:                 60_000,
		MinuteLabel:              "2026-11-10T02:15:00Z",
		IsActive:                 true,
		PacketsReceived:          1500,
		PacketsSent:              1500,
		AudioRTTMs:               40,
		JitterMs:                 5,
		AvgJitterBufferDelayMs:   40,
		PacketLossRatePct:        0,
		ActiveConcealmentRatePct: 0,
		InboundBitrateKbps:       32,
		OutboundBitrateKbps:      32,
		AudioLevel:               0.05,
		TotalAudioEnergy:         0.05,
	}

	severeLoss := &analyzer.MinuteAudioMetric{
		PCID:                     "pc-1",
		MinuteTS:                 120_000,
		MinuteLabel:              "2026-11-10T02:16:00Z",
		IsActive:                 true,
		PacketsReceived:          1200,
		PacketsSent:              1500,
		AudioRTTMs:               40,
		JitterMs:                 5,
		AvgJitterBufferDelayMs:   40,
		PacketLossRatePct:        12.0, // >10% severe loss
		ActiveConcealmentRatePct: 12.0,
		InboundBitrateKbps:       32,
		OutboundBitrateKbps:      32,
		AudioLevel:               0.05,
		TotalAudioEnergy:         0.05,
	}

	lin, _ := reg.Get(FormulaLinearEqual)
	sla, _ := reg.Get(FormulaWeightedSLA)
	emo, _ := reg.Get(FormulaEModelG107)

	for _, f := range []Formula{lin, sla, emo} {
		resGood := f.ScoreMinute(healthy)
		resBad := f.ScoreMinute(severeLoss)
		if !resGood.IsActive || resGood.Score < 90 || resGood.MOS < 4.2 {
			t.Errorf("%s expected healthy score >= 90 and MOS >= 4.2, got %+v", f.Info().ID, resGood)
		}
		if resBad.Score >= resGood.Score || resBad.MOS >= resGood.MOS {
			t.Errorf("%s expected severe loss to reduce score & MOS: good=%+v bad=%+v", f.Info().ID, resGood, resBad)
		}
	}

	// Weighted SLA & E-model should penalize 12% packet loss much harder than equal-weight linear dilution.
	linBad := lin.ScoreMinute(severeLoss)
	slaBad := sla.ScoreMinute(severeLoss)
	emoBad := emo.ScoreMinute(severeLoss)
	if slaBad.Score >= linBad.Score {
		t.Errorf("expected weighted_sla (%v) to penalize severe loss more than linear_equal (%v)", slaBad.Score, linBad.Score)
	}
	if emoBad.Score >= linBad.Score {
		t.Errorf("expected emodel_g107 (%v) to penalize severe loss more than linear_equal (%v)", emoBad.Score, linBad.Score)
	}
}

func TestCompareFormulas_RoomAndIdleHandling(t *testing.T) {
	a := analyzer.NewAnalyzer()

	// Active good user
	a.AddReport(model.SnapshotReport{
		PCID:       "pc-good",
		Timestamp:  50_000,
		AudioRTTMs: 30,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 1, PacketsReceived: 100, BytesReceived: 10000, Jitter: 0.005, JitterBufferDelay: 1.0, JitterBufferEmittedCount: 100, TotalSamplesReceived: 1000, AudioLevel: 0.05, TotalAudioEnergy: 0.05},
		},
		OutboundStreams: []model.AudioStreamStats{
			{ID: "out1", Type: "outbound-rtp", SSRC: 2, PacketsSent: 100, BytesSent: 10000},
		},
	})
	a.AddReport(model.SnapshotReport{
		PCID:       "pc-good",
		Timestamp:  110_000,
		AudioRTTMs: 35,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 1, PacketsReceived: 1600, BytesReceived: 250000, Jitter: 0.005, JitterBufferDelay: 3.0, JitterBufferEmittedCount: 150, TotalSamplesReceived: 10000, AudioLevel: 0.05, TotalAudioEnergy: 0.05},
		},
		OutboundStreams: []model.AudioStreamStats{
			{ID: "out1", Type: "outbound-rtp", SSRC: 2, PacketsSent: 1600, BytesSent: 250000},
		},
	})

	// Active degraded user (high RTT + high loss) in the same minute bucket
	a.AddReport(model.SnapshotReport{
		PCID:       "pc-bad",
		Timestamp:  50_000,
		AudioRTTMs: 420,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 3, PacketsReceived: 100, PacketsLost: 0, BytesReceived: 10000, Jitter: 0.08, JitterBufferDelay: 1.0, JitterBufferEmittedCount: 100, ConcealedSamples: 0, TotalSamplesReceived: 1000},
		},
	})
	a.AddReport(model.SnapshotReport{
		PCID:       "pc-bad",
		Timestamp:  110_000,
		AudioRTTMs: 450,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 3, PacketsReceived: 900, PacketsLost: 150, BytesReceived: 130000, Jitter: 0.09, JitterBufferDelay: 31.0, JitterBufferEmittedCount: 200, ConcealedSamples: 2000, TotalSamplesReceived: 11000, AudioLevel: 0.02, TotalAudioEnergy: 0.02},
		},
	})

	// Idle user (0 RTP packets)
	a.AddReport(model.SnapshotReport{
		PCID:      "pc-idle",
		Timestamp: 50_000,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 5, PacketsReceived: 0, ConcealedSamples: 100, SilentConcealedSamples: 100, TotalSamplesReceived: 100},
		},
	})
	a.AddReport(model.SnapshotReport{
		PCID:      "pc-idle",
		Timestamp: 110_000,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 5, PacketsReceived: 0, ConcealedSamples: 500, SilentConcealedSamples: 500, TotalSamplesReceived: 500},
		},
	})

	res, err := a.GetResult()
	if err != nil {
		t.Fatalf("GetResult failed: %v", err)
	}

	reg := NewDefaultRegistry()
	comp, err := reg.CompareFormulas(res)
	if err != nil {
		t.Fatalf("CompareFormulas failed: %v", err)
	}
	if len(comp.Order) != 3 {
		t.Fatalf("expected 3 compared formulas, got %d", len(comp.Order))
	}

	slaRep := comp.Results[FormulaWeightedSLA]
	if slaRep.Room.TotalPCs != 3 || slaRep.Room.ActivePCs != 2 {
		t.Errorf("expected totalPCs=3 activePCs=2, got %+v", slaRep.Room)
	}
	if slaRep.Room.RiskScore >= slaRep.Room.AvgScore {
		t.Errorf("expected Room RiskScore (%v) < AvgScore (%v) when one user is degraded", slaRep.Room.RiskScore, slaRep.Room.AvgScore)
	}
	if slaRep.ByPCID["pc-idle"].Grade != "Idle" {
		t.Errorf("expected pc-idle grade Idle, got %q", slaRep.ByPCID["pc-idle"].Grade)
	}

	logText := FormatComparisonLog("test.log", res, comp)
	if !strings.Contains(logText, "SCORE REPORT: test.log") ||
		!strings.Contains(logText, "Room Bucket #1") ||
		!strings.Contains(logText, "Minute Bucket #1") ||
		!strings.Contains(logText, FormulaEModelG107) {
		t.Errorf("unexpected formatted log:\n%s", logText)
	}
}
