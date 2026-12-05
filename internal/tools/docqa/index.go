package docqa

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/daemonx666/omnikit/internal/ai"
	"github.com/daemonx666/omnikit/internal/settings"
	"github.com/daemonx666/omnikit/internal/textextract"
)

var (
	exts      = textextract.Exts
	supported = textextract.Supported
	errBusy   = errors.New("DOCQA_BUSY")
)

// IndexStatus is the progress of the latest indexing run of a collection.
type IndexStatus struct {
	Running bool `json:"running"`
	// Phase is "idle" (never run), "scan", "index", "done", "cancelled" or "error".
	Phase   string `json:"phase"`
	Total   int    `json:"total"`
	Done    int    `json:"done"`
	Current string `json:"current"`
	Added   int    `json:"added"`
	Updated int    `json:"updated"`
	Removed int    `json:"removed"`
	Skipped int    `json:"skipped"` // unchanged
	Failed  int    `json:"failed"`
	// Missing lists sources that could not be read (e.g. an unplugged drive); their files were kept.
	Missing []string `json:"missing"`
	Error   string   `json:"error"`
}

type run struct {
	cancel context.CancelFunc
	done   chan struct{}
	mu     sync.Mutex
	st     IndexStatus
}

func (r *run) update(f func(*IndexStatus)) {
	r.mu.Lock()
	f(&r.st)
	r.mu.Unlock()
}

func (r *run) snapshot() IndexStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.st
	st.Missing = slices.Clone(st.Missing)
	return st
}

func (s *Service) running(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.runs[id]
	if r == nil {
		return false
	}
	select {
	case <-r.done:
		return false
	default:
		return true
	}
}

func (s *Service) stopAndWait(id string) {
	s.mu.Lock()
	r := s.runs[id]
	s.mu.Unlock()
	if r != nil {
		r.cancel()
		<-r.done
	}
}

// DocQAStatus reports the indexing progress of a collection.
func (s *Service) DocQAStatus(id string) IndexStatus {
	s.mu.Lock()
	r := s.runs[id]
	s.mu.Unlock()
	if r == nil {
		return IndexStatus{Phase: "idle", Missing: []string{}}
	}
	st := r.snapshot()
	select {
	case <-r.done:
		st.Running = false
	default:
		st.Running = true
	}
	if st.Missing == nil {
		st.Missing = []string{}
	}
	return st
}

// DocQACancel stops a running index run (finished files stay indexed).
func (s *Service) DocQACancel(id string) {
	s.mu.Lock()
	r := s.runs[id]
	s.mu.Unlock()
	if r != nil {
		r.cancel()
	}
}

// DocQAIndex starts a background run that scans the sources, indexes new and changed
// files, and drops files that disappeared. With force every file is read again.
func (s *Service) DocQAIndex(id string, force bool) error {
	if _, err := s.dbPath(id); err != nil {
		return err
	}
	s.mu.Lock()
	if r := s.runs[id]; r != nil {
		select {
		case <-r.done:
		default:
			s.mu.Unlock()
			return errBusy
		}
	}
	st, err := s.open(id)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &run{cancel: cancel, done: make(chan struct{}), st: IndexStatus{Phase: "scan", Missing: []string{}}}
	s.runs[id] = r
	s.mu.Unlock()
	go func() {
		defer close(r.done)
		defer cancel()
		defer st.Close()
		s.indexRun(ctx, st, r, force)
	}()
	return nil
}

// waitIndex blocks until the collection's run finishes (tests).
func (s *Service) waitIndex(id string) IndexStatus {
	s.mu.Lock()
	r := s.runs[id]
	s.mu.Unlock()
	if r != nil {
		<-r.done
	}
	return s.DocQAStatus(id)
}

type found struct {
	path  string
	size  int64
	mtime int64
}

// scan walks the sources (recursively, skipping hidden entries) and returns supported files.
func scan(ctx context.Context, sources []string) (files []found, missing []string) {
	seen := map[string]bool{}
	for _, src := range sources {
		fi, err := os.Stat(src)
		if err != nil {
			missing = append(missing, src)
			continue
		}
		add := func(p string, info fs.FileInfo) {
			if !seen[p] && supported(p) {
				seen[p] = true
				files = append(files, found{p, info.Size(), info.ModTime().UnixMilli()})
			}
		}
		if !fi.IsDir() {
			add(src, fi)
			continue
		}
		_ = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				return nil // unreadable entry: skip
			}
			if p != src && strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			if info, err := d.Info(); err == nil {
				add(p, info)
			}
			return nil
		})
	}
	return
}

const embedBatch = 32

func embKey(ref settings.ModelRef) string {
	if ref.Model == "" {
		return ""
	}
	return ref.Provider + "/" + ref.Model
}

