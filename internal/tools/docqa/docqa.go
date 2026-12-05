// Package docqa holds ai.chat-files (docs/specs/mvp.md, M5): a local index of the user's documents (SQLite) so only matching passages are sent to the AI provider.
//
// Each collection ("knowledge base") is one SQLite file <DataDir>/docqa/<id>.db with the
// chunks of its files, an FTS5 full-text index (BM25) and, optionally, embeddings
// for hybrid ranking. Indexing runs in a goroutine; the front end polls DocQAStatus.
package docqa

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/daemonx666/omnikit/internal/ai"
	"github.com/daemonx666/omnikit/internal/desktop"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/securestore"
	"github.com/daemonx666/omnikit/internal/settings"
)

// Deps are what the app passes in.
type Deps struct {
	// DataDir is OmniKit's app data folder. Use a subfolder for your files.
	DataDir string
	// NetworkAllowed reports whether the user allowed a tool to go online (Settings → Privacy).
	NetworkAllowed func(toolID string) bool
	// Desktop registers global-shortcut/tray actions, floating windows and the main window.
	Desktop *desktop.Desktop
	// Settings returns the current saved settings.
	Settings func() settings.Settings
	// Secure derives encryption keys kept in the system keychain.
	Secure *securestore.Store
	// AI sends requests to the user's AI providers (Stream, Complete, Embed).
	AI *ai.Gateway
}

// EmbedFunc turns texts into vectors (ai.Gateway.Embed satisfies it).
type EmbedFunc func(ctx context.Context, ref settings.ModelRef, texts []string) ([][]float32, error)

// Service holds methods the front end calls directly.
type Service struct {
	deps  Deps
	embed EmbedFunc

	mu   sync.Mutex
	runs map[string]*run
}

// New returns the service.
func New(d Deps) *Service {
	s := &Service{deps: d, runs: map[string]*run{}}
	s.embed = func(ctx context.Context, ref settings.ModelRef, texts []string) ([][]float32, error) {
		if d.AI == nil {
			return nil, &ai.Error{Code: ai.CodeNoProvider, Msg: "no AI gateway"}
		}
		return d.AI.Embed(ctx, ref, texts)
	}
	return s
}

// Register adds job processors and desktop actions. Called once before the app runs.
func Register(reg *jobs.Registry, d Deps) {
	_, _ = reg, d
}

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

func (s *Service) dir() string { return filepath.Join(s.deps.DataDir, "docqa") }

func (s *Service) dbPath(id string) (string, error) {
	if !idRe.MatchString(id) {
		return "", fmt.Errorf("invalid collection id %q", id)
	}
	return filepath.Join(s.dir(), id+".db"), nil
}

// open opens an existing collection.
func (s *Service) open(id string) (*store, error) {
	p, err := s.dbPath(id)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(p); err != nil {
		return nil, fmt.Errorf("collection %q not found", id)
	}
	return openStore(p)
}

// Collection describes one knowledge base.
type Collection struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Sources   []string          `json:"sources"`
	Files     int               `json:"files"`
	Chunks    int               `json:"chunks"`
	Failed    int               `json:"failed"`
	Embedding settings.ModelRef `json:"embedding"`
	UpdatedAt int64             `json:"updatedAt"` // unix ms of the last finished index run, 0 = never
	DBBytes   int64             `json:"dbBytes"`
	Indexing  bool              `json:"indexing"`
}

func (s *Service) describe(st *store, id string) Collection {
	ctx := context.Background()
	c := Collection{ID: id, Name: st.meta(ctx, "name"), Sources: []string{}}
	if c.Name == "" {
		c.Name = id
	}
	if src, err := st.sources(ctx); err == nil && src != nil {
		c.Sources = src
	}
	c.Files, c.Chunks, c.Failed = st.counts(ctx)
	c.Embedding = settings.ModelRef{Provider: st.meta(ctx, "emb_provider"), Model: st.meta(ctx, "emb_model")}
	c.UpdatedAt = st.metaInt(ctx, "updated_at")
	if fi, err := os.Stat(st.path); err == nil {
		c.DBBytes = fi.Size()
	}
	c.Indexing = s.running(id)
	return c
}

