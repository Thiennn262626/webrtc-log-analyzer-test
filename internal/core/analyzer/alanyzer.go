package analyzer

import (
	"errors"
	"sort"
	"webrtc-log-analyzer/internal/core/model"
)

// PCAnalysisResult holds aggregated delta statistics and interval deltas for a single PCID.
type PCAnalysisResult struct {
	PCID          string               `json:"pcId"`
	SnapshotCount int                  `json:"snapshotCount"`
	DeltaCount    int                  `json:"deltaCount"`
	FirstTS       int64                `json:"firstTs"`
	LastTS        int64                `json:"lastTs"`
	DurationMs    int64                `json:"durationMs"`
	Deltas        []ReportDelta        `json:"deltas"`
	Minutes       []*MinuteAudioMetric `json:"minutes"`

	TotalPacketsSent              int64   `json:"totalPacketsSent"`
	TotalPacketsReceived          int64   `json:"totalPacketsReceived"`
	TotalPacketsLost              int64   `json:"totalPacketsLost"`
	TotalBytesSent                int64   `json:"totalBytesSent"`
	TotalBytesReceived            int64   `json:"totalBytesReceived"`
	TotalConcealedSamples         int64   `json:"totalConcealedSamples"`
	TotalSilentConcealedSamples   int64   `json:"totalSilentConcealedSamples"`
	TotalConcealmentEvents        int64   `json:"totalConcealmentEvents"`
	TotalSamplesReceived          int64   `json:"totalSamplesReceived"`
	TotalJitterBufferDelay        float64 `json:"totalJitterBufferDelay"`
	TotalJitterBufferEmittedCount int64   `json:"totalJitterBufferEmittedCount"`
	TotalAudioEnergy              float64 `json:"totalAudioEnergy"`

	AvgRTTMs               float64 `json:"avgRttMs"`
	AvgJitterMs            float64 `json:"avgJitterMs"`
	PacketLossRatePct      float64 `json:"packetLossRatePct"`
	InboundBitrateKbps     float64 `json:"inboundBitrateKbps"`
	OutboundBitrateKbps    float64 `json:"outboundBitrateKbps"`
	AvgJitterBufferDelayMs float64 `json:"avgJitterBufferDelayMs"`
	ConcealmentRatePct     float64 `json:"concealmentRatePct"`
	ActiveConcealmentPct   float64 `json:"activeConcealmentRatePct"`

	rttSum          float64
	rttCount        int
	jitterMsSum     float64
	jitterCount     int
	totalDeltaDurMs int64
	minuteMap       map[int64]*MinuteAudioMetric
}

func (r *PCAnalysisResult) applyDelta(d ReportDelta) {
	r.Deltas = append(r.Deltas, d)
	r.DeltaCount++
	r.totalDeltaDurMs += d.DeltaDurationMs

	if r.minuteMap == nil {
		r.minuteMap = make(map[int64]*MinuteAudioMetric)
	}
	minTS := alignToMinuteTS(d.CurrTimestamp)
	bucket, exists := r.minuteMap[minTS]
	if !exists {
		bucket = newMinuteAudioMetric(d.PCID, minTS)
		r.minuteMap[minTS] = bucket
		r.Minutes = append(r.Minutes, bucket)
	}
	bucket.addDelta(d)

	r.TotalPacketsSent += d.TotalPacketsSent
	r.TotalPacketsReceived += d.TotalPacketsReceived
	r.TotalPacketsLost += d.TotalPacketsLost
	r.TotalBytesSent += d.TotalBytesSent
	r.TotalBytesReceived += d.TotalBytesReceived
	r.TotalConcealedSamples += d.TotalConcealedSamples
	r.TotalSilentConcealedSamples += d.TotalSilentConcealedSamples
	r.TotalConcealmentEvents += d.TotalConcealmentEvents
	r.TotalSamplesReceived += d.TotalSamplesReceived
	r.TotalJitterBufferDelay += d.TotalJitterBufferDelay
	r.TotalJitterBufferEmittedCount += d.TotalJitterBufferEmittedCount
	r.TotalAudioEnergy += d.TotalAudioEnergy

	if d.AudioRTTMs > 0 {
		r.rttSum += d.AudioRTTMs
		r.rttCount++
		r.AvgRTTMs = r.rttSum / float64(r.rttCount)
	}
	if len(d.InboundDeltas) > 0 {
		r.jitterMsSum += d.AvgJitterMs
		r.jitterCount++
		r.AvgJitterMs = r.jitterMsSum / float64(r.jitterCount)
	}

	r.PacketLossRatePct = packetLossRatePct(r.TotalPacketsLost, r.TotalPacketsReceived)
	r.InboundBitrateKbps = bitrateKbps(r.TotalBytesReceived, float64(r.totalDeltaDurMs))
	r.OutboundBitrateKbps = bitrateKbps(r.TotalBytesSent, float64(r.totalDeltaDurMs))
	r.AvgJitterBufferDelayMs = avgJitterBufferDelayMs(r.TotalJitterBufferDelay, r.TotalJitterBufferEmittedCount)
	r.ConcealmentRatePct, r.ActiveConcealmentPct = concealmentRatesPct(
		r.TotalConcealedSamples,
		r.TotalSilentConcealedSamples,
		r.TotalSamplesReceived,
	)
}

