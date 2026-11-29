package analyzer

import (
	"fmt"
	"webrtc-log-analyzer/internal/core/model"
)

// StreamDelta represents the per-stream delta and interval metrics between two consecutive snapshots of the same stream.
type StreamDelta struct {
	ID              string  `json:"id"`
	Type            string  `json:"type"` // "inbound-rtp" or "outbound-rtp"
	Kind            string  `json:"kind"` // "audio"
	SSRC            uint32  `json:"ssrc"`
	PrevTimestamp   float64 `json:"prevTimestamp"`
	CurrTimestamp   float64 `json:"currTimestamp"`
	DeltaDurationMs float64 `json:"deltaDurationMs"`

	// Cumulative counter deltas
	PacketsSent              int64   `json:"packetsSent"`
	PacketsReceived          int64   `json:"packetsReceived"`
	PacketsLost              int64   `json:"packetsLost"`
	BytesSent                int64   `json:"bytesSent"`
	BytesReceived            int64   `json:"bytesReceived"`
	JitterBufferDelay        float64 `json:"jitterBufferDelay"`
	JitterBufferEmittedCount int64   `json:"jitterBufferEmittedCount"`
	ConcealedSamples         int64   `json:"concealedSamples"`
	SilentConcealedSamples   int64   `json:"silentConcealedSamples"`
	ConcealmentEvents        int64   `json:"concealmentEvents"`
	TotalSamplesReceived     int64   `json:"totalSamplesReceived"`
	TotalAudioEnergy         float64 `json:"totalAudioEnergy"`

	// Instantaneous values from the current snapshot
	Jitter     float64 `json:"jitter"`
	JitterMs   float64 `json:"jitterMs"`
	AudioLevel float64 `json:"audioLevel"`
	AudioRTTMs float64 `json:"audio_rtt_ms"`

	// Derived interval metrics
	PacketLossRatePct      float64 `json:"packetLossRatePct"`
	BitrateKbps            float64 `json:"bitrateKbps"`
	AvgJitterBufferDelayMs float64 `json:"avgJitterBufferDelayMs"`
	ConcealmentRatePct     float64 `json:"concealmentRatePct"`
	ActiveConcealmentPct   float64 `json:"activeConcealmentRatePct"`
}

// ReportDelta represents the delta between two consecutive SnapshotReports belonging to the same PCID.
type ReportDelta struct {
	PCID            string        `json:"pcId"`
	PrevTimestamp   int64         `json:"prevTs"`
	CurrTimestamp   int64         `json:"currTs"`
	DeltaDurationMs int64         `json:"deltaDurationMs"`
	AudioRTTMs      float64       `json:"audio_rtt_ms"`
	InboundDeltas   []StreamDelta `json:"inboundDeltas"`
	OutboundDeltas  []StreamDelta `json:"outboundDeltas"`

	// Aggregated counter deltas across matched streams of this PCID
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

	// Derived metrics for this interval
	AvgJitterMs            float64 `json:"avgJitterMs"`
	AvgAudioLevel          float64 `json:"avgAudioLevel"`
	PacketLossRatePct      float64 `json:"packetLossRatePct"`
	InboundBitrateKbps     float64 `json:"inboundBitrateKbps"`
	OutboundBitrateKbps    float64 `json:"outboundBitrateKbps"`
	AvgJitterBufferDelayMs float64 `json:"avgJitterBufferDelayMs"`
	ConcealmentRatePct     float64 `json:"concealmentRatePct"`
	ActiveConcealmentPct   float64 `json:"activeConcealmentRatePct"`
}

func streamKey(s model.AudioStreamStats, defaultType string) string {
	streamType := s.Type
	if streamType == "" {
		streamType = defaultType
	}
	if s.ID != "" {
		return streamType + "|" + s.ID
	}
	return fmt.Sprintf("%s|ssrc:%d", streamType, s.SSRC)
}

