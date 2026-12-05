package filetools

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// RenameOp renames one file or folder. Both paths are absolute and in the same folder.
type RenameOp struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// RenameReport is returned by ApplyRename and UndoRename.
type RenameReport struct {
	Count int `json:"count"`
	// Time is when the batch was applied (Unix ms).
	Time int64 `json:"time"`
}

// RenameInfo describes the batch UndoRename would revert.
type RenameInfo struct {
	Available bool  `json:"available"`
	Count     int   `json:"count"`
	Time      int64 `json:"time"`
}

type renameLog struct {
	Time int64      `json:"time"`
	Ops  []RenameOp `json:"ops"`
	file string
}

var winReserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// ValidateFileName checks a new name against what Windows and macOS accept, so a
// rename that works here also works on a USB stick shared with the other system.
func ValidateFileName(name string) error {
	switch {
	case name == "" || name == "." || name == "..":
		return errors.New("empty name")
	case !utf8.ValidString(name):
		return errors.New("invalid UTF-8")
	case len(name) > 255:
		return errors.New("name too long")
	case strings.ContainsAny(name, "<>:\"/\\|?*"):
		return errors.New("illegal character")
	case strings.HasSuffix(name, ".") || strings.HasSuffix(name, " "):
		return errors.New("ends with dot or space")
	}
	for _, r := range name {
		if r < 0x20 {
			return errors.New("control character")
		}
	}
	stem := name
	if i := strings.IndexByte(name, '.'); i >= 0 {
		stem = name[:i]
	}
	if winReserved[strings.ToUpper(strings.TrimRight(stem, " "))] {
		return errors.New("reserved name")
	}
	return nil
}

func key(p string) string { return strings.ToLower(filepath.Clean(p)) }

// validateRename checks a whole batch before touching the disk and drops no-op entries.
func validateRename(ops []RenameOp) ([]RenameOp, error) {
	var eff []RenameOp
	sources := map[string]bool{}
	for _, op := range ops {
		if !filepath.IsAbs(op.From) || !filepath.IsAbs(op.To) {
			return nil, errors.New("paths must be absolute")
		}
		if filepath.Dir(op.From) != filepath.Dir(op.To) {
			return nil, fmt.Errorf("%s: rename cannot move files to another folder", filepath.Base(op.From))
		}
		if op.From == op.To {
			continue
		}
		if _, err := os.Lstat(op.From); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(op.From), err)
		}
		if err := ValidateFileName(filepath.Base(op.To)); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(op.To), err)
		}
		if sources[key(op.From)] {
			return nil, fmt.Errorf("%s listed twice", filepath.Base(op.From))
		}
		sources[key(op.From)] = true
		eff = append(eff, op)
	}
	targets := map[string]bool{}
	for _, op := range eff {
		k := key(op.To)
		if targets[k] {
			return nil, fmt.Errorf("duplicate target name %s", filepath.Base(op.To))
		}
		targets[k] = true
		if _, err := os.Lstat(op.To); err == nil && !sources[k] {
			return nil, fmt.Errorf("%s already exists", filepath.Base(op.To))
		}
	}
	return eff, nil
}

func tempName(dir string) string {
	var b [6]byte
	rand.Read(b[:])
	return filepath.Join(dir, ".omnikit-rn-"+hex.EncodeToString(b[:]))
}

// renameAll does the rename in two phases (every source to a temporary name, then each
// to its final name) so swaps and chains work. On any failure it puts everything back.
func renameAll(ops []RenameOp) error {
	type step struct{ from, tmp, to string }
	steps := make([]step, len(ops))
	for i, op := range ops {
		steps[i] = step{from: op.From, tmp: tempName(filepath.Dir(op.From)), to: op.To}
	}
	phase1, phase2 := 0, 0
	rollback := func() {
		for i := phase2 - 1; i >= 0; i-- {
			os.Rename(steps[i].to, steps[i].tmp)
		}
		for i := phase1 - 1; i >= 0; i-- {
			os.Rename(steps[i].tmp, steps[i].from)
		}
	}
	for i, s := range steps {
		if err := os.Rename(s.from, s.tmp); err != nil {
			rollback()
			return fmt.Errorf("%s: %w", filepath.Base(s.from), err)
		}
		phase1 = i + 1
	}
	for i, s := range steps {
		if _, err := os.Lstat(s.to); err == nil {
			// A foreign file appeared since validation (our own sources are already moved away).
			rollback()
			return fmt.Errorf("%s already exists", filepath.Base(s.to))
		}
		if err := os.Rename(s.tmp, s.to); err != nil {
			rollback()
			return fmt.Errorf("%s: %w", filepath.Base(s.to), err)
		}
		phase2 = i + 1
	}
	return nil
}

