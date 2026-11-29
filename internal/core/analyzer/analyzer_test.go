package analyzer

import (
	"math"
	"testing"
	"webrtc-log-analyzer/internal/core/model"
)

func almostEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestAnalyzer_SinglePCIDConsecutiveDelta(t *testing.T) {
	a := NewAnalyzer()

	r1 := model.SnapshotReport{
		PCID:       "pc-1",
		Timestamp:  1000,
		AudioRTTMs: 40,
		InboundStreams: []model.AudioStreamStats{
			{
				ID:                       "in-audio-1",
				Type:                     "inbound-rtp",
				Kind:                     "audio",
				SSRC:                     1111,
				Timestamp:                1000,
				PacketsReceived:          100,
				PacketsLost:              2,
				BytesReceived:            10000,
				Jitter:                   0.010,
				JitterBufferDelay:        1.0,
				JitterBufferEmittedCount: 100,
				ConcealedSamples:         500,
				SilentConcealedSamples:   200,
				ConcealmentEvents:        2,
				AudioLevel:               0.25,
				TotalSamplesReceived:     10000,
				TotalAudioEnergy:         0.5,
				AudioRTTMs:               40,
			},
		},
		OutboundStreams: []model.AudioStreamStats{
			{
				ID:          "out-audio-1",
				Type:        "outbound-rtp",
				Kind:        "audio",
				SSRC:        2222,
				Timestamp:   1000,
				PacketsSent: 80,
				BytesSent:   8000,
			},
		},
	}

	r2 := model.SnapshotReport{
		PCID:       "pc-1",
		Timestamp:  2000,
		AudioRTTMs: 50,
		InboundStreams: []model.AudioStreamStats{
			{
				ID:                       "in-audio-1",
				Type:                     "inbound-rtp",
				Kind:                     "audio",
				SSRC:                     1111,
				Timestamp:                2000,
				PacketsReceived:          148,
				PacketsLost:              4,
				BytesReceived:            14000,
				Jitter:                   0.015,
				JitterBufferDelay:        1.5,
				JitterBufferEmittedCount: 120,
				ConcealedSamples:         700,
				SilentConcealedSamples:   250,
				ConcealmentEvents:        3,
				AudioLevel:               0.40,
				TotalSamplesReceived:     12000,
				TotalAudioEnergy:         0.8,
				AudioRTTMs:               50,
			},
		},
		OutboundStreams: []model.AudioStreamStats{
			{
				ID:          "out-audio-1",
				Type:        "outbound-rtp",
				Kind:        "audio",
				SSRC:        2222,
				Timestamp:   2000,
				PacketsSent: 130,
				BytesSent:   13000,
			},
		},
	}

	if d1 := a.AddReport(r1); d1 != nil {
		t.Fatalf("expected nil delta on first report of pc-1, got %+v", d1)
	}

	d2 := a.AddReport(r2)
	if d2 == nil {
		t.Fatalf("expected non-nil delta on second report of pc-1")
	}

	if d2.PCID != "pc-1" {
		t.Errorf("PCID = %q, want pc-1", d2.PCID)
	}
	if d2.DeltaDurationMs != 1000 {
		t.Errorf("DeltaDurationMs = %d, want 1000", d2.DeltaDurationMs)
	}
	if d2.TotalPacketsReceived != 48 {
		t.Errorf("TotalPacketsReceived = %d, want 48", d2.TotalPacketsReceived)
	}
	if d2.TotalPacketsLost != 2 {
		t.Errorf("TotalPacketsLost = %d, want 2", d2.TotalPacketsLost)
	}
	if d2.TotalBytesReceived != 4000 {
		t.Errorf("TotalBytesReceived = %d, want 4000", d2.TotalBytesReceived)
	}
	if d2.TotalPacketsSent != 50 {
		t.Errorf("TotalPacketsSent = %d, want 50", d2.TotalPacketsSent)
	}
	if d2.TotalBytesSent != 5000 {
		t.Errorf("TotalBytesSent = %d, want 5000", d2.TotalBytesSent)
	}
	if !almostEqual(d2.InboundBitrateKbps, 32.0, 1e-6) {
		t.Errorf("InboundBitrateKbps = %v, want 32.0", d2.InboundBitrateKbps)
	}
	if !almostEqual(d2.OutboundBitrateKbps, 40.0, 1e-6) {
		t.Errorf("OutboundBitrateKbps = %v, want 40.0", d2.OutboundBitrateKbps)
	}
	// Loss = 2 / (48 + 2) * 100 = 4.0%
	if !almostEqual(d2.PacketLossRatePct, 4.0, 1e-6) {
		t.Errorf("PacketLossRatePct = %v, want 4.0", d2.PacketLossRatePct)
	}
	// Jitter buffer delay = (0.5 / 20) * 1000 = 25.0 ms
	if !almostEqual(d2.AvgJitterBufferDelayMs, 25.0, 1e-6) {
		t.Errorf("AvgJitterBufferDelayMs = %v, want 25.0", d2.AvgJitterBufferDelayMs)
	}
	// Concealment = 200 / 2000 * 100 = 10%, active = (200 - 50) / 2000 * 100 = 7.5%
	if !almostEqual(d2.ConcealmentRatePct, 10.0, 1e-6) {
		t.Errorf("ConcealmentRatePct = %v, want 10.0", d2.ConcealmentRatePct)
	}
	if !almostEqual(d2.ActiveConcealmentPct, 7.5, 1e-6) {
		t.Errorf("ActiveConcealmentPct = %v, want 7.5", d2.ActiveConcealmentPct)
	}
	if !almostEqual(d2.AvgJitterMs, 15.0, 1e-6) {
		t.Errorf("AvgJitterMs = %v, want 15.0", d2.AvgJitterMs)
	}
}