// CalculateStreamDelta computes the counter deltas and interval metrics between two consecutive snapshots of a stream.
func CalculateStreamDelta(curr, prev model.AudioStreamStats, fallbackDurationMs int64, f Formula) StreamDelta {
	deltaDurationMs := float64(fallbackDurationMs)
	if curr.Timestamp > 0 && prev.Timestamp > 0 && curr.Timestamp > prev.Timestamp {
		deltaDurationMs = curr.Timestamp - prev.Timestamp
	}
	if deltaDurationMs < 0 {
		deltaDurationMs = 0
	}

	ssrcChanged := prev.SSRC != 0 && curr.SSRC != 0 && prev.SSRC != curr.SSRC

	sd := StreamDelta{
		ID:              curr.ID,
		Type:            curr.Type,
		Kind:            curr.Kind,
		SSRC:            curr.SSRC,
		PrevTimestamp:   prev.Timestamp,
		CurrTimestamp:   curr.Timestamp,
		DeltaDurationMs: deltaDurationMs,
		Jitter:          curr.Jitter,
		JitterMs:        curr.Jitter * 1000.0,
		AudioLevel:      curr.AudioLevel,
		AudioRTTMs:      curr.AudioRTTMs,
	}

	if ssrcChanged {
		sd.PacketsSent = maxZeroInt(curr.PacketsSent)
		sd.PacketsReceived = maxZeroInt(curr.PacketsReceived)
		sd.PacketsLost = maxZeroInt(curr.PacketsLost)
		sd.BytesSent = maxZeroInt(curr.BytesSent)
		sd.BytesReceived = maxZeroInt(curr.BytesReceived)
		sd.JitterBufferDelay = maxZeroFloat(curr.JitterBufferDelay)
		sd.JitterBufferEmittedCount = maxZeroInt(curr.JitterBufferEmittedCount)
		sd.ConcealedSamples = maxZeroInt(curr.ConcealedSamples)
		sd.SilentConcealedSamples = maxZeroInt(curr.SilentConcealedSamples)
		sd.ConcealmentEvents = maxZeroInt(curr.ConcealmentEvents)
		sd.TotalSamplesReceived = maxZeroInt(curr.TotalSamplesReceived)
		sd.TotalAudioEnergy = maxZeroFloat(curr.TotalAudioEnergy)
	} else {
		sd.PacketsSent = f.DeltaI(curr.PacketsSent, prev.PacketsSent)
		sd.PacketsReceived = f.DeltaI(curr.PacketsReceived, prev.PacketsReceived)
		sd.PacketsLost = deltaPacketsLost(curr.PacketsLost, prev.PacketsLost, curr.PacketsReceived < prev.PacketsReceived)
		sd.BytesSent = f.DeltaI(curr.BytesSent, prev.BytesSent)
		sd.BytesReceived = f.DeltaI(curr.BytesReceived, prev.BytesReceived)
		sd.JitterBufferDelay = f.DeltaF(curr.JitterBufferDelay, prev.JitterBufferDelay)
		sd.JitterBufferEmittedCount = f.DeltaI(curr.JitterBufferEmittedCount, prev.JitterBufferEmittedCount)
		sd.ConcealedSamples = f.DeltaI(curr.ConcealedSamples, prev.ConcealedSamples)
		sd.SilentConcealedSamples = f.DeltaI(curr.SilentConcealedSamples, prev.SilentConcealedSamples)
		sd.ConcealmentEvents = f.DeltaI(curr.ConcealmentEvents, prev.ConcealmentEvents)
		sd.TotalSamplesReceived = f.DeltaI(curr.TotalSamplesReceived, prev.TotalSamplesReceived)
		sd.TotalAudioEnergy = f.DeltaF(curr.TotalAudioEnergy, prev.TotalAudioEnergy)
	}

	sd.PacketLossRatePct = packetLossRatePct(sd.PacketsLost, sd.PacketsReceived)
	if sd.Type == "outbound-rtp" {
		sd.BitrateKbps = bitrateKbps(sd.BytesSent, sd.DeltaDurationMs)
	} else {
		sd.BitrateKbps = bitrateKbps(sd.BytesReceived, sd.DeltaDurationMs)
	}
	sd.AvgJitterBufferDelayMs = avgJitterBufferDelayMs(sd.JitterBufferDelay, sd.JitterBufferEmittedCount)
	sd.ConcealmentRatePct, sd.ActiveConcealmentPct = concealmentRatesPct(
		sd.ConcealedSamples,
		sd.SilentConcealedSamples,
		sd.TotalSamplesReceived,
	)

	return sd
}

