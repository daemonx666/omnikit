package speechtools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/outpath"
)

// ErrNoSpeech means whisper found nothing to transcribe.
var ErrNoSpeech = errors.New("NO_SPEECH")

type sttOptions struct {
	recogOptions
	// Formats: any of txt, srt, vtt, json, md.
	Formats []string `json:"formats"`
}

// sttFormats is the output order and extension of each format.
var sttFormats = []struct{ id, ext string }{{"txt", ".txt"}, {"srt", ".srt"}, {"vtt", ".vtt"}, {"json", ".json"}, {"md", ".md"}}

// renderTranscript renders one output format of a transcript.
func renderTranscript(format, title string, tr *Transcript) []byte {
	switch format {
	case "txt":
		return []byte(TXT(tr.Segments))
	case "srt":
		return []byte(SRT(Cues(tr.Segments, 0, 2)))
	case "vtt":
		return []byte(VTT(Cues(tr.Segments, 0, 2)))
	case "json":
		return JSONOut(tr)
	case "md":
		return []byte(Markdown(title, tr.Segments))
	}
	return nil
}

func (s *Service) speechToText(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
	var o sttOptions
	if err := t.Decode(&o); err != nil {
		return jobs.Result{}, err
	}
	if len(o.Formats) == 0 {
		o.Formats = []string{"txt"}
	}
	for _, f := range o.Formats {
		if !slices.ContainsFunc(sttFormats, func(x struct{ id, ext string }) bool { return x.id == f }) {
			return jobs.Result{}, fmt.Errorf("unknown output format %q", f)
		}
	}
	tr, probe, err := s.transcribe(ctx, t.Input, o.recogOptions, t.Progress)
	if err != nil {
		return jobs.Result{}, err
	}
	if len(tr.Segments) == 0 {
		return jobs.Result{}, ErrNoSpeech
	}
	var outputs []string
	cleanup := func() {
		for _, p := range outputs {
			os.Remove(p)
		}
	}
	title := strings.TrimSuffix(baseNoExt(t.Input), "")
	for _, f := range sttFormats {
		if !slices.Contains(o.Formats, f.id) {
			continue
		}
		path := t.Out.For(t.Input, "", f.ext)
		if err := outpath.Write(path, renderTranscript(f.id, title, tr)); err != nil {
			cleanup()
			return jobs.Result{}, err
		}
		outputs = append(outputs, path)
	}
	texts := make([]string, len(tr.Segments))
	for i, sg := range tr.Segments {
		texts[i] = collapseSpaces(sg.Text)
	}
	return jobs.Result{
		Outputs: outputs,
		Note:    tr.Language,
		Data: map[string]any{
			"language": tr.Language,
			"text":     strings.Join(texts, "\n"),
			"segments": len(tr.Segments),
			"duration": probe.Seconds,
		},
	}, nil
}