func (s *Service) indexRun(ctx context.Context, st *store, r *run, force bool) {
	fail := func(err error) {
		r.update(func(x *IndexStatus) { x.Phase, x.Error = "error", err.Error() })
	}
	finish := func() {
		_ = st.setMeta(context.Background(), "updated_at", strconv.FormatInt(time.Now().UnixMilli(), 10))
		r.update(func(x *IndexStatus) {
			if ctx.Err() != nil {
				x.Phase = "cancelled"
			} else if x.Phase != "error" {
				x.Phase = "done"
			}
			x.Current = ""
		})
	}
	defer finish()

	sources, err := st.sources(ctx)
	if err != nil {
		fail(err)
		return
	}
	ref := settings.ModelRef{Provider: st.meta(ctx, "emb_provider"), Model: st.meta(ctx, "emb_model")}
	ek := embKey(ref)
	existing, err := st.files(ctx)
	if err != nil {
		fail(err)
		return
	}
	byPath := map[string]FileEntry{}
	for _, f := range existing {
		byPath[f.Path] = f
	}
	list, missing := scan(ctx, sources)
	if ctx.Err() != nil {
		return
	}
	r.update(func(x *IndexStatus) { x.Missing = append(x.Missing, missing...) })

	// Files that vanished from sources we could read.
	seen := map[string]bool{}
	for _, f := range list {
		seen[f.path] = true
	}
	for _, f := range existing {
		if seen[f.Path] {
			continue
		}
		lost := false
		for _, src := range sources {
			if under(f.Path, src) && slices.Contains(missing, src) {
				lost = true
			}
		}
		if !lost {
			if err := st.deleteFile(ctx, f.ID); err != nil {
				fail(err)
				return
			}
			r.update(func(x *IndexStatus) { x.Removed++ })
		}
	}

	var todo []found
	for _, f := range list {
		old, ok := byPath[f.path]
		if ok && !force && old.Size == f.size && old.Mtime == f.mtime && old.EmbModel == ek {
			r.update(func(x *IndexStatus) {
				x.Skipped++
				if old.Status == statusError {
					x.Failed++
				}
			})
			continue
		}
		todo = append(todo, f)
	}
	r.update(func(x *IndexStatus) { x.Total, x.Phase = len(todo), "index" })

	for _, f := range todo {
		if ctx.Err() != nil {
			return
		}
		r.update(func(x *IndexStatus) { x.Current = f.path })
		_, existed := byPath[f.path]
		rec, chunks, vecs, err := s.indexFile(ctx, f, ref)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			// Embedding trouble (key, network) would repeat for every file: stop the run.
			var ae *ai.Error
			if errors.As(err, &ae) {
				fail(err)
				return
			}
			rec = FileEntry{Path: f.path, Size: f.size, Mtime: f.mtime, Status: statusError, Error: err.Error()}
			chunks, vecs = nil, nil
		}
		if rec.Status == statusError {
			r.update(func(x *IndexStatus) { x.Failed++ })
		}
		if err := st.putFile(ctx, rec, chunks, vecs, time.Now().UnixMilli()); err != nil {
			if ctx.Err() != nil {
				return
			}
			fail(err)
			return
		}
		r.update(func(x *IndexStatus) {
			x.Done++
			if existed {
				x.Updated++
			} else {
				x.Added++
			}
		})
	}
}

// indexFile reads, chunks and (if a model is set) embeds one file.
func (s *Service) indexFile(ctx context.Context, f found, ref settings.ModelRef) (FileEntry, []Chunk, [][]float32, error) {
	rec := FileEntry{Path: f.path, Size: f.size, Mtime: f.mtime, Status: statusOK}
	doc, err := textextract.File(ctx, f.path)
	if err != nil {
		if errors.Is(err, textextract.ErrNoText) {
			rec.Status = statusEmpty
			return rec, nil, nil, nil
		}
		return rec, nil, nil, err
	}
	rec.Pages = len(doc.Pages)
	rec.Trunc = doc.Truncated
	chunks := ChunkDoc(doc.Text, doc.Pages)
	if len(chunks) == 0 {
		rec.Status = statusEmpty
		return rec, nil, nil, nil
	}
	if ref.Model == "" {
		return rec, chunks, nil, nil
	}
	var vecs [][]float32
	for i := 0; i < len(chunks); i += embedBatch {
		end := min(i+embedBatch, len(chunks))
		texts := make([]string, 0, end-i)
		for _, c := range chunks[i:end] {
			texts = append(texts, c.Text)
		}
		vs, err := s.embed(ctx, ref, texts)
		if err != nil {
			return rec, nil, nil, err
		}
		if len(vs) != len(texts) {
			return rec, nil, nil, &ai.Error{Code: ai.CodeHTTP, Msg: "embedding count mismatch"}
		}
		for _, v := range vs {
			vecs = append(vecs, normalize(v))
		}
	}
	rec.EmbModel = embKey(ref)
	return rec, chunks, vecs, nil
}
