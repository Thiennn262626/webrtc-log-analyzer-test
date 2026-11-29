package scorer

import "math"

// GetAbsoluteDelay tính toán độ trễ tuyệt đối một chiều (Ta) tính bằng mili-giây.
// roundTripTime: RTT tính bằng ms (lưu ý: cần nhân 1000 nếu lấy từ WebRTC stats gốc).
// jitterBufferDelay: độ trễ bộ đệm jitter tính bằng ms.
func GetAbsoluteDelay(roundTripTime, jitterBufferDelay float64) float64 {
	return roundTripTime/2.0 + jitterBufferDelay + 20.0
}

// ComputeMOS quy đổi chỉ số R-factor (thang 0-100) sang điểm MOS (thang 1-4.5).
func ComputeMOS(R float64) float64 {
	if R < 0 {
		return 1.0
	}
	if R > 100 {
		return 4.5
	}
	return 1.0 + 0.035*R + R*(R-60.0)*(100.0-R)*0.000007
}

// ScoreG107_2 tính điểm MOS theo chuẩn ITU-T G.107.2 (tối ưu cho codec Opus).
// - rtt: Round Trip Time tính bằng mili-giây (ms)
// - packetLost: Tỷ lệ mất gói tin nằm trong khoảng [0.0 ... 1.0] (ví dụ 0.02 tương ứng 2%)
// - jitterBufferDelay: Độ trễ trung bình của jitter buffer tính bằng mili-giây (ms)
func ScoreG107_2(rtt, packetLost, jitterBufferDelay float64) float64 {
	const (
		Ro = 148.0
		Is = 0.0
		A  = 0.0
	)

	var Id float64
	Ta := GetAbsoluteDelay(rtt, jitterBufferDelay)
	Ppl := packetLost * 100.0 // Chuyển sang tỷ lệ phần trăm (%)

	Iee := 10.2 + (132.0-10.2)*(Ppl/(Ppl+4.3))

	if Ta <= 100.0 {
		Id = 0.0
	} else {
		// Tương đương (math.Log(Ta) - math.Log(100)) / math.Log(2)
		x := math.Log2(Ta / 100.0)

		term1 := math.Pow(1.0+math.Pow(x, 6.0), 1.0/6.0)
		term2 := 3.0 * math.Pow(1.0+math.Pow(x/3.0, 6.0), 1.0/6.0)
		Id = 1.48 * 25.0 * (term1 - term2 + 2.0)
	}

	Rx := Ro - Is - Id - Iee + A
	R := Rx / 1.48

	return math.Max(1.0, ComputeMOS(R))
}