// DocQAList returns every collection, newest first.
func (s *Service) DocQAList() ([]Collection, error) {
	ents, err := os.ReadDir(s.dir())
	if err != nil {
		if os.IsNotExist(err) {
			return []Collection{}, nil
		}
		return nil, err
	}
	out := []Collection{}
	for _, e := range ents {
		id, ok := strings.CutSuffix(e.Name(), ".db")
		if !ok || !idRe.MatchString(id) {
			continue
		}
		st, err := openStore(filepath.Join(s.dir(), e.Name()))
		if err != nil {
			continue
		}
		c := s.describe(st, id)
		out = append(out, c)
		st.Close()
	}
	// Ids start with the creation time (hex seconds), so this is newest first.
	slices.SortFunc(out, func(a, b Collection) int { return strings.Compare(b.ID, a.ID) })
	return out, nil
}

// DocQACreate makes an empty collection.
func (s *Service) DocQACreate(name string) (Collection, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Collection{}, errors.New("DOCQA_NAME_EMPTY")
	}
	if len([]rune(name)) > 80 {
		return Collection{}, errors.New("DOCQA_NAME_LONG")
	}
	var b [4]byte
	_, _ = rand.Read(b[:])
	id := fmt.Sprintf("kb-%x-%s", time.Now().Unix(), hex.EncodeToString(b[:]))
	p, _ := s.dbPath(id)
	st, err := openStore(p)
	if err != nil {
		return Collection{}, err
	}
	defer st.Close()
	if err := st.setMeta(context.Background(), "name", name); err != nil {
		return Collection{}, err
	}
	return s.describe(st, id), nil
}

// DocQARename changes a collection's display name.
func (s *Service) DocQARename(id, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("DOCQA_NAME_EMPTY")
	}
	st, err := s.open(id)
	if err != nil {
		return err
	}
	defer st.Close()
	return st.setMeta(context.Background(), "name", name)
}

