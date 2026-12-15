package hub

import (
	"testing"
	"time"

	tourianv1 "github.com/vlumi/tourian/gen/go/tourian/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestRecordingFollowsEpisodeStatus(t *testing.T) {
	h := New()
	h.robots["ros-1"] = &peer{remoteAddr: "10.0.0.5:5000"}

	if got := h.Recording("ros-1"); got != nil {
		t.Fatalf("recording before any status = %v", got)
	}

	h.Publish(&tourianv1.EpisodeStatus{
		RobotId:     "ros-1",
		EpisodeId:   "20261201-101010.000-ros-1",
		Recording:   true,
		StartedAt:   timestamppb.New(time.Unix(1700000000, 0)),
		Frames:      12,
		VideoFrames: 3,
	})
	status := h.Recording("ros-1")
	if status == nil || !status.GetRecording() || status.GetFrames() != 12 {
		t.Fatalf("recording after start = %v", status)
	}

	detail, found := h.RobotDetail("ros-1")
	if !found {
		t.Fatal("robot detail not found")
	}
	if detail.Episode == nil {
		t.Fatal("detail has no episode while recording")
	}
	if detail.Episode.EpisodeID != "20261201-101010.000-ros-1" || detail.Episode.Frames != 12 || detail.Episode.VideoFrames != 3 {
		t.Fatalf("detail episode = %+v", detail.Episode)
	}
	if detail.Episode.StartedAt.Unix() != 1700000000 {
		t.Fatalf("detail episode started at %v", detail.Episode.StartedAt)
	}

	h.Publish(&tourianv1.EpisodeStatus{RobotId: "ros-1", EpisodeId: "20261201-101010.000-ros-1", Recording: false, Frames: 40})
	if got := h.Recording("ros-1"); got != nil {
		t.Fatalf("recording after stop = %v", got)
	}
	if detail, _ := h.RobotDetail("ros-1"); detail.Episode != nil {
		t.Fatalf("detail episode after stop = %+v", detail.Episode)
	}
}

func TestRecordingIgnoresStatusWithoutRobot(t *testing.T) {
	h := New()
	h.Publish(&tourianv1.EpisodeStatus{Recording: true})
	if got := h.Recording(""); got != nil {
		t.Fatalf("recording for an unnamed robot = %v", got)
	}
}