func TestAnalyzer_InterleavedDifferentPCIDs(t *testing.T) {
	a := NewAnalyzer()

	// Both pc-A and pc-B use the exact same stream ID "IT01A".
	// Consecutive lines alternate between pc-A and pc-B.
	reports := []model.SnapshotReport{
		{
			PCID:       "pc-A",
			Timestamp:  1000,
			AudioRTTMs: 30,
			InboundStreams: []model.AudioStreamStats{
				{ID: "IT01A", Type: "inbound-rtp", SSRC: 101, PacketsReceived: 100, BytesReceived: 10000, PacketsLost: 1},
			},
		},
		{
			PCID:       "pc-B",
			Timestamp:  1100,
			AudioRTTMs: 60,
			InboundStreams: []model.AudioStreamStats{
				{ID: "IT01A", Type: "inbound-rtp", SSRC: 202, PacketsReceived: 9000, BytesReceived: 900000, PacketsLost: 50},
			},
		},
		{
			PCID:       "pc-A",
			Timestamp:  2000,
			AudioRTTMs: 34,
			InboundStreams: []model.AudioStreamStats{
				{ID: "IT01A", Type: "inbound-rtp", SSRC: 101, PacketsReceived: 150, BytesReceived: 15000, PacketsLost: 1},
			},
		},
		{
			PCID:       "pc-B",
			Timestamp:  2100,
			AudioRTTMs: 70,
			InboundStreams: []model.AudioStreamStats{
				{ID: "IT01A", Type: "inbound-rtp", SSRC: 202, PacketsReceived: 9060, BytesReceived: 906000, PacketsLost: 53},
			},
		},
	}

	if d := a.AddReport(reports[0]); d != nil {
		t.Fatalf("expected nil on first pc-A report")
	}
	if d := a.AddReport(reports[1]); d != nil {
		t.Fatalf("expected nil on first pc-B report even though pc-A preceded it")
	}

	deltaA := a.AddReport(reports[2])
	if deltaA == nil {
		t.Fatalf("expected delta for second pc-A report")
	}
	if deltaA.PCID != "pc-A" || deltaA.PrevTimestamp != 1000 || deltaA.CurrTimestamp != 2000 {
		t.Fatalf("unexpected pc-A timestamps: %+v", deltaA)
	}
	if deltaA.TotalPacketsReceived != 50 || deltaA.TotalBytesReceived != 5000 || deltaA.TotalPacketsLost != 0 {
		t.Errorf("unexpected pc-A deltas: pkts=%d bytes=%d lost=%d", deltaA.TotalPacketsReceived, deltaA.TotalBytesReceived, deltaA.TotalPacketsLost)
	}

	deltaB := a.AddReport(reports[3])
	if deltaB == nil {
		t.Fatalf("expected delta for second pc-B report")
	}
	if deltaB.PCID != "pc-B" || deltaB.PrevTimestamp != 1100 || deltaB.CurrTimestamp != 2100 {
		t.Fatalf("unexpected pc-B timestamps: %+v", deltaB)
	}
	if deltaB.TotalPacketsReceived != 60 || deltaB.TotalBytesReceived != 6000 || deltaB.TotalPacketsLost != 3 {
		t.Errorf("unexpected pc-B deltas: pkts=%d bytes=%d lost=%d", deltaB.TotalPacketsReceived, deltaB.TotalBytesReceived, deltaB.TotalPacketsLost)
	}

	res, err := a.GetResult()
	if err != nil {
		t.Fatalf("GetResult failed: %v", err)
	}
	if res.SnapshotCount != 4 || len(res.PCIDs) != 2 {
		t.Fatalf("unexpected summary: SnapshotCount=%d PCIDs=%v", res.SnapshotCount, res.PCIDs)
	}
	if res.ByPCID["pc-A"].DeltaCount != 1 || res.ByPCID["pc-B"].DeltaCount != 1 {
		t.Errorf("unexpected delta counts: pc-A=%d pc-B=%d", res.ByPCID["pc-A"].DeltaCount, res.ByPCID["pc-B"].DeltaCount)
	}
	if res.ByPCID["pc-A"].TotalPacketsLost != 0 {
		t.Errorf("unchanged packetsLost should yield 0 delta, got %d", res.ByPCID["pc-A"].TotalPacketsLost)
	}
}

