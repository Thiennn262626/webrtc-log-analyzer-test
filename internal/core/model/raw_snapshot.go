package model

// RawStatsEntry represents a generic entry in the WebRTC "stats" array.
type RawStatsEntry struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"`
	Kind      string  `json:"kind"`
	MediaType string  `json:"mediaType"`
	Timestamp float64 `json:"timestamp"`
	SSRC      uint32  `json:"ssrc"`

	// candidate-pair fields
	Nominated            bool    `json:"nominated"`
	State                string  `json:"state"`
	CurrentRoundTripTime float64 `json:"currentRoundTripTime"`
	TotalRoundTripTime   float64 `json:"totalRoundTripTime"`

	// RTP Packet & Byte counters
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
}

// RawLineSnapshot represents the top-level JSON structure of each log line.
type RawLineSnapshot struct {
	PCID  string          `json:"pcId"`
	TS    int64           `json:"ts"`
	Stats []RawStatsEntry `json:"stats"`
}
