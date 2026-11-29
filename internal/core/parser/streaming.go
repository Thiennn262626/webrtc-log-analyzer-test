package parser

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"
	"webrtc-log-analyzer/internal/core/analyzer"
	"webrtc-log-analyzer/internal/core/model"
)

type Streaming struct {
}

func NewStreaming() *Streaming {
	return &Streaming{}
}

func (s *Streaming) StreamingLog(ctx context.Context, r io.Reader) (*analyzer.AnalysisResult, error) {
	if r == nil {
		return nil, fmt.Errorf("nil log reader")
	}

	reader := bufio.NewReaderSize(r, 1024*1024)
	lineNum := 0
	emptyLines := 0
	malformedLines := 0
	skippedNoPCID := 0
	skippedEmptyStats := 0
	validSnapshots := 0

	analyz := analyzer.NewAnalyzer()

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		line, err := reader.ReadBytes('\n')

		if len(line) > 0 {
			lineNum++
			line = bytes.TrimSpace(line)
			if len(line) == 0 {
				emptyLines++
				continue
			}

			var rawLog model.RawLineSnapshot
			if jsonErr := json.Unmarshal(line, &rawLog); jsonErr != nil {
				malformedLines++
				preview := string(line)
				if len(preview) > 120 {
					preview = preview[:120] + "..."
				}
				log.Printf("[StreamParser] Warning: line %d malformed JSON, skipping: %v | content=%q", lineNum, jsonErr, preview)
				continue
			}

			if rawLog.PCID == "" {
				skippedNoPCID++
				log.Printf("[StreamParser] Skipping line %d: missing pcId", lineNum)
				continue
			}

			if len(rawLog.Stats) == 0 {
				skippedEmptyStats++
				log.Printf("[StreamParser] Skipping line %d (pcId=%s): empty stats", lineNum, rawLog.PCID)
				continue
			}

			report, parseErr := ParseRawToReport(rawLog)
			if parseErr != nil {
				return nil, fmt.Errorf("line %d parse failed: %w", lineNum, parseErr)
			}

			validSnapshots++
			delta := analyz.AddReport(report)
			if delta == nil {
				fmt.Printf("[StreamParser] line=%d pcId=%s ts=%d rtt=%.2fms in=%d out=%d (baseline saved) \n",
					lineNum, report.PCID, report.Timestamp, report.AudioRTTMs,
					len(report.InboundStreams), len(report.OutboundStreams))
			} else {
				fmt.Printf("[StreamParser] line=%d pcId=%s ts=%d dt=%dms rtt=%.2fms | delta inPkts=%d lost=%d (%.2f%%) inKbps=%.2f outPkts=%d outKbps=%.2f \n",
					lineNum, delta.PCID, delta.CurrTimestamp, delta.DeltaDurationMs, delta.AudioRTTMs,
					delta.TotalPacketsReceived, delta.TotalPacketsLost, delta.PacketLossRatePct, delta.InboundBitrateKbps,
					delta.TotalPacketsSent, delta.OutboundBitrateKbps)
			}

		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("error reading line %d: %v", lineNum, err)
		}
	}

	log.Printf("[StreamParser] Summary: totalLines=%d valid=%d malformed=%d skippedNoPCID=%d skippedEmptyStats=%d empty=%d",
		lineNum, validSnapshots, malformedLines, skippedNoPCID, skippedEmptyStats, emptyLines)

	result, err := analyz.GetResult()
	if err != nil {
		return nil, err
	}
	return result, nil
}

func ParseRawToReport(raw model.RawLineSnapshot) (model.SnapshotReport, error) {
	report := model.SnapshotReport{
		PCID:      raw.PCID,
		Timestamp: raw.TS,
	}

	var nominatedRTT float64
	var hasNominated bool
	var fallbackRTT float64

	// 1. First pass: prioritize nominated candidate-pair RTT, fallback to succeeded pair only if no nominated pair exists
	for _, entry := range raw.Stats {
		if entry.Type != "candidate-pair" {
			continue
		}
		if entry.Nominated && entry.State == "succeeded" {
			nominatedRTT = entry.CurrentRoundTripTime * 1000 // convert to ms
			hasNominated = true
			break
		}
		if entry.Nominated && !hasNominated {
			nominatedRTT = entry.CurrentRoundTripTime * 1000
			hasNominated = true
		} else if entry.State == "succeeded" && entry.CurrentRoundTripTime > 0 && fallbackRTT == 0 {
			fallbackRTT = entry.CurrentRoundTripTime * 1000
		}
	}
	if !hasNominated && fallbackRTT > 0 {
		nominatedRTT = fallbackRTT
	}
	report.AudioRTTMs = nominatedRTT

	var totalJitter float64
	var totalAudioLevel float64
	var inboundCount int

	// 2. Second pass: extract audio streams
	for _, entry := range raw.Stats {
		if entry.Type != "inbound-rtp" && entry.Type != "outbound-rtp" {
			continue
		}
		var isAudio bool
		if entry.Kind != "" || entry.MediaType != "" {
			isAudio = entry.Kind == "audio" || entry.MediaType == "audio"
		} else {
			isAudio = strings.Contains(entry.ID, "A")
		}

		if !isAudio {
			continue
		}

		stream := model.AudioStreamStats{
			ID:                       entry.ID,
			Type:                     entry.Type,
			Kind:                     "audio",
			SSRC:                     entry.SSRC,
			Timestamp:                entry.Timestamp,
			PacketsSent:              entry.PacketsSent,
			PacketsReceived:          entry.PacketsReceived,
			PacketsLost:              entry.PacketsLost,
			BytesSent:                entry.BytesSent,
			BytesReceived:            entry.BytesReceived,
			Jitter:                   entry.Jitter,
			JitterBufferDelay:        entry.JitterBufferDelay,
			JitterBufferEmittedCount: entry.JitterBufferEmittedCount,
			ConcealedSamples:         entry.ConcealedSamples,
			SilentConcealedSamples:   entry.SilentConcealedSamples,
			ConcealmentEvents:        entry.ConcealmentEvents,
			AudioLevel:               entry.AudioLevel,
			TotalSamplesReceived:     entry.TotalSamplesReceived,
			TotalAudioEnergy:         entry.TotalAudioEnergy,
			AudioRTTMs:               nominatedRTT,
		}

		if entry.Type == "inbound-rtp" {
			report.InboundStreams = append(report.InboundStreams, stream)
			report.TotalPacketsReceived += entry.PacketsReceived
			report.TotalPacketsLost += entry.PacketsLost
			report.TotalBytesReceived += entry.BytesReceived
			report.TotalConcealedSamples += entry.ConcealedSamples
			totalJitter += entry.Jitter
			totalAudioLevel += entry.AudioLevel
			inboundCount++
		} else if entry.Type == "outbound-rtp" {
			report.OutboundStreams = append(report.OutboundStreams, stream)
			report.TotalPacketsSent += entry.PacketsSent
			report.TotalBytesSent += entry.BytesSent
		}
	}

	if inboundCount > 0 {
		report.AvgJitter = totalJitter / float64(inboundCount)
		report.AvgAudioLevel = totalAudioLevel / float64(inboundCount)
	}

	return report, nil
}
