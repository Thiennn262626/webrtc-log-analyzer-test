package parser

import (
	"context"
	"math"
	"strings"
	"testing"
)

func almostEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestStreaming_StreamingLogMultiPCIDAndMalformedLines(t *testing.T) {
	logData := strings.Join([]string{
		`{"ts":999,"event":"session-start"}`, // missing pcId
		`{"ts":"1000","type":"client-info","stats":[{"broken":`, // malformed JSON
		`{"pcId":"pc-1","ts":1000,"stats":[{"id":"cp1","type":"candidate-pair","nominated":true,"state":"succeeded","currentRoundTripTime":0.04},{"id":"in1","type":"inbound-rtp","kind":"audio","ssrc":1,"timestamp":1000,"packetsReceived":100,"packetsLost":0,"bytesReceived":10000,"jitter":0.01},{"id":"vid1","type":"inbound-rtp","kind":"video","ssrc":2,"packetsReceived":999}]}`,
		`{"pcId":"pc-2","ts":1200,"stats":[{"id":"cp1","type":"candidate-pair","nominated":true,"state":"succeeded","currentRoundTripTime":0.08},{"id":"in1","type":"inbound-rtp","kind":"audio","ssrc":3,"timestamp":1200,"packetsReceived":500,"packetsLost":5,"bytesReceived":50000,"jitter":0.02}]}`,
		`{"pcId":"pc-1","ts":2000,"stats":[{"id":"cp1","type":"candidate-pair","nominated":true,"state":"succeeded","currentRoundTripTime":0.05},{"id":"in1","type":"inbound-rtp","kind":"audio","ssrc":1,"timestamp":2000,"packetsReceived":150,"packetsLost":2,"bytesReceived":15000,"jitter":0.012}]}`,
		`{"pcId":"pc-2","ts":2200,"stats":[{"id":"cp1","type":"candidate-pair","nominated":true,"state":"succeeded","currentRoundTripTime":0.09},{"id":"in1","type":"inbound-rtp","kind":"audio","ssrc":3,"timestamp":2200,"packetsReceived":540,"packetsLost":5,"bytesReceived":54000,"jitter":0.025}]}`,
		`{"pcId":"pc-1","ts":3000,"stats":[`, // truncated trailing line
	}, "\n")

	s := NewStreaming()
	res, err := s.StreamingLog(context.Background(), strings.NewReader(logData))
	if err != nil {
		t.Fatalf("StreamingLog error: %v", err)
	}

	if res.SnapshotCount != 4 || res.DurationMs != 1200 {
		t.Fatalf("unexpected overall result: %+v", res)
	}
	pc1 := res.ByPCID["pc-1"]
	pc2 := res.ByPCID["pc-2"]
	if pc1 == nil || pc2 == nil {
		t.Fatalf("missing PCID results: %+v", res.ByPCID)
	}
	if pc1.TotalPacketsReceived != 50 || pc1.TotalPacketsLost != 2 || !almostEqual(pc1.InboundBitrateKbps, 40.0, 1e-6) {
		t.Errorf("unexpected pc-1 totals: %+v", pc1)
	}
	if pc2.TotalPacketsReceived != 40 || pc2.TotalPacketsLost != 0 || !almostEqual(pc2.InboundBitrateKbps, 32.0, 1e-6) {
		t.Errorf("unexpected pc-2 totals: %+v", pc2)
	}
}
