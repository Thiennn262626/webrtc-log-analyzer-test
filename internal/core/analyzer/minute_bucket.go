package analyzer

import (
	"sort"
	"time"
)

const minuteBucketMs int64 = 60000

// MinuteAudioMetric aggregates consecutive ReportDeltas of a single PCID within a 1-minute bucket.
type MinuteAudioMetric struct {
	PCID            string `json:"pcId" bson:"pcId"`
	MinuteTS        int64  `json:"minuteTs" bson:"minuteTs"`
	MinuteLabel     string `json:"minuteLabel" bson:"minuteLabel"`
	FirstTS         int64  `json:"firstTs" bson:"firstTs"`
	LastTS          int64  `json:"lastTs" bson:"lastTs"`
	DeltaCount      int    `json:"deltaCount" bson:"deltaCount"`
	DeltaDurationMs int64  `json:"deltaDurationMs" bson:"deltaDurationMs"`
	IsActive        bool   `json:"isActive" bson:"isActive"`

	// Aggregated cumulative deltas within this minute
	PacketsSent              int64   `json:"packetsSent" bson:"packetsSent"`
	PacketsReceived          int64   `json:"packetsReceived" bson:"packetsReceived"`
	PacketsLost              int64   `json:"packetsLost" bson:"packetsLost"`
	BytesSent                int64   `json:"bytesSent" bson:"bytesSent"`
	BytesReceived            int64   `json:"bytesReceived" bson:"bytesReceived"`
	ConcealedSamples         int64   `json:"concealedSamples" bson:"concealedSamples"`
	SilentConcealedSamples   int64   `json:"silentConcealedSamples" bson:"silentConcealedSamples"`
	ConcealmentEvents        int64   `json:"concealmentEvents" bson:"concealmentEvents"`
	TotalSamplesReceived     int64   `json:"totalSamplesReceived" bson:"totalSamplesReceived"`
	JitterBufferDelay        float64 `json:"jitterBufferDelay" bson:"jitterBufferDelay"`
	JitterBufferEmittedCount int64   `json:"jitterBufferEmittedCount" bson:"jitterBufferEmittedCount"`
	TotalAudioEnergy         float64 `json:"totalAudioEnergy" bson:"totalAudioEnergy"`

	// Instantaneous metrics averaged / peaked within this minute
	AudioRTTMs    float64 `json:"audio_rtt_ms" bson:"audio_rtt_ms"`
	MaxAudioRTTMs float64 `json:"max_audio_rtt_ms" bson:"max_audio_rtt_ms"`
	JitterMs      float64 `json:"jitterMs" bson:"jitterMs"`
	MaxJitterMs   float64 `json:"maxJitterMs" bson:"maxJitterMs"`
	AudioLevel    float64 `json:"audioLevel" bson:"audioLevel"`

	// Derived metrics recomputed from the minute totals
	PacketLossRatePct        float64 `json:"packetLossRatePct" bson:"packetLossRatePct"`
	InboundBitrateKbps       float64 `json:"inboundBitrateKbps" bson:"inboundBitrateKbps"`
	OutboundBitrateKbps      float64 `json:"outboundBitrateKbps" bson:"outboundBitrateKbps"`
	AvgJitterBufferDelayMs   float64 `json:"avgJitterBufferDelayMs" bson:"avgJitterBufferDelayMs"`
	ConcealmentRatePct       float64 `json:"concealmentRatePct" bson:"concealmentRatePct"`
	ActiveConcealmentRatePct float64 `json:"activeConcealmentRatePct" bson:"activeConcealmentRatePct"`

	rttSum      float64
	rttCount    int
	jitterSum   float64
	jitterCount int
	levelSum    float64
	levelCount  int
}

func alignToMinuteTS(tsMs int64) int64 {
	if tsMs <= 0 {
		return 0
	}
	return (tsMs / minuteBucketMs) * minuteBucketMs
}

