package playback

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// SourceInfo describes the first audio stream before decoding or downmixing.
// Bitrate is the stream's reported bits per second, zero when unavailable.
type SourceInfo struct {
	Codec      string
	SampleRate int
	Channels   int
	Bitrate    int
	Duration   time.Duration
}

const probeTimeout = 12 * time.Second

// Probe inspects the same input as the decoder. If duration was unknown, call
// before handing the decoder to the player, which reads Len only once.
func (d *Decoder) Probe(ctx context.Context) SourceInfo {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	d.mu.Lock()
	p, input := d.proc, d.input
	d.mu.Unlock()
	if p == nil {
		return SourceInfo{}
	}
	var options []string
	if src := p.source; src != nil {
		// Share FFmpeg's range cache and keep the remote URL and credentials
		// out of ffprobe's command line. Never open a second sequential stream
		// solely to display optional metadata.
		select {
		case <-src.probed:
		case <-src.ctx.Done():
			return SourceInfo{}
		case <-ctx.Done():
			return SourceInfo{}
		}
		if src.initErr != nil || (!src.ranged && input.Duration > 0) {
			return SourceInfo{}
		}
		input.Location = src.url
		options = []string{"-http_proxy", ""}
	}
	info := probeSource(ctx, d.ffmpeg, input.Location, options)
	if input.Duration <= 0 && info.Duration > 0 {
		d.mu.Lock()
		if d.proc == p {
			d.input.Duration = info.Duration
		}
		d.mu.Unlock()
	}
	return info
}

func ProbeDuration(ctx context.Context, ffmpeg string, input Input) time.Duration {
	if input.Duration > 0 {
		return input.Duration
	}
	args, err := inputArgs(input)
	if err != nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	// ffprobe does not accept ffmpeg's reconnect input options.
	return probeSource(ctx, ffmpeg, input.Location, removeReconnect(args)).Duration
}

func probeSource(ctx context.Context, ffmpeg, location string, args []string) SourceInfo {
	name := "ffprobe"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	probe := filepath.Join(filepath.Dir(ffmpeg), name)
	if _, err := os.Stat(probe); err != nil {
		p, e := exec.LookPath(name)
		if e != nil {
			return SourceInfo{}
		}
		probe = p
	}
	args = append(args, "-v", "quiet", "-select_streams", "a:0", "-show_entries",
		"format=duration:stream=codec_name,sample_rate,channels,bit_rate", "-of", "json", location)
	cmd := exec.CommandContext(ctx, probe, args...)
	quietProcess(cmd)
	b, err := cmd.Output()
	if err != nil {
		return SourceInfo{}
	}
	var result struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
		Streams []struct {
			Codec      string `json:"codec_name"`
			SampleRate string `json:"sample_rate"`
			Channels   int    `json:"channels"`
			Bitrate    string `json:"bit_rate"`
		} `json:"streams"`
	}
	if json.Unmarshal(b, &result) != nil {
		return SourceInfo{}
	}
	var info SourceInfo
	if len(result.Streams) > 0 {
		audio := result.Streams[0]
		info.Codec = audio.Codec
		info.Channels = audio.Channels
		info.SampleRate, _ = strconv.Atoi(audio.SampleRate)
		info.Bitrate, _ = strconv.Atoi(audio.Bitrate)
	}
	if seconds, err := strconv.ParseFloat(result.Format.Duration, 64); err == nil && seconds > 0 && seconds < math.MaxInt64/float64(time.Second) {
		info.Duration = time.Duration(seconds * float64(time.Second))
	}
	return info
}

func removeReconnect(args []string) []string {
	var out []string
	for i := 0; i < len(args); i += 2 {
		if !strings.HasPrefix(args[i], "-reconnect") {
			out = append(out, args[i:i+2]...)
		}
	}
	return out
}
