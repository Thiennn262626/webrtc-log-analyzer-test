package scorer

import "webrtc-log-analyzer/internal/core/analyzer"

// FormulaInfo describes a scoring formula for registry listing and comparison.
type FormulaInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// MetricBreakdown holds normalized 0-100 sub-scores per audio quality dimension.
type MetricBreakdown struct {
	PacketLoss        float64 `json:"packetLoss"`
	RTT               float64 `json:"rtt"`
	Jitter            float64 `json:"jitter"`
	JitterBufferDelay float64 `json:"jitterBufferDelay"`
	Concealment       float64 `json:"concealment"`
	Bitrate           float64 `json:"bitrate"`
	AudioActivity     float64 `json:"audioActivity"`
}

// ScoreResult is the output of evaluating a single 1-minute metric bucket with a formula.
type ScoreResult struct {
	FormulaID   string          `json:"formulaId"`
	FormulaName string          `json:"formulaName"`
	Score       float64         `json:"score"` // 0 - 100
	MOS         float64         `json:"mos"`   // 1.0 - 4.5 (0 when idle)
	Grade       string          `json:"grade"`
	IsActive    bool            `json:"isActive"`
	Bottleneck  string          `json:"bottleneck"`
	Breakdown   MetricBreakdown `json:"breakdown"`
}

// Formula defines the Strategy interface for scoring a 1-minute WebRTC audio bucket.
type Formula interface {
	Info() FormulaInfo
	ScoreMinute(m *analyzer.MinuteAudioMetric) ScoreResult
}

// MinuteScore pairs a 1-minute bucket's key metrics with its ScoreResult.
type MinuteScore struct {
	PCID               string      `json:"pcId"`
	MinuteTS           int64       `json:"minuteTs"`
	MinuteLabel        string      `json:"minuteLabel"`
	DeltaCount         int         `json:"deltaCount"`
	DeltaDurationMs    int64       `json:"deltaDurationMs"`
	PacketLossRatePct  float64     `json:"packetLossRatePct"`
	AudioRTTMs         float64     `json:"audio_rtt_ms"`
	JitterMs           float64     `json:"jitterMs"`
	JitterBufferMs     float64     `json:"avgJitterBufferDelayMs"`
	ActiveConcealPct   float64     `json:"activeConcealmentRatePct"`
	InboundBitrateKbps float64     `json:"inboundBitrateKbps"`
	OutboundBitrateKbps float64    `json:"outboundBitrateKbps"`
	Result             ScoreResult `json:"result"`
}

// PCScoreReport summarizes scores for one PCID (one participant stream session) under one formula.
type PCScoreReport struct {
	PCID             string          `json:"pcId"`
	FormulaID        string          `json:"formulaId"`
	SnapshotCount    int             `json:"snapshotCount"`
	DeltaCount       int             `json:"deltaCount"`
	TotalMinutes     int             `json:"totalMinutes"`
	ActiveMinutes    int             `json:"activeMinutes"`
	BadMinutes       int             `json:"badMinutes"`
	AvgScore         float64         `json:"avgScore"`
	MinScore         float64         `json:"minScore"`
	P10Score         float64         `json:"p10Score"`
	AvgMOS           float64         `json:"avgMos"`
	MinMOS           float64         `json:"minMos"`
	Grade            string          `json:"grade"`
	AverageBreakdown MetricBreakdown `json:"averageBreakdown"`
	Minutes          []MinuteScore   `json:"minutes"`
}

// RoomMinuteScore aggregates scores across all active participants in a room at one minute bucket.
type RoomMinuteScore struct {
	MinuteTS    int64   `json:"minuteTs"`
	MinuteLabel string  `json:"minuteLabel"`
	TotalPCs    int     `json:"totalPcs"`
	ActivePCs   int     `json:"activePcs"`
	BadPCs      int     `json:"badPcs"`
	AvgScore    float64 `json:"avgScore"`
	MinScore    float64 `json:"minScore"`
	P10Score    float64 `json:"p10Score"`
	RiskScore   float64 `json:"riskScore"` // 0.6*Avg + 0.4*P10
	AvgMOS      float64 `json:"avgMos"`
	MinMOS      float64 `json:"minMos"`
	Grade       string  `json:"grade"`
	IsActive    bool    `json:"isActive"`
}

// RoomScoreSummary aggregates the overall meeting/room quality across all active PC-minutes.
type RoomScoreSummary struct {
	FormulaID         string            `json:"formulaId"`
	FormulaName       string            `json:"formulaName"`
	TotalPCs          int               `json:"totalPcs"`
	ActivePCs         int               `json:"activePcs"`
	TotalMinutes      int               `json:"totalMinutes"`
	ActivePCMinutes   int               `json:"activePcMinutes"`
	BadPCMinutes      int               `json:"badPcMinutes"`
	BadMinuteRatioPct float64           `json:"badMinuteRatioPct"`
	AvgScore          float64           `json:"avgScore"`
	MinScore          float64           `json:"minScore"`
	P10Score          float64           `json:"p10Score"`
	RiskScore         float64           `json:"riskScore"`
	AvgMOS            float64           `json:"avgMos"`
	MinMOS            float64           `json:"minMos"`
	Grade             string            `json:"grade"`
	Timeline          []RoomMinuteScore `json:"timeline"`
}

// AnalysisScoreReport contains full user (per-PCID) and room-level scores for one formula.
type AnalysisScoreReport struct {
	Formula InfoWrapper               `json:"formula"`
	Room    RoomScoreSummary          `json:"room"`
	ByPCID  map[string]*PCScoreReport `json:"byPcId"`
}

// InfoWrapper embeds FormulaInfo for clean JSON naming.
type InfoWrapper = FormulaInfo

// ComparisonReport compares multiple formulas on the same analyzed dataset.
type ComparisonReport struct {
	PCIDs   []string                        `json:"pcIds"`
	Results map[string]*AnalysisScoreReport `json:"results"` // keyed by formulaId
	Order   []string                        `json:"order"`
}
