package hub

import "testing"

func TestPeerAddress(t *testing.T) {
	tests := []struct {
		remoteAddr string
		wantIP     string
		wantPort   string
	}{
		{remoteAddr: "192.168.1.20:45678", wantIP: "192.168.1.20", wantPort: "45678"},
		{remoteAddr: "[2001:db8::1]:45679", wantIP: "2001:db8::1", wantPort: "45679"},
		{remoteAddr: "localhost", wantIP: "localhost", wantPort: ""},
	}

	for _, tt := range tests {
		t.Run(tt.remoteAddr, func(t *testing.T) {
			ip, port := peerAddress(tt.remoteAddr)
			if ip != tt.wantIP || port != tt.wantPort {
				t.Fatalf("peerAddress(%q) = %q, %q; want %q, %q",
					tt.remoteAddr, ip, port, tt.wantIP, tt.wantPort)
			}
		})
	}
}

func TestLatestVideoFrameReplacesPrevious(t *testing.T) {
	h := New()
	h.videoFrame["ros-1"] = &RobotVideoFrame{Sequence: 1, JPEGBase64: "old"}
	h.videoFrame["ros-1"] = &RobotVideoFrame{Sequence: 2, JPEGBase64: "new"}
	frame := h.videoFrame["ros-1"]
	if frame.Sequence != 2 || frame.JPEGBase64 != "new" {
		t.Fatalf("latest frame = sequence %d, jpeg %q", frame.Sequence, frame.JPEGBase64)
	}
}
