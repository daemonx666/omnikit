package filesvc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func folderFixtureRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}
func folderFixtureFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
func folderRowsByPath(rows []FolderRow) map[string]FolderRow {
	out := make(map[string]FolderRow, len(rows))
	for _, row := range rows {
		out[row.Path] = row
	}
	return out
}
func folderTestLimits() folderLimits {
	return folderLimits{FolderMaxEntries, FolderMaxDepth, FolderMaxFileBytes, FolderMaxReadBytes}
}

func TestCompareFoldersContentsAndStableOrdering(t *testing.T) {
	left, right := folderFixtureRoot(t), folderFixtureRoot(t)
	for _, root := range []string{left, right} {
		folderFixtureFile(t, root, "same.txt", "same")
		folderFixtureFile(t, root, "empty", "")
		folderFixtureFile(t, root, "nested/.config", "kept")
	}
	folderFixtureFile(t, left, "changed.txt", "AAAA")
	folderFixtureFile(t, right, "changed.txt", "BBBB")
	folderFixtureFile(t, left, "size.txt", "x")
	folderFixtureFile(t, right, "size.txt", "longer")
	folderFixtureFile(t, left, "left.txt", "left")
	folderFixtureFile(t, right, "right.txt", "right")
	result, err := New().CompareFolders(t.Context(), left, right, false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.IsSortedFunc(result.Rows, func(a, b FolderRow) int { return strings.Compare(a.Path, b.Path) }) {
		t.Fatal("rows are not sorted")
	}
	rows := folderRowsByPath(result.Rows)
	for path, want := range map[string]string{"same.txt": "same", "empty": "same", "nested/.config": "same", "changed.txt": "changed", "size.txt": "changed", "left.txt": "removed", "right.txt": "added"} {
		if row, ok := rows[path]; !ok || row.Status != want {
			t.Errorf("%s: got %+v, want %s", path, row, want)
		}
	}
	if len(rows) != 7 {
		t.Errorf("unexpected rows: %+v", result.Rows)
	}
	if rows["left.txt"].RightSize != -1 || rows["right.txt"].LeftSize != -1 {
		t.Fatal("missing side size must be -1")
	}
	if result.Skipped != 0 || result.BytesRead != 24 {
		t.Errorf("unexpected counters: %+v", result)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(encoded, []byte(`"bytesRead":`)) || !bytes.Contains(encoded, []byte(`"leftSize":`)) || bytes.Contains(encoded, []byte(left)) {
		t.Fatalf("bad public JSON: %s", encoded)
	}
}

func TestCompareFoldersCommonIgnoresPreserveOtherHiddenFiles(t *testing.T) {
	left, right := folderFixtureRoot(t), folderFixtureRoot(t)
	for _, name := range []string{".git/config", ".svn/entries", ".hg/store", "node_modules/pkg/index.js", ".DS_Store", "Thumbs.db", ".env", ".config/keep"} {
		folderFixtureFile(t, left, name, "data")
	}
	result, err := New().CompareFolders(t.Context(), left, right, true)
	if err != nil {
		t.Fatal(err)
	}
	rows := folderRowsByPath(result.Rows)
	if len(rows) != 2 || rows[".env"].Status != "removed" || rows[".config/keep"].Status != "removed" {
		t.Fatalf("hidden file/ignore mismatch: %+v", result.Rows)
	}
	if result.Skipped != 0 {
		t.Fatal("ignored entries must not count as returned skipped rows")
	}
	unfiltered, err := New().CompareFolders(t.Context(), left, right, false)
	if err != nil || len(unfiltered.Rows) != 8 {
		t.Fatalf("ignore=false: %+v, %v", unfiltered, err)
	}
}

func TestCompareFoldersSymlinksDoNotExposeTargetsOrInventAdditions(t *testing.T) {
	left, right, outside := folderFixtureRoot(t), folderFixtureRoot(t), folderFixtureRoot(t)
	folderFixtureFile(t, outside, "secret.txt", "not authorized")
	if err := os.Symlink(outside, filepath.Join(left, "linked")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	folderFixtureFile(t, right, "linked/visible.txt", "right")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(left, "file-link")); err != nil {
		t.Fatal(err)
	}
	result, err := New().CompareFolders(t.Context(), left, right, false)
	if err != nil {
		t.Fatal(err)
	}
	rows := folderRowsByPath(result.Rows)
	if rows["linked"].Status != "skipped" || rows["file-link"].Status != "skipped" || rows["linked/visible.txt"].Status != "skipped" {
		t.Fatalf("unsafe symlink classifications: %+v", result.Rows)
	}
	if _, ok := rows["linked/secret.txt"]; ok {
		t.Fatal("followed outside directory link")
	}
	if result.BytesRead != 0 {
		t.Fatal("link targets must not be read")
	}
	alias := filepath.Join(folderFixtureRoot(t), "alias")
	if err := os.Symlink(left, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := New().CompareFolders(t.Context(), alias, right, false); !errors.Is(err, errFolderInvalid) {
		t.Fatalf("symlink root: %v", err)
	}
	if _, err := New().CompareFolders(t.Context(), filepath.Join(alias, "linked"), right, false); !errors.Is(err, errFolderInvalid) {
		t.Fatalf("symlink ancestor: %v", err)
	}
}

func TestCompareFoldersTypeCollisionBlocksDescendants(t *testing.T) {
	left, right := folderFixtureRoot(t), folderFixtureRoot(t)
	folderFixtureFile(t, left, "collision", "file")
	folderFixtureFile(t, right, "collision/child.txt", "child")
	result, err := New().CompareFolders(t.Context(), left, right, false)
	if err != nil {
		t.Fatal(err)
	}
	rows := folderRowsByPath(result.Rows)
	if rows["collision"].Reason != "type_mismatch" || rows["collision/child.txt"].Status != "skipped" {
		t.Fatalf("collision: %+v", result.Rows)
	}
}

func TestCompareFoldersRootValidationAndEmptyResults(t *testing.T) {
	left, right := folderFixtureRoot(t), folderFixtureRoot(t)
	folderFixtureFile(t, left, "file", "x")
	for _, invalid := range []string{"", "relative/path", filepath.Join(left, "missing"), filepath.Join(left, "file"), "//server/share", `\\server\share`} {
		if _, err := New().CompareFolders(t.Context(), invalid, right, false); !errors.Is(err, errFolderInvalid) {
			t.Errorf("invalid root %q: %v", invalid, err)
		}
	}
	result, err := New().CompareFolders(t.Context(), right, right, false)
	if err != nil || result.Rows == nil || len(result.Rows) != 0 || result.Skipped != 0 || result.BytesRead != 0 {
		t.Fatalf("empty: %+v, %v", result, err)
	}
}

func TestCompareFoldersLimits(t *testing.T) {
	t.Run("entry-count", func(t *testing.T) {
		left, right := folderFixtureRoot(t), folderFixtureRoot(t)
		folderFixtureFile(t, left, "a", "a")
		folderFixtureFile(t, right, "a", "a")
		limits := folderTestLimits()
		limits.entries = 2
		if _, err := compareFolders(t.Context(), left, right, false, limits); err != nil {
			t.Fatal(err)
		}
		folderFixtureFile(t, left, "b", "b")
		result, err := compareFolders(t.Context(), left, right, false, limits)
		if !errors.Is(err, errFolderLimit) || len(result.Rows) != 0 {
			t.Fatalf("entry cap: %+v, %v", result, err)
		}
	})
	t.Run("depth", func(t *testing.T) {
		left, right := folderFixtureRoot(t), folderFixtureRoot(t)
		folderFixtureFile(t, left, "one/two/file", "x")
		limits := folderTestLimits()
		limits.depth = 1
		if _, err := compareFolders(t.Context(), left, right, false, limits); !errors.Is(err, errFolderLimit) {
			t.Fatalf("depth cap: %v", err)
		}
	})
	t.Run("file-size", func(t *testing.T) {
		left, right := folderFixtureRoot(t), folderFixtureRoot(t)
		folderFixtureFile(t, left, "large", "123")
		folderFixtureFile(t, right, "large", "123")
		limits := folderTestLimits()
		limits.fileBytes = 2
		result, err := compareFolders(t.Context(), left, right, false, limits)
		if err != nil || len(result.Rows) != 1 || result.Rows[0].Reason != "too_large" || result.Skipped != 1 || result.BytesRead != 0 {
			t.Fatalf("file cap: %+v, %v", result, err)
		}
	})
	t.Run("read-budget-exact-and-over", func(t *testing.T) {
		left, right := folderFixtureRoot(t), folderFixtureRoot(t)
		folderFixtureFile(t, left, "a", "1234")
		folderFixtureFile(t, right, "a", "1234")
		limits := folderTestLimits()
		limits.readBytes = 8
		result, err := compareFolders(t.Context(), left, right, false, limits)
		if err != nil || result.BytesRead != 8 || result.Rows[0].Status != "same" {
			t.Fatalf("exact cap: %+v, %v", result, err)
		}
		limits.readBytes = 7
		result, err = compareFolders(t.Context(), left, right, false, limits)
		if !errors.Is(err, errFolderLimit) || len(result.Rows) != 0 {
			t.Fatalf("read cap: %+v, %v", result, err)
		}
	})
}

type folderCancelContext struct {
	context.Context
	cancel context.CancelFunc
	calls  atomic.Int32
	after  int32
}

func (ctx *folderCancelContext) Err() error {
	if ctx.calls.Add(1) >= ctx.after {
		ctx.cancel()
	}
	return ctx.Context.Err()
}
func TestCompareFoldersCancellation(t *testing.T) {
	left, right := folderFixtureRoot(t), folderFixtureRoot(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := New().CompareFolders(ctx, left, right, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-cancel: %v", err)
	}
	// Deterministically trigger cancellation through the context checks while a
	// real multi-chunk file is being compared, without sleeps or timing races.
	content := strings.Repeat("x", 2<<20)
	folderFixtureFile(t, left, "large", content)
	folderFixtureFile(t, right, "large", content)
	inner, cancel := context.WithCancel(t.Context())
	defer cancel()
	checked := &folderCancelContext{Context: inner, cancel: cancel, after: 25}
	result, err := New().CompareFolders(checked, left, right, false)
	if !errors.Is(err, context.Canceled) || len(result.Rows) != 0 {
		t.Fatalf("mid-read cancellation: %+v, %v", result, err)
	}
}

func TestCompareFoldersChangedSnapshotIsNeverSame(t *testing.T) {
	left, right := folderFixtureRoot(t), folderFixtureRoot(t)
	folderFixtureFile(t, left, "a", "1234")
	folderFixtureFile(t, right, "a", "1234")
	l, err := openFolderTree(left)
	if err != nil {
		t.Fatal(err)
	}
	defer l.root.Close()
	r, err := openFolderTree(right)
	if err != nil {
		t.Fatal(err)
	}
	defer r.root.Close()
	budget := &folderBudget{limits: folderTestLimits()}
	if err := scanFolder(t.Context(), l, ".", 0, false, budget); err != nil {
		t.Fatal(err)
	}
	if err := scanFolder(t.Context(), r, ".", 0, false, budget); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(left, "a"), future, future); err != nil {
		t.Fatal(err)
	}
	status, reason, err := compareFolderFiles(t.Context(), l, r, "a", l.items["a"].info, r.items["a"].info, budget)
	if err != nil || status != "skipped" || reason != "changed_during_scan" {
		t.Fatalf("changed file: %s %s %v", status, reason, err)
	}
	folderFixtureFile(t, left, "new", "new")
	if err := os.Chtimes(left, future, future); err != nil {
		t.Fatal(err)
	}
	if err := validateFolderDirectories(t.Context(), l); err != nil {
		t.Fatal(err)
	}
	if !folderChangedAncestor(l, "a") {
		t.Fatal("directory mutation did not invalidate missing-path classifications")
	}
}

func TestCompareFoldersUnreadableSubtreeIsNotAdded(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("requires Unix permission enforcement for a non-root user")
	}
	left, right := folderFixtureRoot(t), folderFixtureRoot(t)
	folderFixtureFile(t, left, "private/a", "x")
	folderFixtureFile(t, right, "private/a", "x")
	private := filepath.Join(left, "private")
	if err := os.Chmod(private, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(private, 0o700) })
	result, err := New().CompareFolders(t.Context(), left, right, false)
	if err != nil {
		t.Fatal(err)
	}
	rows := folderRowsByPath(result.Rows)
	if rows["private"].Status != "skipped" || rows["private/a"].Status != "skipped" {
		t.Fatalf("permission subtree: %+v", result.Rows)
	}
}