func (s *Service) undoDir() string {
	return filepath.Join(s.deps.DataDir, "rename-undo")
}

// ApplyRename validates and executes a rename batch. All or nothing.
func (s *Service) ApplyRename(ops []RenameOp) (RenameReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	eff, err := validateRename(ops)
	if err != nil {
		return RenameReport{}, err
	}
	if len(eff) == 0 {
		return RenameReport{}, nil
	}
	if err := renameAll(eff); err != nil {
		return RenameReport{}, err
	}
	l := &renameLog{Time: time.Now().UnixMilli(), Ops: eff}
	s.saveRenameLog(l)
	s.undo = append(s.undo, l)
	return RenameReport{Count: len(eff), Time: l.Time}, nil
}

func (s *Service) saveRenameLog(l *renameLog) {
	if s.deps.DataDir == "" {
		return
	}
	if err := os.MkdirAll(s.undoDir(), 0o755); err != nil {
		return
	}
	data, _ := json.Marshal(l)
	name := filepath.Join(s.undoDir(), fmt.Sprintf("%d.json", l.Time))
	for i := 1; ; i++ {
		if _, err := os.Stat(name); err != nil {
			break
		}
		name = filepath.Join(s.undoDir(), fmt.Sprintf("%d-%d.json", l.Time, i))
	}
	if os.WriteFile(name, data, 0o600) == nil {
		l.file = name
	}
	// Keep the newest 20 logs.
	if ents, err := os.ReadDir(s.undoDir()); err == nil && len(ents) > 20 {
		var names []string
		for _, e := range ents {
			names = append(names, e.Name())
		}
		sort.Strings(names)
		for _, n := range names[:len(names)-20] {
			os.Remove(filepath.Join(s.undoDir(), n))
		}
	}
}

// lastRenameLog returns the newest batch, from memory or from disk (after a restart).
func (s *Service) lastRenameLog() *renameLog {
	if n := len(s.undo); n > 0 {
		return s.undo[n-1]
	}
	if s.deps.DataDir == "" {
		return nil
	}
	ents, err := os.ReadDir(s.undoDir())
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for i := len(names) - 1; i >= 0; i-- {
		p := filepath.Join(s.undoDir(), names[i])
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var l renameLog
		if json.Unmarshal(data, &l) == nil && len(l.Ops) > 0 {
			l.file = p
			return &l
		}
		os.Remove(p)
	}
	return nil
}

// LastRename says whether there is something to undo.
func (s *Service) LastRename() RenameInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.lastRenameLog()
	if l == nil {
		return RenameInfo{}
	}
	return RenameInfo{Available: true, Count: len(l.Ops), Time: l.Time}
}

// UndoRename reverts the last batch. It fails (changing nothing) if a file moved or was replaced since.
func (s *Service) UndoRename() (RenameReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.lastRenameLog()
	if l == nil {
		return RenameReport{}, errors.New("nothing to undo")
	}
	rev := make([]RenameOp, len(l.Ops))
	sources := map[string]bool{}
	for i, op := range l.Ops {
		rev[i] = RenameOp{From: op.To, To: op.From}
		sources[key(op.To)] = true
	}
	for _, op := range rev {
		if _, err := os.Lstat(op.From); err != nil {
			return RenameReport{}, fmt.Errorf("%s: %w", filepath.Base(op.From), err)
		}
		if _, err := os.Lstat(op.To); err == nil && !sources[key(op.To)] {
			return RenameReport{}, fmt.Errorf("%s already exists", filepath.Base(op.To))
		}
	}
	if err := renameAll(rev); err != nil {
		return RenameReport{}, err
	}
	if n := len(s.undo); n > 0 && s.undo[n-1] == l {
		s.undo = s.undo[:n-1]
	}
	if l.file != "" {
		os.Remove(l.file)
	}
	return RenameReport{Count: len(rev), Time: l.Time}, nil
}
