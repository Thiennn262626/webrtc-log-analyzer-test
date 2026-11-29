package scorer

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"webrtc-log-analyzer/internal/core/analyzer"
)

// Registry manages registered scoring formulas by ID.
type Registry struct {
	formulas map[string]Formula
	order    []string
}

// NewDefaultRegistry creates a Registry preloaded with the 3 built-in formulas.
func NewDefaultRegistry() *Registry {
	r := &Registry{
		formulas: make(map[string]Formula),
	}
	r.Register(LinearEqualFormula{})
	r.Register(WeightedSLAFormula{})
	r.Register(EModelG107Formula{})
	return r
}

// Register adds or replaces a formula in the registry.
func (r *Registry) Register(f Formula) {
	info := f.Info()
	if _, exists := r.formulas[info.ID]; !exists {
		r.order = append(r.order, info.ID)
	}
	r.formulas[info.ID] = f
}

// Get retrieves a registered formula by ID.
func (r *Registry) Get(id string) (Formula, error) {
	f, ok := r.formulas[id]
	if !ok {
		return nil, fmt.Errorf("unknown formula %q", id)
	}
	return f, nil
}

// List returns metadata for all registered formulas in registration order.
func (r *Registry) List() []FormulaInfo {
	infos := make([]FormulaInfo, 0, len(r.order))
	for _, id := range r.order {
		infos = append(infos, r.formulas[id].Info())
	}
	return infos
}

// EvaluatePC scores every 1-minute bucket of one PCID and computes session summary metrics.
func EvaluatePC(pc *analyzer.PCAnalysisResult, f Formula) *PCScoreReport {
	info := f.Info()
	report := &PCScoreReport{
		PCID:          pc.PCID,
		FormulaID:     info.ID,
		SnapshotCount: pc.SnapshotCount,
		DeltaCount:    pc.DeltaCount,
		TotalMinutes:  len(pc.Minutes),
		Minutes:       make([]MinuteScore, 0, len(pc.Minutes)),
	}

	var scores, moses []float64
	var bSum MetricBreakdown

	for _, m := range pc.Minutes {
		res := f.ScoreMinute(m)
		report.Minutes = append(report.Minutes, MinuteScore{
			PCID:                m.PCID,
			MinuteTS:            m.MinuteTS,
			MinuteLabel:         m.MinuteLabel,
			DeltaCount:          m.DeltaCount,
			DeltaDurationMs:     m.DeltaDurationMs,
			PacketLossRatePct:   m.PacketLossRatePct,
			AudioRTTMs:          m.AudioRTTMs,
			JitterMs:            m.JitterMs,
			JitterBufferMs:      m.AvgJitterBufferDelayMs,
			ActiveConcealPct:    m.ActiveConcealmentRatePct,
			InboundBitrateKbps:  m.InboundBitrateKbps,
			OutboundBitrateKbps: m.OutboundBitrateKbps,
			Result:              res,
		})

		if !res.IsActive {
			continue
		}

		report.ActiveMinutes++
		if isBadQuality(res) {
			report.BadMinutes++
		}
		scores = append(scores, res.Score)
		moses = append(moses, res.MOS)

		bSum.PacketLoss += res.Breakdown.PacketLoss
		bSum.RTT += res.Breakdown.RTT
		bSum.Jitter += res.Breakdown.Jitter
		bSum.JitterBufferDelay += res.Breakdown.JitterBufferDelay
		bSum.Concealment += res.Breakdown.Concealment
		bSum.Bitrate += res.Breakdown.Bitrate
		bSum.AudioActivity += res.Breakdown.AudioActivity
	}

	if report.ActiveMinutes == 0 {
		report.Grade = "Idle"
		return report
	}

	n := float64(report.ActiveMinutes)
	report.AvgScore, report.MinScore, report.P10Score = summarizeValues(scores)
	report.AvgMOS, report.MinMOS, _ = summarizeValues(moses)
	report.Grade = gradeFromScore(report.AvgScore)
	report.AverageBreakdown = MetricBreakdown{
		PacketLoss:        round2(bSum.PacketLoss / n),
		RTT:               round2(bSum.RTT / n),
		Jitter:            round2(bSum.Jitter / n),
		JitterBufferDelay: round2(bSum.JitterBufferDelay / n),
		Concealment:       round2(bSum.Concealment / n),
		Bitrate:           round2(bSum.Bitrate / n),
		AudioActivity:     round2(bSum.AudioActivity / n),
	}
	return report
}

