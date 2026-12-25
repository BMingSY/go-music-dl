package playback

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// One second of stereo PCM, with independent tones to detect channel mixing.
func stereoTones(rate int) []byte {
	data := make([]byte, 44+4*rate)
	copy(data, "RIFF....WAVEfmt ....\x01\x00\x02\x00........\x04\x00\x10\x00data")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint32(data[24:], uint32(rate))
	binary.LittleEndian.PutUint32(data[28:], uint32(4*rate))
	binary.LittleEndian.PutUint32(data[40:], uint32(4*rate))
	for i := range rate {
		for ch, hz := range []float64{1000, 20000} {
			v := math.Round(16384 * math.Sin(2*math.Pi*hz*float64(i)/float64(rate)))
			binary.LittleEndian.PutUint16(data[44+4*i+2*ch:], uint16(int16(v)))
		}
	}
	return data
}

func TestStereoPlaybackFrequencyResponse(t *testing.T) {
	ffmpeg := testFFmpeg(t)
	for _, rate := range []int{44100, Rate, 96000} {
		t.Run(fmt.Sprint(rate), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "stereo.wav")
			if err := os.WriteFile(path, stereoTones(rate), 0600); err != nil {
				t.Fatal(err)
			}
			d, err := Open(ffmpeg, Input{Location: path})
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			info := d.Probe(t.Context())
			if info.Codec != "pcm_s16le" || info.SampleRate != rate || info.Channels != 2 || info.Bitrate != 32*rate || d.Len() != Rate {
				t.Fatalf("wrong input format or length: %+v, frames=%d", info, d.Len())
			}
			pcm := make([]float32, 2*(Rate+1))
			n, err := d.Read(pcm)
			if err != io.EOF || n != 2*Rate || d.Err() != nil {
				t.Fatalf("samples=%d err=%v decoder=%v", n, err, d.Err())
			}
			// Ignore filter transients, then compare against a clean reference
			// at the output rate. Both channels must retain amplitude and phase.
			for ch, hz := range []float64{1000, 20000} {
				var energy, noise float64
				for i := Rate / 10; i < Rate*9/10; i++ {
					want := .5 * math.Sin(2*math.Pi*hz*float64(i)/Rate)
					delta := float64(pcm[2*i+ch]) - want
					energy += want * want
					noise += delta * delta
				}
				snr := 10 * math.Log10(energy/noise)
				t.Logf("%.0f Hz: %.1f dB signal-to-error", hz, snr)
				if !(snr > 70) {
					t.Errorf("excessive error at %.0f Hz", hz)
				}
			}
		})
	}
}

func TestProbeUsesPlaybackCache(t *testing.T) {
	ffmpeg := testFFmpeg(t)
	data := stereoTones(44100)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.ServeContent(w, r, "audio.wav", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	d, err := Open(ffmpeg, Input{Location: server.URL, Duration: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	info := d.Probe(t.Context())
	if info.SampleRate != 44100 || info.Channels != 2 || info.Codec != "pcm_s16le" {
		t.Fatalf("unexpected stream data: %+v", info)
	}
	if n, err := d.Read(make([]float32, 2*Rate+2)); n != 2*Rate || err != io.EOF || d.Err() != nil {
		t.Fatalf("playback was interrupted: n=%d err=%v decoder=%v", n, err, d.Err())
	}
	if n := requests.Load(); n != 2 { // first chunk and remainder, shared with decoder
		t.Fatalf("unexpected upstream requests: %d", n)
	}
}

func TestCancelProbeDuringSlowStreamStartup(t *testing.T) {
	ffmpeg := testFFmpeg(t)
	entered := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-r.Context().Done()
	}))
	defer server.Close()
	d, err := Open(ffmpeg, Input{Location: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan SourceInfo, 1)
	go func() { done <- d.Probe(ctx) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("stream did not start")
	}
	cancel()
	select {
	case info := <-done:
		if info != (SourceInfo{}) {
			t.Fatalf("unexpected metadata from canceled probe: %+v", info)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("probe kept waiting for the slow origin after cancellation")
	}
}

func TestOptionalProbeSkipsNonRangeStream(t *testing.T) {
	ffmpeg := testFFmpeg(t)
	data := stereoTones(Rate)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(data)
	}))
	defer server.Close()
	d, err := Open(ffmpeg, Input{Location: server.URL, Duration: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if info := d.Probe(t.Context()); info != (SourceInfo{}) {
		t.Fatalf("unexpected probe of non-range input: %+v", info)
	}
	if n, err := d.Read(make([]float32, 4096)); n == 0 || err != nil {
		t.Fatalf("missing audio: n=%d err=%v", n, err)
	}
	if n := requests.Load(); n != 2 { // range check plus one sequential read
		t.Fatalf("unexpected upstream requests: %d", n)
	}
}
