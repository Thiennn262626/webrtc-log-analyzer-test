package model

type AudioStreamStats struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"` // "inbound-rtp" or "outbound-rtp"
	Kind      string  `json:"kind"` // "audio"
	SSRC      uint32  `json:"ssrc"`
	Timestamp float64 `json:"timestamp"`

	// Packets & Bytes
	PacketsSent     int64 `json:"packetsSent"`
	PacketsReceived int64 `json:"packetsReceived"`
	PacketsLost     int64 `json:"packetsLost"`
	BytesSent       int64 `json:"bytesSent"`
	BytesReceived   int64 `json:"bytesReceived"`

	// Jitter & Buffer
	Jitter                   float64 `json:"jitter"`
	JitterBufferDelay        float64 `json:"jitterBufferDelay"`
	JitterBufferEmittedCount int64   `json:"jitterBufferEmittedCount"`

	// Concealment
	ConcealedSamples       int64 `json:"concealedSamples"`
	SilentConcealedSamples int64 `json:"silentConcealedSamples"`
	ConcealmentEvents      int64 `json:"concealmentEvents"`

	// Audio Level & Energy
	AudioLevel           float64 `json:"audioLevel"`
	TotalSamplesReceived int64   `json:"totalSamplesReceived"`
	TotalAudioEnergy     float64 `json:"totalAudioEnergy"`

	// RTT (derived from candidate-pair or remote-inbound-rtp) in milliseconds
	AudioRTTMs float64 `json:"audio_rtt_ms"`
}

type SnapshotReport struct {
	PCID            string             `json:"pcId"`
	Timestamp       int64              `json:"ts"`
	AudioRTTMs      float64            `json:"audio_rtt_ms"`
	InboundStreams  []AudioStreamStats `json:"inboundStreams"`
	OutboundStreams []AudioStreamStats `json:"outboundStreams"`

	TotalPacketsSent      int64   `json:"totalPacketsSent"`
	TotalPacketsReceived  int64   `json:"totalPacketsReceived"`
	TotalPacketsLost      int64   `json:"totalPacketsLost"`
	TotalBytesSent        int64   `json:"totalBytesSent"`
	TotalBytesReceived    int64   `json:"totalBytesReceived"`
	AvgJitter             float64 `json:"avgJitter"`
	AvgAudioLevel         float64 `json:"avgAudioLevel"`
	TotalConcealedSamples int64   `json:"totalConcealedSamples"`
}