// AnalysisResult summarizes all analyzed snapshots and per-PCID consecutive report deltas.
type AnalysisResult struct {
	SnapshotCount int                          `json:"snapshotCount"`
	FirstTS       int64                        `json:"firstTs"`
	LastTS        int64                        `json:"lastTs"`
	DurationMs    int64                        `json:"durationMs"`
	PCIDs         []string                     `json:"pcIds"`
	ByPCID        map[string]*PCAnalysisResult `json:"byPcId"`
}

// Analyzer processes WebRTC snapshot reports sequentially and computes per-PCID consecutive deltas.
type Analyzer struct {
	prevStreams   map[string]map[string]model.AudioStreamStats
	prevReports   map[string]model.SnapshotReport
	pcIDs         map[string]struct{}
	pcResults     map[string]*PCAnalysisResult
	snapshotCount int
	firstTS       int64
	lastTS        int64
	formula       Formula
}

// NewAnalyzer creates a new Analyzer with initialized per-PCID tracking state.
func NewAnalyzer() *Analyzer {
	return &Analyzer{
		prevStreams: make(map[string]map[string]model.AudioStreamStats),
		prevReports: make(map[string]model.SnapshotReport),
		pcIDs:       make(map[string]struct{}),
		pcResults:   make(map[string]*PCAnalysisResult),
	}
}

// AddReport ingests one SnapshotReport, isolating state by PCID, and returns the ReportDelta against the
// previous report of the same PCID (or nil if this is the first report for that PCID).
func (a *Analyzer) AddReport(report model.SnapshotReport) *ReportDelta {
	if report.PCID == "" {
		return nil
	}

	a.snapshotCount++
	a.pcIDs[report.PCID] = struct{}{}
	updateTimestampBounds(&a.firstTS, &a.lastTS, report.Timestamp)

	pcRes, exists := a.pcResults[report.PCID]
	if !exists {
		pcRes = &PCAnalysisResult{PCID: report.PCID}
		a.pcResults[report.PCID] = pcRes
	}

	pcRes.SnapshotCount++
	updateTimestampBounds(&pcRes.FirstTS, &pcRes.LastTS, report.Timestamp)
	if pcRes.LastTS > pcRes.FirstTS {
		pcRes.DurationMs = pcRes.LastTS - pcRes.FirstTS
	}

	pcPrevStreams, ok := a.prevStreams[report.PCID]
	if !ok {
		pcPrevStreams = make(map[string]model.AudioStreamStats)
		a.prevStreams[report.PCID] = pcPrevStreams
	}

	prevReport, hasPrev := a.prevReports[report.PCID]
	if !hasPrev {
		a.prevReports[report.PCID] = report
		saveReportStreams(pcPrevStreams, report)
		return nil
	}

	delta := CalculateReportDelta(report, prevReport, pcPrevStreams, a.formula)
	a.prevReports[report.PCID] = report
	saveReportStreams(pcPrevStreams, report)
	pcRes.applyDelta(delta)

	return &delta
}

// GetResult returns the aggregated analysis result across all observed PCIDs.
func (a *Analyzer) GetResult() (*AnalysisResult, error) {
	if a.snapshotCount == 0 {
		return nil, errors.New("no valid snapshots analyzed")
	}

	pcIDs := make([]string, 0, len(a.pcIDs))
	for pcID := range a.pcIDs {
		pcIDs = append(pcIDs, pcID)
		if pcRes := a.pcResults[pcID]; pcRes != nil && len(pcRes.Minutes) > 1 {
			sort.Slice(pcRes.Minutes, func(i, j int) bool {
				return pcRes.Minutes[i].MinuteTS < pcRes.Minutes[j].MinuteTS
			})
		}
	}
	sort.Strings(pcIDs)

	var durationMs int64
	if a.lastTS > a.firstTS {
		durationMs = a.lastTS - a.firstTS
	}

	return &AnalysisResult{
		SnapshotCount: a.snapshotCount,
		FirstTS:       a.firstTS,
		LastTS:        a.lastTS,
		DurationMs:    durationMs,
		PCIDs:         pcIDs,
		ByPCID:        a.pcResults,
	}, nil
}

func saveReportStreams(dst map[string]model.AudioStreamStats, report model.SnapshotReport) {
	for _, s := range report.InboundStreams {
		if s.Type == "" {
			s.Type = "inbound-rtp"
		}
		dst[streamKey(s, "inbound-rtp")] = s
	}
	for _, s := range report.OutboundStreams {
		if s.Type == "" {
			s.Type = "outbound-rtp"
		}
		dst[streamKey(s, "outbound-rtp")] = s
	}
}

func updateTimestampBounds(first, last *int64, ts int64) {
	if ts <= 0 {
		return
	}
	if *first == 0 || ts < *first {
		*first = ts
	}
	if ts > *last {
		*last = ts
	}
}
