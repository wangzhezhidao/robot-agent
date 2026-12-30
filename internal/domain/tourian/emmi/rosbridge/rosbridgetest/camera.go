package rosbridgetest

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"log"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

const maxJPEGFrameBytes = 16 << 20

// webcam is a running ffmpeg capture of one DirectShow device. It starts when an episode begins and is killed when the episode ends, so that the camera light means the same thing here as it does on a robot.
type webcam struct {
	command *exec.Cmd
	stdout  io.ReadCloser
	stderr  bytes.Buffer
	cancel  context.CancelFunc
	stopped atomic.Bool
}

// findCamera is the first camera this machine has, which is the only one a simulated robot can afford to own.
func findCamera(ctx context.Context) (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("rosbridgetest: webcam capture is only supported on Windows")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", fmt.Errorf("rosbridgetest: ffmpeg is required for webcam capture: %w", err)
	}
	listCtx, listCancel := context.WithTimeout(ctx, 10*time.Second)
	list := exec.CommandContext(listCtx, ffmpeg, "-hide_banner", "-list_devices", "true", "-f", "dshow", "-i", "dummy")
	devices, _ := list.CombinedOutput()
	listErr := listCtx.Err()
	listCancel()
	if listErr != nil {
		return "", fmt.Errorf("rosbridgetest: listing DirectShow cameras: %w", listErr)
	}
	device := firstDirectShowCamera(devices)
	if device == "" {
		return "", errors.New("rosbridgetest: no DirectShow camera found; check camera permissions and device availability")
	}
	return device, nil
}

// startCamera opens the device and starts pulling JPEGs out of it.
func startCamera(ctx context.Context, device string) (*webcam, error) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("rosbridgetest: ffmpeg is required for webcam capture: %w", err)
	}
	runCtx, cancel := context.WithCancel(ctx)
	command := exec.CommandContext(runCtx, ffmpeg,
		"-hide_banner", "-loglevel", "error",
		"-f", "dshow", "-i", "video="+device,
		"-an", "-vf", "fps=10,scale=640:-2",
		"-c:v", "mjpeg", "-q:v", "5",
		"-f", "image2pipe", "pipe:1",
	)
	stdout, err := command.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("rosbridgetest: opening webcam output: %w", err)
	}
	camera := &webcam{command: command, stdout: stdout, cancel: cancel}
	command.Stderr = &camera.stderr
	if err := command.Start(); err != nil {
		cancel()
		_ = stdout.Close()
		return nil, fmt.Errorf("rosbridgetest: starting webcam capture: %w", err)
	}
	return camera, nil
}

// stop puts the lens away: the capture is told to end and the reader is released, so that run returns.
func (c *webcam) stop() {
	c.stopped.Store(true)
	c.cancel()
	_ = c.stdout.Close()
}

// run hands each frame to publish until the capture is over, whether that is because it was stopped or because the camera fell off the bus.
func (c *webcam) run(publish func([]byte) error) error {
	reader := bufio.NewReader(c.stdout)
	var readErr error
	for {
		frame, err := readJPEGFrame(reader)
		if err != nil {
			readErr = err
			break
		}
		if err := publish(frame); err != nil {
			log.Printf("rosbridgetest: decoding webcam JPEG: %v", err)
		}
	}
	stopping := c.stopped.Load()
	c.stop()
	waitErr := c.command.Wait()
	if stopping {
		return nil
	}
	if waitErr != nil {
		detail := strings.TrimSpace(c.stderr.String())
		if detail != "" {
			return fmt.Errorf("reading webcam output: %v; %w: %s", readErr, waitErr, detail)
		}
		return fmt.Errorf("reading webcam output: %v; %w", readErr, waitErr)
	}
	return fmt.Errorf("webcam capture ended unexpectedly: %w", readErr)
}

// decodeJPEG says whether a frame really is a picture, which is the least a robot can do before handing it out.
func decodeJPEG(data []byte) error {
	_, err := jpeg.DecodeConfig(bytes.NewReader(data))
	return err
}

func firstDirectShowCamera(output []byte) string {
	inVideoDevices := false
	for _, line := range strings.Split(string(output), "\n") {
		if strings.Contains(line, "DirectShow video devices") {
			inVideoDevices = true
			continue
		}
		if strings.Contains(line, "DirectShow audio devices") {
			break
		}
		start := strings.IndexByte(line, '"')
		end := strings.LastIndexByte(line, '"')
		if start >= 0 && end > start {
			if !inVideoDevices && !strings.Contains(line[end+1:], "(video)") {
				continue
			}
			device := strings.TrimSpace(line[start+1 : end])
			if device != "" && device != "(none)" {
				return device
			}
		}
	}
	return ""
}

func readJPEGFrame(reader *bufio.Reader) ([]byte, error) {
	for {
		first, err := reader.ReadByte()
		if err != nil {
			return nil, err
		}
		if first != 0xff {
			continue
		}
		second, err := reader.ReadByte()
		if err != nil {
			return nil, err
		}
		if second == 0xd8 {
			frame := []byte{0xff, 0xd8}
			previous := byte(0xd8)
			for {
				current, err := reader.ReadByte()
				if err != nil {
					return nil, err
				}
				frame = append(frame, current)
				if len(frame) > maxJPEGFrameBytes {
					return nil, errors.New("JPEG frame exceeds size limit")
				}
				if previous == 0xff && current == 0xd9 {
					return frame, nil
				}
				previous = current
			}
		}
	}
}
