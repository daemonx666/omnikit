package media

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// Service exposes FFmpeg status and media info to the front end.
type Service struct {
	FF *FFmpeg
	// SaveOverride stores a user-chosen program path in Settings ("" clears it).
	SaveOverride func(name, path string) error
}

// ProgramStatus describes an external program.
type ProgramStatus struct {
	Name    string `json:"name"`
	Found   bool   `json:"found"`
	Path    string `json:"path"`
	Version string `json:"version"`
	// Candidates are the places OmniKit looks, for the help text.
	Candidates []string `json:"candidates"`
}

// MediaFFmpegInfo returns details of the FFmpeg build, or an error FFMPEG_NOT_FOUND.
func (s *Service) MediaFFmpegInfo() (*Info, error) {
	return s.FF.Info(context.Background())
}

// MediaProbe reads streams and duration of a media file.
func (s *Service) MediaProbe(path string) (*Probe, error) {
	return s.FF.Probe(context.Background(), path)
}

// MediaProgram reports whether an external program (ffmpeg, whisper-cli) is available.
func (s *Service) MediaProgram(name string) ProgramStatus {
	st := ProgramStatus{Name: name, Candidates: s.FF.Loc.Candidates(name)}
	p, err := s.FF.Loc.Find(name)
	if err != nil {
		return st
	}
	st.Found, st.Path = true, p
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	arg := "-version"
	if name != "ffmpeg" {
		arg = "--help"
	}
	cmd := exec.CommandContext(ctx, p, arg)
	hideWindow(cmd)
	out, _ := cmd.CombinedOutput()
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if len(line) > 120 {
		line = line[:120]
	}
	st.Version = line
	return st
}

// MediaSetProgramPath sets (or with "" clears) the path for an external program.
func (s *Service) MediaSetProgramPath(name, path string) (ProgramStatus, error) {
	return s.setProgramPath(name, path, nativeMediaRequired())
}

func (s *Service) setProgramPath(name, path string, requireNative bool) (ProgramStatus, error) {
	// Check before persisting or MediaProgram's normal version invocation. Existing
	// settings are left intact; Locator.Find simply continues past old Intel paths.
	if path != "" && requireNative && mediaArchitecture(path) == mediaIntelOnly {
		return ProgramStatus{}, ErrIntelOnly
	}

	if s.SaveOverride != nil {
		if err := s.SaveOverride(name, path); err != nil {
			return ProgramStatus{}, err
		}
	}
	s.FF.Loc.Forget(name)
	if name == "ffmpeg" {
		s.FF.Forget()
	}
	return s.MediaProgram(name), nil
}