func newMinuteAudioMetric(pcID string, minuteTS int64) *MinuteAudioMetric {
	var label string
	if minuteTS > 0 {
		label = time.UnixMilli(minuteTS).UTC().Format(time.RFC3339)
	}
	return &MinuteAudioMetric{
		PCID:        pcID,
		MinuteTS:    minuteTS,
		MinuteLabel: label,
	}
}

func (m *MinuteAudioMetric) addDelta(d ReportDelta) {
	m.DeltaCount++
	m.DeltaDurationMs += d.DeltaDurationMs
	updateTimestampBounds(&m.FirstTS, &m.LastTS, d.CurrTimestamp)

	m.PacketsSent += d.TotalPacketsSent
	m.PacketsReceived += d.TotalPacketsReceived
	m.PacketsLost += d.TotalPacketsLost
	m.BytesSent += d.TotalBytesSent
	m.BytesReceived += d.TotalBytesReceived
	m.ConcealedSamples += d.TotalConcealedSamples
	m.SilentConcealedSamples += d.TotalSilentConcealedSamples
	m.ConcealmentEvents += d.TotalConcealmentEvents
	m.TotalSamplesReceived += d.TotalSamplesReceived
	m.JitterBufferDelay += d.TotalJitterBufferDelay
	m.JitterBufferEmittedCount += d.TotalJitterBufferEmittedCount
	m.TotalAudioEnergy += d.TotalAudioEnergy

	if d.AudioRTTMs > 0 {
		m.rttSum += d.AudioRTTMs
		m.rttCount++
		m.AudioRTTMs = m.rttSum / float64(m.rttCount)
		if d.AudioRTTMs > m.MaxAudioRTTMs {
			m.MaxAudioRTTMs = d.AudioRTTMs
		}
	}

	if len(d.InboundDeltas) > 0 {
		m.jitterSum += d.AvgJitterMs
		m.jitterCount++
		m.JitterMs = m.jitterSum / float64(m.jitterCount)
		if d.AvgJitterMs > m.MaxJitterMs {
			m.MaxJitterMs = d.AvgJitterMs
		}

		m.levelSum += d.AvgAudioLevel
		m.levelCount++
		m.AudioLevel = m.levelSum / float64(m.levelCount)
	}

	m.IsActive = m.PacketsReceived > 0 || m.PacketsSent > 0 || m.TotalAudioEnergy > 0
	m.PacketLossRatePct = packetLossRatePct(m.PacketsLost, m.PacketsReceived)
	m.InboundBitrateKbps = bitrateKbps(m.BytesReceived, float64(m.DeltaDurationMs))
	m.OutboundBitrateKbps = bitrateKbps(m.BytesSent, float64(m.DeltaDurationMs))
	m.AvgJitterBufferDelayMs = avgJitterBufferDelayMs(m.JitterBufferDelay, m.JitterBufferEmittedCount)
	m.ConcealmentRatePct, m.ActiveConcealmentRatePct = concealmentRatesPct(
		m.ConcealedSamples,
		m.SilentConcealedSamples,
		m.TotalSamplesReceived,
	)
}

// GroupDeltasByMinute groups a slice of ReportDeltas by (PCID, 1-minute bucket) sorted by PCID and MinuteTS.
func GroupDeltasByMinute(deltas []ReportDelta) []*MinuteAudioMetric {
	type bucketKey struct {
		pcID     string
		minuteTS int64
	}

	buckets := make(map[bucketKey]*MinuteAudioMetric)
	out := make([]*MinuteAudioMetric, 0)

	for _, d := range deltas {
		minTS := alignToMinuteTS(d.CurrTimestamp)
		key := bucketKey{pcID: d.PCID, minuteTS: minTS}
		bucket, ok := buckets[key]
		if !ok {
			bucket = newMinuteAudioMetric(d.PCID, minTS)
			buckets[key] = bucket
			out = append(out, bucket)
		}
		bucket.addDelta(d)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].PCID != out[j].PCID {
			return out[i].PCID < out[j].PCID
		}
		return out[i].MinuteTS < out[j].MinuteTS
	})

	return out
}