// EvaluateAnalysis scores all PCIDs and builds the room-level summary using the selected formula ID.
func (r *Registry) EvaluateAnalysis(res *analyzer.AnalysisResult, formulaID string) (*AnalysisScoreReport, error) {
	if res == nil {
		return nil, fmt.Errorf("nil analysis result")
	}
	f, err := r.Get(formulaID)
	if err != nil {
		return nil, err
	}

	info := f.Info()
	out := &AnalysisScoreReport{
		Formula: info,
		ByPCID:  make(map[string]*PCScoreReport, len(res.ByPCID)),
	}

	type minuteBucketAccum struct {
		label     string
		totalPCs  int
		activePCs int
		badPCs    int
		scores    []float64
		moses     []float64
	}
	roomMinutesMap := make(map[int64]*minuteBucketAccum)

	var allActiveScores, allActiveMOS []float64
	var activePCs, badPCMinutes, activePCMinutes int

	for _, pcID := range res.PCIDs {
		pcRes := res.ByPCID[pcID]
		if pcRes == nil {
			continue
		}
		pcReport := EvaluatePC(pcRes, f)
		out.ByPCID[pcID] = pcReport

		if pcReport.ActiveMinutes > 0 {
			activePCs++
		}
		activePCMinutes += pcReport.ActiveMinutes
		badPCMinutes += pcReport.BadMinutes

		for _, ms := range pcReport.Minutes {
			acc, ok := roomMinutesMap[ms.MinuteTS]
			if !ok {
				acc = &minuteBucketAccum{label: ms.MinuteLabel}
				roomMinutesMap[ms.MinuteTS] = acc
			}
			acc.totalPCs++
			if !ms.Result.IsActive {
				continue
			}
			acc.activePCs++
			if isBadQuality(ms.Result) {
				acc.badPCs++
			}
			acc.scores = append(acc.scores, ms.Result.Score)
			acc.moses = append(acc.moses, ms.Result.MOS)

			allActiveScores = append(allActiveScores, ms.Result.Score)
			allActiveMOS = append(allActiveMOS, ms.Result.MOS)
		}
	}

	minuteTSList := make([]int64, 0, len(roomMinutesMap))
	for ts := range roomMinutesMap {
		minuteTSList = append(minuteTSList, ts)
	}
	sort.Slice(minuteTSList, func(i, j int) bool { return minuteTSList[i] < minuteTSList[j] })

	timeline := make([]RoomMinuteScore, 0, len(minuteTSList))
	for _, ts := range minuteTSList {
		acc := roomMinutesMap[ts]
		rm := RoomMinuteScore{
			MinuteTS:    ts,
			MinuteLabel: acc.label,
			TotalPCs:    acc.totalPCs,
			ActivePCs:   acc.activePCs,
			BadPCs:      acc.badPCs,
			IsActive:    acc.activePCs > 0,
		}
		if acc.activePCs > 0 {
			rm.AvgScore, rm.MinScore, rm.P10Score = summarizeValues(acc.scores)
			rm.RiskScore = round2(0.6*rm.AvgScore + 0.4*rm.P10Score)
			rm.AvgMOS, rm.MinMOS, _ = summarizeValues(acc.moses)
			rm.Grade = gradeFromScore(rm.RiskScore)
		} else {
			rm.Grade = "Idle"
		}
		timeline = append(timeline, rm)
	}

	room := RoomScoreSummary{
		FormulaID:       info.ID,
		FormulaName:     info.Name,
		TotalPCs:        len(res.PCIDs),
		ActivePCs:       activePCs,
		TotalMinutes:    len(timeline),
		ActivePCMinutes: activePCMinutes,
		BadPCMinutes:    badPCMinutes,
		Timeline:        timeline,
	}

	if activePCMinutes > 0 {
		room.AvgScore, room.MinScore, room.P10Score = summarizeValues(allActiveScores)
		room.RiskScore = round2(0.6*room.AvgScore + 0.4*room.P10Score)
		room.AvgMOS, room.MinMOS, _ = summarizeValues(allActiveMOS)
		room.BadMinuteRatioPct = round2((float64(badPCMinutes) / float64(activePCMinutes)) * 100.0)
		room.Grade = gradeFromScore(room.RiskScore)
	} else {
		room.Grade = "Idle"
	}

	out.Room = room
	return out, nil
}