// CalculateReportDelta computes the delta between two consecutive SnapshotReports of the same PCID.
func CalculateReportDelta(
	curr, prev model.SnapshotReport,
	prevStreams map[string]model.AudioStreamStats,
	f Formula,
) ReportDelta {
	deltaDurationMs := curr.Timestamp - prev.Timestamp
	if deltaDurationMs < 0 {
		deltaDurationMs = 0
	}

	rd := ReportDelta{
		PCID:            curr.PCID,
		PrevTimestamp:   prev.Timestamp,
		CurrTimestamp:   curr.Timestamp,
		DeltaDurationMs: deltaDurationMs,
		AudioRTTMs:      curr.AudioRTTMs,
	}

	var totalJitterMs float64
	var totalAudioLevel float64

	for _, currStream := range curr.InboundStreams {
		if currStream.Type == "" {
			currStream.Type = "inbound-rtp"
		}
		prevStream, ok := prevStreams[streamKey(currStream, "inbound-rtp")]
		if !ok {
			continue
		}
		sd := CalculateStreamDelta(currStream, prevStream, deltaDurationMs, f)
		rd.InboundDeltas = append(rd.InboundDeltas, sd)

		rd.TotalPacketsReceived += sd.PacketsReceived
		rd.TotalPacketsLost += sd.PacketsLost
		rd.TotalBytesReceived += sd.BytesReceived
		rd.TotalConcealedSamples += sd.ConcealedSamples
		rd.TotalSilentConcealedSamples += sd.SilentConcealedSamples
		rd.TotalConcealmentEvents += sd.ConcealmentEvents
		rd.TotalSamplesReceived += sd.TotalSamplesReceived
		rd.TotalJitterBufferDelay += sd.JitterBufferDelay
		rd.TotalJitterBufferEmittedCount += sd.JitterBufferEmittedCount
		rd.TotalAudioEnergy += sd.TotalAudioEnergy

		totalJitterMs += sd.JitterMs
		totalAudioLevel += sd.AudioLevel
	}

	for _, currStream := range curr.OutboundStreams {
		if currStream.Type == "" {
			currStream.Type = "outbound-rtp"
		}
		prevStream, ok := prevStreams[streamKey(currStream, "outbound-rtp")]
		if !ok {
			continue
		}
		sd := CalculateStreamDelta(currStream, prevStream, deltaDurationMs, f)
		rd.OutboundDeltas = append(rd.OutboundDeltas, sd)

		rd.TotalPacketsSent += sd.PacketsSent
		rd.TotalBytesSent += sd.BytesSent
	}

	if n := len(rd.InboundDeltas); n > 0 {
		rd.AvgJitterMs = totalJitterMs / float64(n)
		rd.AvgAudioLevel = totalAudioLevel / float64(n)
	} else {
		rd.AvgJitterMs = curr.AvgJitter * 1000.0
		rd.AvgAudioLevel = curr.AvgAudioLevel
	}

	rd.PacketLossRatePct = packetLossRatePct(rd.TotalPacketsLost, rd.TotalPacketsReceived)
	rd.InboundBitrateKbps = bitrateKbps(rd.TotalBytesReceived, float64(rd.DeltaDurationMs))
	rd.OutboundBitrateKbps = bitrateKbps(rd.TotalBytesSent, float64(rd.DeltaDurationMs))
	rd.AvgJitterBufferDelayMs = avgJitterBufferDelayMs(rd.TotalJitterBufferDelay, rd.TotalJitterBufferEmittedCount)
	rd.ConcealmentRatePct, rd.ActiveConcealmentPct = concealmentRatesPct(
		rd.TotalConcealedSamples,
		rd.TotalSilentConcealedSamples,
		rd.TotalSamplesReceived,
	)

	return rd
}

func deltaPacketsLost(curr, prev int64, streamReset bool) int64 {
	if streamReset {
		return maxZeroInt(curr)
	}
	if curr >= prev {
		return maxZeroInt(curr - prev)
	}
	// Late/reordered packets can cause cumulative packetsLost to decrease slightly on the same stream.
	return 0
}

func packetLossRatePct(lost, received int64) float64 {
	total := received + lost
	if total <= 0 {
		return 0
	}
	return (float64(lost) / float64(total)) * 100.0
}

func bitrateKbps(bytes int64, durationMs float64) float64 {
	if durationMs <= 0 || bytes <= 0 {
		return 0
	}
	return (float64(bytes) * 8.0) / durationMs
}

func avgJitterBufferDelayMs(delaySec float64, emitted int64) float64 {
	if emitted <= 0 || delaySec <= 0 {
		return 0
	}
	return (delaySec / float64(emitted)) * 1000.0
}

func concealmentRatesPct(concealed, silentConcealed, totalSamples int64) (float64, float64) {
	if totalSamples <= 0 || concealed <= 0 {
		return 0, 0
	}
	totalPct := (float64(concealed) / float64(totalSamples)) * 100.0
	active := concealed - silentConcealed
	if active < 0 {
		active = 0
	}
	activePct := (float64(active) / float64(totalSamples)) * 100.0
	return totalPct, activePct
}

func maxZeroInt(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

func maxZeroFloat(v float64) float64 {
	if v < 0 {
		return 0
	}
	return v
}