// DocQADelete stops indexing and deletes the collection's index file. The documents themselves are untouched.
func (s *Service) DocQADelete(id string) error {
	p, err := s.dbPath(id)
	if err != nil {
		return err
	}
	s.stopAndWait(id)
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.Remove(p + suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// DocQAGet returns one collection.
func (s *Service) DocQAGet(id string) (Collection, error) {
	st, err := s.open(id)
	if err != nil {
		return Collection{}, err
	}
	defer st.Close()
	return s.describe(st, id), nil
}

// DocQAFiles lists the indexed files of a collection.
func (s *Service) DocQAFiles(id string) ([]FileEntry, error) {
	st, err := s.open(id)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	fs, err := st.files(context.Background())
	if fs == nil {
		fs = []FileEntry{}
	}
	return fs, err
}

// DocQAAddPaths adds files and folders as sources and starts indexing. Paths are
// kept as given (absolute); unsupported single files are reported as an error.
func (s *Service) DocQAAddPaths(id string, paths []string) error {
	st, err := s.open(id)
	if err != nil {
		return err
	}
	ctx := context.Background()
	added := 0
	var bad []string
	for _, p := range paths {
		p = filepath.Clean(p)
		fi, err := os.Stat(p)
		if err != nil {
			bad = append(bad, filepath.Base(p))
			continue
		}
		if !fi.IsDir() && !supported(p) {
			bad = append(bad, filepath.Base(p))
			continue
		}
		if _, err := st.db.ExecContext(ctx, `INSERT OR IGNORE INTO sources(path, added_at) VALUES(?,?)`, p, time.Now().UnixMilli()); err != nil {
			st.Close()
			return err
		}
		added++
	}
	st.Close()
	if added > 0 {
		// A running pass would not see the new sources: stop it and start over (indexing is incremental).
		s.stopAndWait(id)
		if err := s.DocQAIndex(id, false); err != nil {
			return err
		}
	}
	if len(bad) > 0 && added == 0 {
		return fmt.Errorf("DOCQA_UNSUPPORTED: %s", strings.Join(bad, ", "))
	}
	return nil
}

// DocQARemoveSource removes a source and drops its files from the index.
func (s *Service) DocQARemoveSource(id, path string) error {
	s.stopAndWait(id)
	st, err := s.open(id)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	if _, err := st.db.ExecContext(ctx, `DELETE FROM sources WHERE path=?`, path); err != nil {
		return err
	}
	srcs, _ := st.sources(ctx)
	files, err := st.files(ctx)
	if err != nil {
		return err
	}
	for _, f := range files {
		keep := false
		for _, src := range srcs {
			if under(f.Path, src) {
				keep = true
				break
			}
		}
		if !keep {
			if err := st.deleteFile(ctx, f.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// DocQASetEmbedding picks (or with an empty model, clears) the embedding model. Changing
// it drops the stored vectors; the next index run embeds the chunks again.
func (s *Service) DocQASetEmbedding(id string, ref settings.ModelRef) error {
	s.stopAndWait(id)
	st, err := s.open(id)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	if ref.Model != "" && ref.Provider != "" {
		if p, ok := s.provider(ref.Provider); ok && p.Protocol == "anthropic" {
			return fmt.Errorf("%s: Anthropic has no embeddings API", ai.CodeUnsupport)
		}
	}
	if ref.Model == "" {
		ref.Provider = ""
	}
	if st.meta(ctx, "emb_provider") == ref.Provider && st.meta(ctx, "emb_model") == ref.Model {
		return nil
	}
	if err := st.clearEmbeddings(ctx); err != nil {
		return err
	}
	if err := st.setMeta(ctx, "emb_provider", ref.Provider); err != nil {
		return err
	}
	return st.setMeta(ctx, "emb_model", ref.Model)
}

func (s *Service) provider(id string) (settings.AIProvider, bool) {
	if s.deps.Settings == nil {
		return settings.AIProvider{}, false
	}
	for _, p := range s.deps.Settings().AIProviders {
		if p.ID == id {
			return p, true
		}
	}
	return settings.AIProvider{}, false
}

// DocQASearch finds the passages that best match query. With an embedding model set
// on the collection and useEmbedding true, the question text is sent to the embedding
// provider and ranking is hybrid; if that fails the result falls back to BM25 with a warning.
func (s *Service) DocQASearch(id, query string, k int, useEmbedding bool) (SearchResult, error) {
	return s.searchCtx(context.Background(), id, query, k, useEmbedding)
}

// searchCtx is DocQASearch with a context (used by tests).
func (s *Service) searchCtx(ctx context.Context, id, query string, k int, useEmbedding bool) (SearchResult, error) {
	if k <= 0 {
		k = 6
	}
	k = min(k, 30)
	st, err := s.open(id)
	if err != nil {
		return SearchResult{}, err
	}
	defer st.Close()
	res := SearchResult{Passages: []Passage{}, Mode: "bm25"}
	query = strings.TrimSpace(query)
	if query == "" {
		return res, nil
	}
	n := max(k*5, 30)
	bm, err := st.searchBM25(ctx, query, n)
	if err != nil {
		return res, err
	}
	var qv []float32
	var vec []cand
	ref := settings.ModelRef{Provider: st.meta(ctx, "emb_provider"), Model: st.meta(ctx, "emb_model")}
	if useEmbedding && ref.Model != "" {
		vs, err := s.embed(ctx, ref, []string{query})
		switch {
		case err != nil:
			res.Warning = err.Error()
		case len(vs) != 1 || len(vs[0]) == 0:
			res.Warning = "embedding returned no vector"
		default:
			qv = normalize(vs[0])
			if vec, err = st.searchVec(ctx, qv, n); err != nil {
				return res, err
			}
			res.Mode = "hybrid"
		}
	}
	ranked, err := st.rank(ctx, bm, vec, qv, k)
	if err != nil {
		return res, err
	}
	ps, err := st.passages(ctx, ranked)
	if err != nil {
		return res, err
	}
	res.Passages = ps
	return res, nil
}

// DocQAExts lists the file extensions that can be indexed.
func (s *Service) DocQAExts() []string { return exts() }
