package cliptools

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	xdraw "golang.org/x/image/draw"
	_ "modernc.org/sqlite"
)

// Item is one history entry as the front end sees it.
type Item struct {
	ID         int64  `json:"id"`
	Kind       string `json:"kind"`
	Preview    string `json:"preview"`
	Thumb      string `json:"thumb"` // data URL, images only
	Size       int64  `json:"size"`
	Source     string `json:"source"`
	CreatedAt  int64  `json:"createdAt"`  // unix ms
	LastUsedAt int64  `json:"lastUsedAt"` // unix ms
	Pinned     bool   `json:"pinned"`
	Count      int    `json:"count"` // number of files for kind "files"
}

// Full is an entry with its whole content.
type Full struct {
	Item
	Text  string   `json:"text"`
	Image string   `json:"image"` // data URL
	Files []string `json:"files"`
}

// Query selects entries for List.
type Query struct {
	Text   string `json:"text"`
	Kind   string `json:"kind"` // "" = all
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

// Store is the SQLite history. Values are validated here in Go (the schema has no CHECK constraints).
type Store struct {
	db    *sql.DB
	keyFn func() ([]byte, error)

	mu      sync.Mutex
	key     []byte
	encrypt bool
}

// The schema deliberately has no CHECK constraints.
const schema = `
CREATE TABLE IF NOT EXISTS items (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	kind         TEXT    NOT NULL,
	content      BLOB    NOT NULL,
	preview      BLOB    NOT NULL,
	thumb        BLOB,
	hash         TEXT    NOT NULL,
	size         INTEGER NOT NULL,
	source       BLOB    NOT NULL,
	enc          INTEGER NOT NULL,
	created_at   INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL,
	pinned       INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS items_hash ON items(hash);
CREATE INDEX IF NOT EXISTS items_used ON items(pinned, last_used_at);
`

// OpenStore opens (creating) the database at path. keyFn supplies the 32-byte
// encryption key; it is only called when encryption is needed.
func OpenStore(path string, keyFn func() ([]byte, error)) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(5000)&_pragma=secure_delete(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	return &Store{db: db, keyFn: keyFn}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Encrypted reports whether new rows are written encrypted.
func (s *Store) Encrypted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.encrypt
}

func (s *Store) getKey() ([]byte, error) {
	if s.key != nil {
		return s.key, nil
	}
	if s.keyFn == nil {
		return nil, errors.New("no encryption key available")
	}
	k, err := s.keyFn()
	if err != nil {
		return nil, fmt.Errorf("encryption key: %w", err)
	}
	if len(k) != 32 {
		return nil, errors.New("encryption key must be 32 bytes")
	}
	s.key = k
	return k, nil
}

func seal(key, plain []byte, aad string) ([]byte, error) {
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return g.Seal(nonce, nonce, plain, []byte(aad)), nil
}

func open(key, data []byte, aad string) ([]byte, error) {
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	if len(data) < g.NonceSize() {
		return nil, errors.New("corrupt encrypted value")
	}
	return g.Open(nil, data[:g.NonceSize()], data[g.NonceSize():], []byte(aad))
}

// encode / decode a column value according to the row's enc flag. Callers hold s.mu.
func (s *Store) encode(plain []byte, enc bool, col string) ([]byte, error) {
	if plain == nil && col != "thumb" {
		plain = []byte{} // never bind NULL to a NOT NULL column
	}
	if !enc || len(plain) == 0 && col == "thumb" {
		return plain, nil
	}
	k, err := s.getKey()
	if err != nil {
		return nil, err
	}
	return seal(k, plain, col)
}

func (s *Store) decode(data []byte, enc bool, col string) ([]byte, error) {
	if !enc || len(data) == 0 && col == "thumb" {
		return data, nil
	}
	k, err := s.getKey()
	if err != nil {
		return nil, err
	}
	return open(k, data, col)
}

// canonical returns the bytes that identify an entry's content.
func canonical(c *Content) []byte {
	switch c.Kind {
	case KindText:
		return []byte(c.Text)
	case KindImage:
		return c.Image
	default:
		b, _ := json.Marshal(c.Files)
		return b
	}
}

// hashOf is a plain SHA-256 without encryption and an HMAC with the key when encrypting,
// so the hash column does not reveal whether two known texts were copied.
func (s *Store) hashOf(c *Content, enc bool) (string, error) {
	data := append([]byte(c.Kind+"\x00"), canonical(c)...)
	if !enc {
		sum := sha256.Sum256(data)
		return "s:" + hex.EncodeToString(sum[:]), nil
	}
	k, err := s.getKey()
	if err != nil {
		return "", err
	}
	m := hmac.New(sha256.New, k)
	m.Write(data)
	return "m:" + hex.EncodeToString(m.Sum(nil)), nil
}

func validate(c *Content) error {
	switch c.Kind {
	case KindText:
		if strings.TrimSpace(c.Text) == "" {
			return errors.New("empty text")
		}
		if len(c.Text) > MaxTextBytes {
			return errors.New("text too large")
		}
		if !utf8.ValidString(c.Text) {
			return errors.New("text is not valid UTF-8")
		}
	case KindImage:
		if len(c.Image) == 0 || len(c.Image) > MaxImageBytes {
			return errors.New("image size out of range")
		}
	case KindFiles:
		if len(c.Files) == 0 {
			return errors.New("no files")
		}
	default:
		return fmt.Errorf("unknown kind %q", c.Kind)
	}
	return nil
}

// SummarizeText makes the one-line preview of a text.
func SummarizeText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return s
}