func TestAnalyzer_CounterResetSSRCChangeAndNewStream(t *testing.T) {
	a := NewAnalyzer()

	// Snapshot 1: only stream s1
	a.AddReport(model.SnapshotReport{
		PCID:      "pc-1",
		Timestamp: 1000,
		InboundStreams: []model.AudioStreamStats{
			{ID: "s1", Type: "inbound-rtp", SSRC: 111, PacketsReceived: 500, BytesReceived: 50000, PacketsLost: 10},
		},
	})

	// Snapshot 2: s1 has SSRC change (even with higher counters), plus brand new stream s2
	d2 := a.AddReport(model.SnapshotReport{
		PCID:      "pc-1",
		Timestamp: 2000,
		InboundStreams: []model.AudioStreamStats{
			{ID: "s1", Type: "inbound-rtp", SSRC: 999, PacketsReceived: 600, BytesReceived: 60000, PacketsLost: 2},
			{ID: "s2", Type: "inbound-rtp", SSRC: 333, PacketsReceived: 50, BytesReceived: 5000, PacketsLost: 0},
		},
	})
	if d2 == nil {
		t.Fatalf("expected non-nil delta")
	}
	if len(d2.InboundDeltas) != 1 {
		t.Fatalf("expected only s1 delta (s2 is baseline), got %d", len(d2.InboundDeltas))
	}
	if d2.TotalPacketsReceived != 600 || d2.TotalPacketsLost != 2 {
		t.Errorf("expected full counter on SSRC reset (pkts=600, lost=2), got pkts=%d lost=%d", d2.TotalPacketsReceived, d2.TotalPacketsLost)
	}

	// Snapshot 3: s1 has late packet recovery (packetsLost 2 -> 1 while packetsReceived increases); s2 now produces delta
	d3 := a.AddReport(model.SnapshotReport{
		PCID:      "pc-1",
		Timestamp: 3000,
		InboundStreams: []model.AudioStreamStats{
			{ID: "s1", Type: "inbound-rtp", SSRC: 999, PacketsReceived: 650, BytesReceived: 65000, PacketsLost: 1},
			{ID: "s2", Type: "inbound-rtp", SSRC: 333, PacketsReceived: 90, BytesReceived: 9000, PacketsLost: 1},
		},
	})
	if d3 == nil || len(d3.InboundDeltas) != 2 {
		t.Fatalf("expected 2 inbound deltas, got %+v", d3)
	}
	if d3.InboundDeltas[0].PacketsLost != 0 {
		t.Errorf("expected packetsLost decrease on same SSRC to clamp to 0, got %d", d3.InboundDeltas[0].PacketsLost)
	}
	if d3.InboundDeltas[1].PacketsReceived != 40 || d3.InboundDeltas[1].PacketsLost != 1 {
		t.Errorf("unexpected s2 delta: %+v", d3.InboundDeltas[1])
	}
}

