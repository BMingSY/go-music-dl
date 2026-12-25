package desktop

import (
	"context"
	"fmt"
	"strings"

	"github.com/BMingSY/go-music-dl/internal/playback"
)

func (s *app) loadSourceInfo(ctx context.Context, d *playback.Decoder) {
	info := d.Probe(ctx)
	if ctx.Err() != nil || info.Codec == "" {
		return
	}
	s.update(func() {
		if s.decoder == d {
			s.sourceInfo = info
		}
	})
}

func sourceLabel(info playback.SourceInfo) string {
	codec := strings.ToUpper(info.Codec)
	if strings.HasPrefix(codec, "PCM_") {
		return "PCM"
	}
	if codec != "" && info.Bitrate > 0 {
		return fmt.Sprintf("%s %d kbps", codec, (info.Bitrate+500)/1000)
	}
	return codec
}

func sourceDetails(info playback.SourceInfo) string {
	label := sourceLabel(info)
	if label == "" {
		return ""
	}
	details := "音源 " + label
	if info.SampleRate > 0 {
		details += fmt.Sprintf(" · %g kHz", float64(info.SampleRate)/1000)
	}
	if info.Channels > 0 {
		details += fmt.Sprintf(" · %d 声道", info.Channels)
	}
	return details
}
