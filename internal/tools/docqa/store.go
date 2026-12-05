package docqa

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

// Schema notes: no CHECK constraints (values are validated in Go). chunks_fts holds
// the tokenized text of chunks.text under the same rowid (see ftsTokens).
const schema = `
CREATE TABLE IF NOT EXISTS meta (
  k TEXT NOT NULL PRIMARY KEY,
  v TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sources (
  path TEXT NOT NULL PRIMARY KEY,
  added_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS files (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  path TEXT NOT NULL UNIQUE,
  size INTEGER NOT NULL,
  mtime INTEGER NOT NULL,
  pages INTEGER NOT NULL DEFAULT 0,
  chunks INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL,
  error TEXT NOT NULL DEFAULT '',
  emb_model TEXT NOT NULL DEFAULT '',
  truncated INTEGER NOT NULL DEFAULT 0,
  indexed_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS chunks (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  file_id INTEGER NOT NULL,
  seq INTEGER NOT NULL,
  page INTEGER NOT NULL DEFAULT 0,
  char_off INTEGER NOT NULL DEFAULT 0,
  text TEXT NOT NULL,
  emb BLOB
);
CREATE INDEX IF NOT EXISTS chunks_file ON chunks(file_id);
CREATE VIRTUAL TABLE IF NOT EXISTS chunks_fts USING fts5(tok, tokenize='unicode61 remove_diacritics 2');
`

// File statuses.
const (
	statusOK    = "ok"
	statusEmpty = "empty" // no extractable text (scanned PDF, empty file)
	statusError = "error"
)

type store struct {
	db   *sql.DB
	path string
}

func openStore(path string) (*store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create index: %w", err)
	}
	return &store{db: db, path: path}, nil
}

func (s *store) Close() error { return s.db.Close() }

func (s *store) meta(ctx context.Context, k string) string {
	var v string
	_ = s.db.QueryRowContext(ctx, `SELECT v FROM meta WHERE k=?`, k).Scan(&v)
	return v
}

func (s *store) setMeta(ctx context.Context, k, v string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO meta(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, k, v)
	return err
}

func (s *store) metaInt(ctx context.Context, k string) int64 {
	n, _ := strconv.ParseInt(s.meta(ctx, k), 10, 64)
	return n
}

func (s *store) sources(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path FROM sources ORDER BY added_at, path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// FileEntry is an indexed file.
type FileEntry struct {
	ID       int64  `json:"-"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Mtime    int64  `json:"mtime"`
	Pages    int    `json:"pages"`
	Chunks   int    `json:"chunks"`
	Status   string `json:"status"`
	Error    string `json:"error"`
	EmbModel string `json:"-"`
	Trunc    bool   `json:"truncated"`
}

func (s *store) files(ctx context.Context) ([]FileEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, path, size, mtime, pages, chunks, status, error, emb_model, truncated FROM files ORDER BY path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FileEntry
	for rows.Next() {
		var f FileEntry
		var tr int
		if err := rows.Scan(&f.ID, &f.Path, &f.Size, &f.Mtime, &f.Pages, &f.Chunks, &f.Status, &f.Error, &f.EmbModel, &tr); err != nil {
			return nil, err
		}
		f.Trunc = tr != 0
		out = append(out, f)
	}
	return out, rows.Err()
}

// deleteFile removes a file and its chunks inside tx.
func deleteFileTx(ctx context.Context, tx *sql.Tx, id int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM chunks_fts WHERE rowid IN (SELECT id FROM chunks WHERE file_id=?)`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM chunks WHERE file_id=?`, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM files WHERE id=?`, id)
	return err
}

func (s *store) deleteFile(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := deleteFileTx(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// putFile replaces the record and chunks of path atomically. vecs may be nil
// (no embeddings) or one normalized vector per chunk.
func (s *store) putFile(ctx context.Context, f FileEntry, chunks []Chunk, vecs [][]float32, now int64) error {
	if vecs != nil && len(vecs) != len(chunks) {
		return fmt.Errorf("got %d vectors for %d chunks", len(vecs), len(chunks))
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old int64
	switch err := tx.QueryRowContext(ctx, `SELECT id FROM files WHERE path=?`, f.Path).Scan(&old); err {
	case nil:
		if err := deleteFileTx(ctx, tx, old); err != nil {
			return err
		}
	case sql.ErrNoRows:
	default:
		return err
	}
	trunc := 0
	if f.Trunc {
		trunc = 1
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO files(path,size,mtime,pages,chunks,status,error,emb_model,truncated,indexed_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		f.Path, f.Size, f.Mtime, f.Pages, len(chunks), f.Status, f.Error, f.EmbModel, trunc, now)
	if err != nil {
		return err
	}
	fid, _ := res.LastInsertId()
	for i, c := range chunks {
		var blob any
		if vecs != nil {
			blob = encodeVec(vecs[i])
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO chunks(file_id,seq,page,char_off,text,emb) VALUES(?,?,?,?,?,?)`, fid, i, c.Page, c.Offset, c.Text, blob)
		if err != nil {
			return err
		}
		cid, _ := r.LastInsertId()
		if _, err := tx.ExecContext(ctx, `INSERT INTO chunks_fts(rowid, tok) VALUES(?,?)`, cid, ftsTokens(c.Text)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// clearEmbeddings drops all vectors and marks files as needing re-embedding.
func (s *store) clearEmbeddings(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE chunks SET emb=NULL`); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE files SET emb_model=''`)
	return err
}

func (s *store) counts(ctx context.Context) (files, chunks, failed int) {
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(chunks),0), COALESCE(SUM(status='error'),0) FROM files`).Scan(&files, &chunks, &failed)
	return
}

// passages loads display data for ranked candidates.
func (s *store) passages(ctx context.Context, cs []cand) ([]Passage, error) {
	out := make([]Passage, 0, len(cs))
	for _, c := range cs {
		var p Passage
		err := s.db.QueryRowContext(ctx, `SELECT c.id, f.path, c.page, c.char_off, c.text FROM chunks c JOIN files f ON f.id=c.file_id WHERE c.id=?`, c.id).
			Scan(&p.ID, &p.Path, &p.Page, &p.Offset, &p.Text)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		p.Name = filepath.Base(p.Path)
		p.Score = c.bm
		out = append(out, p)
	}
	return out, nil
}

// under reports whether path is src or inside it.
func under(path, src string) bool {
	if path == src {
		return true
	}
	return strings.HasPrefix(path, strings.TrimRight(src, string(filepath.Separator))+string(filepath.Separator))
}