func TestAnalyzer_MinuteBuckets(t *testing.T) {
	a := NewAnalyzer()

	// Baseline at t=50s (within minute 0)
	a.AddReport(model.SnapshotReport{
		PCID:       "pc-1",
		Timestamp:  50_000,
		AudioRTTMs: 20,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 1, PacketsReceived: 100, PacketsLost: 0, BytesReceived: 10000, Jitter: 0.010, JitterBufferDelay: 1.0, JitterBufferEmittedCount: 100, ConcealedSamples: 0, SilentConcealedSamples: 0, TotalSamplesReceived: 1000},
		},
		OutboundStreams: []model.AudioStreamStats{
			{ID: "out1", Type: "outbound-rtp", SSRC: 2, PacketsSent: 100, BytesSent: 10000},
		},
	})

	// Delta 1 at t=70s -> minuteTS=60_000 (dt=20s)
	a.AddReport(model.SnapshotReport{
		PCID:       "pc-1",
		Timestamp:  70_000,
		AudioRTTMs: 30,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 1, PacketsReceived: 200, PacketsLost: 0, BytesReceived: 30000, Jitter: 0.010, JitterBufferDelay: 2.0, JitterBufferEmittedCount: 150, ConcealedSamples: 100, SilentConcealedSamples: 0, TotalSamplesReceived: 2000},
		},
		OutboundStreams: []model.AudioStreamStats{
			{ID: "out1", Type: "outbound-rtp", SSRC: 2, PacketsSent: 200, BytesSent: 30000},
		},
	})

	// Delta 2 at t=110s -> same minuteTS=60_000 (dt=40s), RTT=0 missing candidate-pair
	a.AddReport(model.SnapshotReport{
		PCID:       "pc-1",
		Timestamp:  110_000,
		AudioRTTMs: 0,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 1, PacketsReceived: 400, PacketsLost: 4, BytesReceived: 70000, Jitter: 0.030, JitterBufferDelay: 5.0, JitterBufferEmittedCount: 250, ConcealedSamples: 250, SilentConcealedSamples: 50, TotalSamplesReceived: 4000},
		},
		OutboundStreams: []model.AudioStreamStats{
			{ID: "out1", Type: "outbound-rtp", SSRC: 2, PacketsSent: 400, BytesSent: 70000},
		},
	})

	// Delta 3 at t=130s -> next minuteTS=120_000 (dt=20s)
	a.AddReport(model.SnapshotReport{
		PCID:       "pc-1",
		Timestamp:  130_000,
		AudioRTTMs: 50,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 1, PacketsReceived: 450, PacketsLost: 4, BytesReceived: 80000, Jitter: 0.020, JitterBufferDelay: 5.5, JitterBufferEmittedCount: 275, ConcealedSamples: 250, SilentConcealedSamples: 50, TotalSamplesReceived: 5000},
		},
		OutboundStreams: []model.AudioStreamStats{
			{ID: "out1", Type: "outbound-rtp", SSRC: 2, PacketsSent: 450, BytesSent: 80000},
		},
	})

	// Separate idle PCID in minuteTS=60_000
	a.AddReport(model.SnapshotReport{
		PCID:      "pc-idle",
		Timestamp: 65_000,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 9, PacketsReceived: 0, ConcealedSamples: 100, SilentConcealedSamples: 100, TotalSamplesReceived: 100},
		},
	})
	a.AddReport(model.SnapshotReport{
		PCID:      "pc-idle",
		Timestamp: 95_000,
		InboundStreams: []model.AudioStreamStats{
			{ID: "in1", Type: "inbound-rtp", SSRC: 9, PacketsReceived: 0, ConcealedSamples: 500, SilentConcealedSamples: 500, TotalSamplesReceived: 500},
		},
	})

	res, err := a.GetResult()
	if err != nil {
		t.Fatalf("GetResult failed: %v", err)
	}

	pc1 := res.ByPCID["pc-1"]
	if pc1 == nil || len(pc1.Minutes) != 2 {
		t.Fatalf("expected 2 minute buckets for pc-1, got %+v", pc1)
	}

	m1 := pc1.Minutes[0]
	if m1.MinuteTS != 60_000 || m1.DeltaCount != 2 || m1.DeltaDurationMs != 60_000 || !m1.IsActive {
		t.Fatalf("unexpected m1 metadata: %+v", m1)
	}
	// Combined minute 1: pktsRecv=300, lost=4 -> loss = 4/304*100; bytesRecv=60000 over 60000ms -> 8.0 kbps
	if m1.PacketsReceived != 300 || m1.PacketsLost != 4 {
		t.Errorf("unexpected m1 packets: recv=%d lost=%d", m1.PacketsReceived, m1.PacketsLost)
	}
	if !almostEqual(m1.InboundBitrateKbps, 8.0, 1e-6) {
		t.Errorf("m1 InboundBitrateKbps = %v, want 8.0", m1.InboundBitrateKbps)
	}
	if !almostEqual(m1.PacketLossRatePct, (4.0/304.0)*100.0, 1e-6) {
		t.Errorf("m1 PacketLossRatePct = %v", m1.PacketLossRatePct)
	}
	// Jitter buffer: delta delay = 4.0s, delta emitted = 150 -> (4.0/150)*1000
	if !almostEqual(m1.AvgJitterBufferDelayMs, (4.0/150.0)*1000.0, 1e-6) {
		t.Errorf("m1 AvgJitterBufferDelayMs = %v", m1.AvgJitterBufferDelayMs)
	}
	// Active concealment: (250 - 50) / 3000 * 100
	if !almostEqual(m1.ActiveConcealmentRatePct, (200.0/3000.0)*100.0, 1e-6) {
		t.Errorf("m1 ActiveConcealmentRatePct = %v", m1.ActiveConcealmentRatePct)
	}
	// RTT skipped 0 sample -> avg=30, max=30; Jitter avg=(10+30)/2=20, max=30
	if !almostEqual(m1.AudioRTTMs, 30.0, 1e-6) || !almostEqual(m1.JitterMs, 20.0, 1e-6) || !almostEqual(m1.MaxJitterMs, 30.0, 1e-6) {
		t.Errorf("m1 rtt/jitter mismatch: rtt=%v jitter=%v maxJitter=%v", m1.AudioRTTMs, m1.JitterMs, m1.MaxJitterMs)
	}

	m2 := pc1.Minutes[1]
	if m2.MinuteTS != 120_000 || m2.DeltaCount != 1 || m2.DeltaDurationMs != 20_000 {
		t.Fatalf("unexpected m2 metadata: %+v", m2)
	}

	pcIdle := res.ByPCID["pc-idle"]
	if pcIdle == nil || len(pcIdle.Minutes) != 1 || pcIdle.Minutes[0].IsActive {
		t.Fatalf("expected 1 inactive minute bucket for pc-idle, got %+v", pcIdle)
	}

	grouped := GroupDeltasByMinute(pc1.Deltas)
	if len(grouped) != 2 || grouped[0].MinuteTS != 60_000 || grouped[1].MinuteTS != 120_000 {
		t.Fatalf("unexpected GroupDeltasByMinute output: %+v", grouped)
	}
}

func TestAnalyzer_EmptyReturnsError(t *testing.T) {
	a := NewAnalyzer()
	if _, err := a.GetResult(); err == nil {
		t.Fatalf("expected error when no snapshots analyzed")
	}
}