// CompareFormulas evaluates an AnalysisResult across all given formula IDs (or all registered formulas if empty).
func (r *Registry) CompareFormulas(res *analyzer.AnalysisResult, formulaIDs ...string) (*ComparisonReport, error) {
	if res == nil {
		return nil, fmt.Errorf("nil analysis result")
	}
	ids := formulaIDs
	if len(ids) == 0 {
		ids = r.order
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("no formulas registered")
	}

	comp := &ComparisonReport{
		PCIDs:   append([]string(nil), res.PCIDs...),
		Results: make(map[string]*AnalysisScoreReport, len(ids)),
		Order:   make([]string, 0, len(ids)),
	}

	for _, id := range ids {
		evaluated, err := r.EvaluateAnalysis(res, id)
		if err != nil {
			return nil, err
		}
		comp.Results[id] = evaluated
		comp.Order = append(comp.Order, id)
	}
	return comp, nil
}

// FormatComparisonLog renders a concise, human-readable report of room and per-PCID minute bucket scores.
func FormatComparisonLog(objName string, res *analyzer.AnalysisResult, comp *ComparisonReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n==================== SCORE REPORT: %s ====================\n", objName)
	fmt.Fprintf(&b, "Snapshots: %d | PCIDs: %d | Window: %ds\n",
		res.SnapshotCount, len(res.PCIDs), res.DurationMs/1000)

	if len(comp.Order) == 0 {
		b.WriteString("No formulas evaluated.\n")
		b.WriteString("==============================================================\n")
		return b.String()
	}

	b.WriteString("\n[1] Room / Meeting Overall Comparison (Active PC-Minutes):\n")
	for _, fID := range comp.Order {
		rep := comp.Results[fID]
		rm := rep.Room
		if rm.ActivePCMinutes == 0 {
			fmt.Fprintf(&b, "  - %-13s | IDLE (no active audio streams)\n", fID)
			continue
		}
		fmt.Fprintf(&b, "  - %-13s | Avg=%.2f  Min=%.2f  Risk=%.2f  AvgMOS=%.2f  BadMin=%d/%d (%.1f%%)  [%s]\n",
			fID, rm.AvgScore, rm.MinScore, rm.RiskScore, rm.AvgMOS,
			rm.BadPCMinutes, rm.ActivePCMinutes, rm.BadMinuteRatioPct, rm.Grade)
	}

	b.WriteString("\n[2] Room Score by Minute Bucket:\n")
	baseTimeline := comp.Results[comp.Order[0]].Room.Timeline
	if len(baseTimeline) == 0 {
		b.WriteString("  (no minute buckets)\n")
	}
	for idx, baseRM := range baseTimeline {
		fmt.Fprintf(&b, "  * Room Bucket #%d | %s (minuteTs=%d) | activePCs=%d/%d\n",
			idx+1, baseRM.MinuteLabel, baseRM.MinuteTS, baseRM.ActivePCs, baseRM.TotalPCs)
		if !baseRM.IsActive {
			b.WriteString("      -> IDLE (Score=0.00, MOS=0.00, Grade=Idle)\n")
			continue
		}
		for _, fID := range comp.Order {
			tl := comp.Results[fID].Room.Timeline
			if idx >= len(tl) {
				continue
			}
			rm := tl[idx]
			fmt.Fprintf(&b, "      %-13s -> Avg=%6.2f  Min=%6.2f  Risk=%6.2f  AvgMOS=%.2f  BadPCs=%d/%d  [%s]\n",
				fID, rm.AvgScore, rm.MinScore, rm.RiskScore, rm.AvgMOS, rm.BadPCs, rm.ActivePCs, rm.Grade)
		}
	}

	b.WriteString("\n[3] Per-PCID Summary & Minute Bucket Scores:\n")
	for _, pcID := range comp.PCIDs {
		pcRaw := res.ByPCID[pcID]
		firstRep := comp.Results[comp.Order[0]].ByPCID[pcID]
		fmt.Fprintf(&b, "\n  PCID: %s (snapshots=%d, deltas=%d, activeMinutes=%d/%d)\n",
			pcID, pcRaw.SnapshotCount, pcRaw.DeltaCount, firstRep.ActiveMinutes, firstRep.TotalMinutes)

		for _, fID := range comp.Order {
			pcRep := comp.Results[fID].ByPCID[pcID]
			if pcRep.ActiveMinutes == 0 {
				fmt.Fprintf(&b, "    Summary %-13s -> Score=  0.00  MOS=0.00  [Idle]\n", fID)
				continue
			}
			fmt.Fprintf(&b, "    Summary %-13s -> Avg=%6.2f  Min=%6.2f  AvgMOS=%.2f  BadMin=%d/%d  [%s]\n",
				fID, pcRep.AvgScore, pcRep.MinScore, pcRep.AvgMOS, pcRep.BadMinutes, pcRep.ActiveMinutes, pcRep.Grade)
		}

		for idx, m := range pcRaw.Minutes {
			fmt.Fprintf(&b, "    * Minute Bucket #%d | %s (minuteTs=%d, deltas=%d, dur=%.1fs)\n",
				idx+1, m.MinuteLabel, m.MinuteTS, m.DeltaCount, float64(m.DeltaDurationMs)/1000.0)
			if !m.IsActive {
				fmt.Fprintf(&b, "        metrics: IDLE (pkts=0, silentConceal=%.1f%%)\n", m.ConcealmentRatePct)
				fmt.Fprintf(&b, "        scores : IDLE -> Score=0.00  MOS=0.00  [Idle]\n")
				continue
			}

			fmt.Fprintf(&b, "        metrics: loss=%.2f%% rtt=%.0fms jit=%.1fms jb=%.1fms conc=%.2f%% in=%.1fkbps out=%.1fkbps\n",
				m.PacketLossRatePct, m.AudioRTTMs, m.JitterMs,
				m.AvgJitterBufferDelayMs, m.ActiveConcealmentRatePct,
				m.InboundBitrateKbps, m.OutboundBitrateKbps)

			for _, fID := range comp.Order {
				ms := comp.Results[fID].ByPCID[pcID].Minutes[idx]
				sr := ms.Result
				fmt.Fprintf(&b, "        %-13s -> Score=%6.2f  MOS=%.2f  [%-9s]  bottleneck=%s (loss=%.0f rtt=%.0f jit=%.0f jb=%.0f conc=%.0f br=%.0f act=%.0f)\n",
					fID, sr.Score, sr.MOS, sr.Grade, sr.Bottleneck,
					sr.Breakdown.PacketLoss, sr.Breakdown.RTT, sr.Breakdown.Jitter,
					sr.Breakdown.JitterBufferDelay, sr.Breakdown.Concealment,
					sr.Breakdown.Bitrate, sr.Breakdown.AudioActivity)
			}
		}
	}
	b.WriteString("==============================================================\n")
	return b.String()
}

func isBadQuality(r ScoreResult) bool {
	return r.IsActive && (r.Score < 70.0 || r.MOS < 3.5)
}

func summarizeValues(vals []float64) (avg, minVal, p10 float64) {
	if len(vals) == 0 {
		return 0, 0, 0
	}
	sorted := append([]float64(nil), vals...)
	sort.Float64s(sorted)

	var sum float64
	for _, v := range sorted {
		sum += v
	}
	avg = round2(sum / float64(len(sorted)))
	minVal = round2(sorted[0])

	idx := int(math.Ceil(0.10*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	p10 = round2(sorted[idx])
	return avg, minVal, p10
}