func filesPreview(files []string) string {
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	return SummarizeText(strings.Join(names, ", "))
}

// makeThumb returns a PNG thumbnail (at most 160px wide, 120px high) and the image size.
func makeThumb(data []byte) (thumb []byte, w, h int, err error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	b := img.Bounds()
	w, h = b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return nil, 0, 0, errors.New("empty image")
	}
	tw, th := w, h
	if tw > 160 {
		th, tw = th*160/tw, 160
	}
	if th > 120 {
		tw, th = tw*120/th, 120
	}
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, tw, th))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Over, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, 0, 0, err
	}
	return out.Bytes(), w, h, nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Add records c, or moves an identical entry to the top. It reports the id and whether a row was created.
func (s *Store) Add(c *Content, now time.Time) (id int64, created bool, err error) {
	if err := validate(c); err != nil {
		return 0, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	enc := s.encrypt
	h, err := s.hashOf(c, enc)
	if err != nil {
		return 0, false, err
	}
	ms := now.UnixMilli()
	if err := s.db.QueryRow(`SELECT id FROM items WHERE hash = ?`, h).Scan(&id); err == nil {
		_, err = s.db.Exec(`UPDATE items SET last_used_at = ? WHERE id = ?`, ms, id)
		return id, false, err
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}

	var preview string
	var thumb []byte
	var size int64
	switch c.Kind {
	case KindText:
		preview, size = SummarizeText(c.Text), int64(len(c.Text))
	case KindImage:
		t, w, hh, terr := makeThumb(c.Image)
		if terr != nil {
			return 0, false, fmt.Errorf("unreadable image: %w", terr)
		}
		thumb, preview, size = t, fmt.Sprintf("%d×%d", w, hh), int64(len(c.Image))
	default:
		preview, size = filesPreview(c.Files), int64(len(c.Files))
	}
	content, err := s.encode(canonical(c), enc, "content")
	if err != nil {
		return 0, false, err
	}
	pv, err := s.encode([]byte(preview), enc, "preview")
	if err != nil {
		return 0, false, err
	}
	th, err := s.encode(thumb, enc, "thumb")
	if err != nil {
		return 0, false, err
	}
	src, err := s.encode([]byte(c.Source), enc, "source")
	if err != nil {
		return 0, false, err
	}
	res, err := s.db.Exec(`INSERT INTO items(kind, content, preview, thumb, hash, size, source, enc, created_at, last_used_at, pinned)
		VALUES(?,?,?,?,?,?,?,?,?,?,0)`, c.Kind, content, pv, th, h, size, src, b2i(enc), ms, ms)
	if err != nil {
		return 0, false, err
	}
	id, err = res.LastInsertId()
	return id, true, err
}

type row struct {
	Item
	enc     bool
	content []byte
	thumb   []byte
}

const cols = `id, kind, content, preview, thumb, size, source, enc, created_at, last_used_at, pinned`

func scanRow(sc interface{ Scan(...any) error }) (*row, []byte, []byte, error) {
	var r row
	var preview, source []byte
	var enc, pinned int
	if err := sc.Scan(&r.ID, &r.Kind, &r.content, &preview, &r.thumb, &r.Size, &source, &enc, &r.CreatedAt, &r.LastUsedAt, &pinned); err != nil {
		return nil, nil, nil, err
	}
	r.enc, r.Pinned = enc != 0, pinned != 0
	return &r, preview, source, nil
}

// fill decrypts the display fields. Callers hold s.mu.
func (s *Store) fill(r *row, preview, source []byte) error {
	p, err := s.decode(preview, r.enc, "preview")
	if err != nil {
		return err
	}
	src, err := s.decode(source, r.enc, "source")
	if err != nil {
		return err
	}
	r.Preview, r.Source = string(p), string(src)
	if r.Kind == KindFiles {
		r.Count = int(r.Size)
	}
	if len(r.thumb) > 0 {
		t, err := s.decode(r.thumb, r.enc, "thumb")
		if err != nil {
			return err
		}
		r.Thumb = dataURL(t)
	}
	return nil
}

func decodeDataURL(u string) ([]byte, error) {
	const p = "data:image/png;base64,"
	if !strings.HasPrefix(u, p) {
		return nil, errors.New("not an image")
	}
	return base64.StdEncoding.DecodeString(u[len(p):])
}

func dataURL(png []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

// List returns entries (pinned first, then most recently used) and whether more follow.
// Text search is case-insensitive over previews, source app and full text/file paths, in Go over decrypted rows.
func (s *Store) List(q Query) ([]Item, bool, error) {
	if q.Limit <= 0 || q.Limit > 500 {
		q.Limit = 50
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	if q.Kind != "" && q.Kind != KindText && q.Kind != KindImage && q.Kind != KindFiles {
		return nil, false, fmt.Errorf("unknown kind %q", q.Kind)
	}
	needle := strings.ToLower(strings.TrimSpace(q.Text))
	s.mu.Lock()
	defer s.mu.Unlock()
	where, args := "", []any{}
	if q.Kind != "" {
		where, args = "WHERE kind = ?", append(args, q.Kind)
	}
	sqlText := `SELECT ` + cols + ` FROM items ` + where + ` ORDER BY pinned DESC, last_used_at DESC, id DESC`
	if needle == "" {
		sqlText += ` LIMIT ? OFFSET ?`
		args = append(args, q.Limit+1, q.Offset)
	}
	rows, err := s.db.Query(sqlText, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []Item
	var more bool
	matched := 0
	for rows.Next() {
		r, pv, src, err := scanRow(rows)
		if err != nil {
			return nil, false, err
		}
		if needle != "" {
			if err := s.fill(r, pv, src); err != nil {
				return nil, false, err
			}
			hay := strings.ToLower(r.Preview + "\n" + r.Source)
			if !strings.Contains(hay, needle) && r.Kind != KindImage {
				full, err := s.decode(r.content, r.enc, "content")
				if err != nil {
					return nil, false, err
				}
				hay = strings.ToLower(string(full))
			}
			if !strings.Contains(hay, needle) {
				continue
			}
			matched++
			if matched <= q.Offset {
				continue
			}
		} else if err := s.fill(r, pv, src); err != nil {
			return nil, false, err
		}
		if len(out) == q.Limit {
			more = true
			break
		}
		out = append(out, r.Item)
	}
	return out, more, rows.Err()
}

// Get returns one entry with its content.
func (s *Store) Get(id int64) (*Full, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, pv, src, err := scanRow(s.db.QueryRow(`SELECT `+cols+` FROM items WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("item not found")
	}
	if err != nil {
		return nil, err
	}
	if err := s.fill(r, pv, src); err != nil {
		return nil, err
	}
	content, err := s.decode(r.content, r.enc, "content")
	if err != nil {
		return nil, err
	}
	f := &Full{Item: r.Item}
	switch r.Kind {
	case KindText:
		f.Text = string(content)
	case KindImage:
		f.Image = dataURL(content)
	case KindFiles:
		if err := json.Unmarshal(content, &f.Files); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// Touch moves an entry to the top.
func (s *Store) Touch(id int64, now time.Time) error {
	return s.exec(`UPDATE items SET last_used_at = ? WHERE id = ?`, now.UnixMilli(), id)
}

// Pin pins or unpins an entry. Pinned entries are exempt from pruning.
func (s *Store) Pin(id int64, pinned bool) error {
	return s.exec(`UPDATE items SET pinned = ? WHERE id = ?`, b2i(pinned), id)
}

// Delete removes an entry.
func (s *Store) Delete(id int64) error { return s.exec(`DELETE FROM items WHERE id = ?`, id) }

func (s *Store) exec(q string, args ...any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("item not found")
	}
	return nil
}

// Clear deletes everything, or everything except pinned entries.
func (s *Store) Clear(keepPinned bool) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := `DELETE FROM items`
	if keepPinned {
		q += ` WHERE pinned = 0`
	}
	res, err := s.db.Exec(q)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	_, _ = s.db.Exec(`VACUUM`)
	return n, nil
}

// Prune removes unpinned entries older than keepDays (0 = no age limit) and
// those beyond the newest maxItems (<= 0 = no count limit). It returns how many were removed.
func (s *Store) Prune(maxItems, keepDays int, now time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var total int64
	if keepDays > 0 {
		cut := now.Add(-time.Duration(keepDays) * 24 * time.Hour).UnixMilli()
		res, err := s.db.Exec(`DELETE FROM items WHERE pinned = 0 AND last_used_at < ?`, cut)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	if maxItems > 0 {
		res, err := s.db.Exec(`DELETE FROM items WHERE pinned = 0 AND id NOT IN
			(SELECT id FROM items WHERE pinned = 0 ORDER BY last_used_at DESC, id DESC LIMIT ?)`, maxItems)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}

// Count returns the number of entries.
func (s *Store) Count() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM items`).Scan(&n)
	return n, err
}

// SetEncrypt switches encryption for new rows and re-encodes every existing row
// (and its dedupe hash) to match, in one transaction. If the key is unavailable it fails and changes nothing.
func (s *Store) SetEncrypt(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, err := s.mixedCount(on)
	if err != nil {
		return err
	}
	if n > 0 {
		if on {
			if _, err := s.getKey(); err != nil {
				return err
			}
		}
		if err := s.reencode(on); err != nil {
			return err
		}
		_, _ = s.db.Exec(`VACUUM`) // drop freed pages that held the old encoding
	}
	s.encrypt = on
	return nil
}

// Prepare fetches the encryption key now (when encryption is on), so a keychain
// prompt appears when history is switched on rather than at the first copy.
func (s *Store) Prepare() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.encrypt {
		return nil
	}
	_, err := s.getKey()
	return err
}

func (s *Store) mixedCount(on bool) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM items WHERE enc != ?`, b2i(on)).Scan(&n)
	return n, err
}

type rawRow struct {
	id                              int64
	kind                            string
	content, preview, thumb, source []byte
	enc                             bool
}

func (s *Store) reencode(on bool) error {
	rows, err := s.db.Query(`SELECT id, kind, content, preview, thumb, source, enc FROM items WHERE enc != ?`, b2i(on))
	if err != nil {
		return err
	}
	var todo []rawRow
	for rows.Next() {
		var r rawRow
		var enc int
		if err := rows.Scan(&r.id, &r.kind, &r.content, &r.preview, &r.thumb, &r.source, &enc); err != nil {
			rows.Close()
			return err
		}
		r.enc = enc != 0
		todo = append(todo, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range todo {
		conv := func(b []byte, col string) ([]byte, error) {
			plain, err := s.decode(b, r.enc, col)
			if err != nil {
				return nil, err
			}
			return s.encode(plain, on, col)
		}
		plain, err := s.decode(r.content, r.enc, "content")
		if err != nil {
			return err
		}
		c := &Content{Kind: r.kind}
		switch r.kind {
		case KindText:
			c.Text = string(plain)
		case KindImage:
			c.Image = plain
		default:
			if err := json.Unmarshal(plain, &c.Files); err != nil {
				return err
			}
		}
		h, err := s.hashOf(c, on)
		if err != nil {
			return err
		}
		content, err := conv(r.content, "content")
		if err != nil {
			return err
		}
		pv, err := conv(r.preview, "preview")
		if err != nil {
			return err
		}
		th, err := conv(r.thumb, "thumb")
		if err != nil {
			return err
		}
		src, err := conv(r.source, "source")
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE items SET content=?, preview=?, thumb=?, source=?, hash=?, enc=? WHERE id=?`,
			content, pv, th, src, h, b2i(on), r.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func sha256hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
