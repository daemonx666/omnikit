package filesvc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// Folder comparison is deliberately bounded; BytesRead counts actual bytes from both sides.
const (
	FolderMaxEntries         = 20000
	FolderMaxDepth           = 32
	FolderMaxFileBytes int64 = 64 << 20
	FolderMaxReadBytes int64 = 256 << 20
)

// FolderRow describes a regular file, or an entry whose subtree could not be inspected.
// Directories are traversal containers, not file rows. Missing or unknown sizes are -1.
type FolderRow struct {
	Path      string `json:"path"`
	Status    string `json:"status"`
	LeftSize  int64  `json:"leftSize"`
	RightSize int64  `json:"rightSize"`
	Reason    string `json:"reason,omitempty"`
}

type FolderComparison struct {
	Rows      []FolderRow `json:"rows"`
	Skipped   int         `json:"skipped"`
	BytesRead int64       `json:"bytesRead"`
}

var (
	errFolderInvalid = errors.New("FOLDER_INVALID")
	errFolderLimit   = errors.New("FOLDER_LIMIT")
)

type folderLimits struct {
	entries, depth       int
	fileBytes, readBytes int64
}
type folderBudget struct {
	limits  folderLimits
	entries int
	read    int64
}
type folderItem struct {
	info   fs.FileInfo
	reason string
}
type folderTree struct {
	root     *os.Root
	absolute string
	items    map[string]folderItem
	blocked  map[string]string
}

// CompareFolders reads only local directory trees. Context is supplied by Wails and
// cancellation closes active read handles. No result is returned on a global limit
// or cancellation, so callers cannot mistake a partial scan for additions/removals.
func (s *Service) CompareFolders(ctx context.Context, left, right string, ignoreCommon bool) (FolderComparison, error) {
	return compareFolders(ctx, left, right, ignoreCommon, folderLimits{FolderMaxEntries, FolderMaxDepth, FolderMaxFileBytes, FolderMaxReadBytes})
}

func compareFolders(ctx context.Context, left, right string, ignoreCommon bool, limits folderLimits) (FolderComparison, error) {
	if err := ctx.Err(); err != nil {
		return FolderComparison{}, err
	}
	l, err := openFolderTree(left)
	if err != nil {
		return FolderComparison{}, errFolderInvalid
	}
	defer l.root.Close()
	r, err := openFolderTree(right)
	if err != nil {
		return FolderComparison{}, errFolderInvalid
	}
	defer r.root.Close()
	budget := &folderBudget{limits: limits}
	if err := scanFolder(ctx, l, ".", 0, ignoreCommon, budget); err != nil {
		return FolderComparison{}, err
	}
	if err := scanFolder(ctx, r, ".", 0, ignoreCommon, budget); err != nil {
		return FolderComparison{}, err
	}
	keys := make(map[string]bool, len(l.items)+len(r.items))
	for path := range l.items {
		if path != "." {
			keys[path] = true
		}
	}
	for path := range r.items {
		if path != "." {
			keys[path] = true
		}
	}
	ordered := slices.Sorted(maps.Keys(keys))
	// A file/directory collision makes descendants incomparable, never one-sided additions.
	for _, path := range ordered {
		li, lok := l.items[path]
		ri, rok := r.items[path]
		if lok && rok && li.info != nil && ri.info != nil && li.info.IsDir() != ri.info.IsDir() && li.reason == "" && ri.reason == "" {
			l.blocked[path] = "type_mismatch"
			r.blocked[path] = "type_mismatch"
		}
	}
	out := FolderComparison{Rows: make([]FolderRow, 0, len(ordered))}
	for _, path := range ordered {
		if err := ctx.Err(); err != nil {
			return FolderComparison{}, err
		}
		li, lok := l.items[path]
		ri, rok := r.items[path]
		// Ordinary directory entries are represented by their children only.
		if (lok && folderDirectory(li.info) && li.reason == "") && (!rok || folderDirectory(ri.info) && ri.reason == "") {
			continue
		}
		if !lok && rok && folderDirectory(ri.info) && ri.reason == "" {
			continue
		}
		row := FolderRow{Path: filepath.ToSlash(path), LeftSize: folderSize(li.info), RightSize: folderSize(ri.info)}
		switch {
		case li.reason != "":
			row.Status, row.Reason = "skipped", li.reason
		case ri.reason != "":
			row.Status, row.Reason = "skipped", ri.reason
		case folderBlocked(l, path) != "" || folderBlocked(r, path) != "":
			row.Status, row.Reason = "skipped", "counterpart_unreadable"
			if l.blocked[path] == "type_mismatch" || r.blocked[path] == "type_mismatch" {
				row.Reason = "type_mismatch"
			}
		case !lok:
			row.Status, row.Reason = folderOneSided(r, l, path, ri, "added")
		case !rok:
			row.Status, row.Reason = folderOneSided(l, r, path, li, "removed")
		default:
			status, reason, err := compareFolderFiles(ctx, l, r, path, li.info, ri.info, budget)
			if err != nil {
				return FolderComparison{}, err
			}
			row.Status, row.Reason = status, reason
		}
		out.Rows = append(out.Rows, row)
	}
	// Recheck every traversed directory after all reads: a concurrent create/remove
	// invalidates classifications beneath it, including previously missing paths.
	for _, tree := range []*folderTree{l, r} {
		if err := validateFolderDirectories(ctx, tree); err != nil {
			return FolderComparison{}, err
		}
	}
	for i := range out.Rows {
		row := &out.Rows[i]
		if folderChangedAncestor(l, row.Path) || folderChangedAncestor(r, row.Path) {
			row.Status, row.Reason = "skipped", "changed_during_scan"
		}
	}
	// Even an otherwise empty tree must expose an incomplete directory scan.
	rowPaths := make(map[string]bool, len(out.Rows))
	for _, row := range out.Rows {
		rowPaths[row.Path] = true
	}
	for _, tree := range []*folderTree{l, r} {
		for path, reason := range tree.blocked {
			if reason != "changed_during_scan" && reason != "unreadable" && reason != "permission" {
				continue
			}
			if rowPaths[filepath.ToSlash(path)] {
				continue
			}
			rowPaths[filepath.ToSlash(path)] = true
			out.Rows = append(out.Rows, FolderRow{Path: filepath.ToSlash(path), Status: "skipped", LeftSize: folderSize(l.items[path].info), RightSize: folderSize(r.items[path].info), Reason: reason})
		}
	}
	slices.SortFunc(out.Rows, func(a, b FolderRow) int { return strings.Compare(a.Path, b.Path) })
	for _, row := range out.Rows {
		if row.Status == "skipped" {
			out.Skipped++
		}
	}
	out.BytesRead = budget.read
	if err := ctx.Err(); err != nil {
		return FolderComparison{}, err
	}
	return out, nil
}

func folderDirectory(info fs.FileInfo) bool {
	return info != nil && info.IsDir() && info.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0
}
func folderSize(info fs.FileInfo) int64 {
	if info == nil {
		return -1
	}
	if info.IsDir() {
		return -1
	}
	return info.Size()
}
func folderSnapshot(a, b fs.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Mode() == b.Mode() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// Reject links in the whole user-supplied path, UNC/device namespaces, and
// non-directories. A real absolute path is required (including on macOS /var).
func folderRootInfo(name string) (string, fs.FileInfo, error) {
	if name == "" || strings.IndexByte(name, 0) >= 0 || !filepath.IsAbs(name) || strings.HasPrefix(name, `\\`) || strings.HasPrefix(name, "//") {
		return "", nil, errFolderInvalid
	}
	for component := range strings.SplitSeq(filepath.ToSlash(name), "/") {
		if component == ".." {
			return "", nil, errFolderInvalid
		}
	}
	clean := filepath.Clean(name)
	anchor := filepath.VolumeName(clean) + string(filepath.Separator)
	rel, err := filepath.Rel(anchor, clean)
	if err != nil {
		return "", nil, errFolderInvalid
	}
	cursor := anchor
	info, err := os.Lstat(cursor)
	if err != nil || !folderDirectory(info) {
		return "", nil, errFolderInvalid
	}
	if rel != "." {
		for component := range strings.SplitSeq(rel, string(filepath.Separator)) {
			cursor = filepath.Join(cursor, component)
			info, err = os.Lstat(cursor)
			if err != nil || !folderDirectory(info) {
				return "", nil, errFolderInvalid
			}
		}
	}
	return clean, info, nil
}
func openFolderTree(name string) (*folderTree, error) {
	clean, info, err := folderRootInfo(name)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(clean)
	if err != nil {
		return nil, errFolderInvalid
	}
	opened, statErr := root.Stat(".")
	_, after, afterErr := folderRootInfo(clean)
	if statErr != nil || afterErr != nil || !folderSnapshot(info, opened) || !folderSnapshot(info, after) {
		root.Close()
		return nil, errFolderInvalid
	}
	return &folderTree{root: root, absolute: clean, items: map[string]folderItem{".": {info: opened}}, blocked: make(map[string]string)}, nil
}
func folderIgnored(name string) bool {
	switch strings.ToLower(name) {
	case ".git", ".svn", ".hg", "node_modules", ".ds_store", "thumbs.db":
		return true
	}
	return false
}
func folderReason(err error) string {
	if errors.Is(err, fs.ErrPermission) {
		return "permission"
	}
	return "unreadable"
}
func folderBlocked(tree *folderTree, path string) string {
	for {
		if reason := tree.blocked[path]; reason != "" {
			return reason
		}
		if path == "." {
			return ""
		}
		path = filepath.Dir(path)
	}
}
func folderChangedAncestor(tree *folderTree, path string) bool {
	path = filepath.FromSlash(path)
	for {
		if tree.blocked[path] == "changed_during_scan" {
			return true
		}
		if path == "." {
			return false
		}
		path = filepath.Dir(path)
	}
}
func markFolderSkipped(tree *folderTree, path string, info fs.FileInfo, reason string) {
	tree.items[path] = folderItem{info: info, reason: reason}
	tree.blocked[path] = reason
}

func scanFolder(ctx context.Context, tree *folderTree, path string, depth int, ignoreCommon bool, budget *folderBudget) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if depth > budget.limits.depth {
		return errFolderLimit
	}
	expected := tree.items[path].info
	if !folderPathStable(tree, path, expected) {
		markFolderSkipped(tree, path, expected, "changed_during_scan")
		return nil
	}
	dir, err := tree.root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		if path == "." {
			return errFolderInvalid
		}
		markFolderSkipped(tree, path, expected, folderReason(err))
		return nil
	}
	defer dir.Close()
	opened, err := dir.Stat()
	if err != nil || !folderDirectory(opened) || !folderSnapshot(expected, opened) || !folderPathStable(tree, path, expected) {
		markFolderSkipped(tree, path, expected, "changed_during_scan")
		return nil
	}
	stop := context.AfterFunc(ctx, func() { _ = dir.Close() })
	defer stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, readErr := dir.ReadDir(128)
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			budget.entries++
			if budget.entries > budget.limits.entries {
				return errFolderLimit
			}
			if ignoreCommon && folderIgnored(entry.Name()) {
				continue
			}
			if depth+1 > budget.limits.depth {
				return errFolderLimit
			}
			child := filepath.Join(path, entry.Name())
			info, err := tree.root.Lstat(child)
			if err != nil {
				markFolderSkipped(tree, child, nil, folderReason(err))
				continue
			}
			switch {
			case info.Mode()&os.ModeSymlink != 0:
				markFolderSkipped(tree, child, info, "symlink")
			case folderDirectory(info):
				tree.items[child] = folderItem{info: info}
				if err := scanFolder(ctx, tree, child, depth+1, ignoreCommon, budget); err != nil {
					return err
				}
			case !info.Mode().IsRegular():
				markFolderSkipped(tree, child, info, "special")
			case info.Size() > budget.limits.fileBytes:
				markFolderSkipped(tree, child, info, "too_large")
			default:
				tree.items[child] = folderItem{info: info}
			}
		}
		if readErr != nil {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !errors.Is(readErr, io.EOF) {
				if path == "." {
					return errFolderInvalid
				}
				markFolderSkipped(tree, path, expected, folderReason(readErr))
			}
			break
		}
	}
	current, err := dir.Stat()
	if err != nil || !folderSnapshot(expected, current) {
		markFolderSkipped(tree, path, expected, "changed_during_scan")
	}
	return nil
}

// Validate every component before exposing bytes; os.Root additionally prevents
// a concurrently replaced path from escaping the selected directory boundary.
func folderPathStable(tree *folderTree, path string, expected fs.FileInfo) bool {
	current, err := tree.root.Lstat(path)
	if err != nil || !folderSnapshot(expected, current) || current.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return false
	}
	for parent := filepath.Dir(path); parent != "."; parent = filepath.Dir(parent) {
		current, err := tree.root.Lstat(parent)
		if err != nil || !folderDirectory(current) || !folderSnapshot(tree.items[parent].info, current) {
			return false
		}
	}
	return true
}
func folderOneSided(present, absent *folderTree, path string, item folderItem, status string) (string, string) {
	if !folderPathStable(present, path, item.info) {
		return "skipped", "changed_during_scan"
	}
	file, err := present.root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "skipped", folderReason(err)
	}
	opened, statErr := file.Stat()
	_ = file.Close()
	if statErr != nil || !opened.Mode().IsRegular() || !folderSnapshot(item.info, opened) || !folderPathStable(present, path, item.info) {
		return "skipped", "changed_during_scan"
	}
	_, err = absent.root.Lstat(path)
	if err == nil {
		return "skipped", "changed_during_scan"
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "skipped", "counterpart_unreadable"
	}
	return status, ""
}
func validateFolderDirectories(ctx context.Context, tree *folderTree) error {
	_, current, err := folderRootInfo(tree.absolute)
	if err != nil || !folderSnapshot(tree.items["."].info, current) {
		tree.blocked["."] = "changed_during_scan"
	}
	for path, item := range tree.items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !folderDirectory(item.info) || item.reason != "" {
			continue
		}
		current, err := tree.root.Lstat(path)
		if err != nil || !folderSnapshot(item.info, current) {
			tree.blocked[path] = "changed_during_scan"
		}
	}
	return nil
}

func compareFolderFiles(ctx context.Context, left, right *folderTree, path string, li, ri fs.FileInfo, budget *folderBudget) (string, string, error) {
	if !folderPathStable(left, path, li) || !folderPathStable(right, path, ri) {
		return "skipped", "changed_during_scan", nil
	}
	if li.Size() != ri.Size() {
		return "changed", "", nil
	}
	if li.Size() > (budget.limits.readBytes-budget.read)/2 {
		return "", "", errFolderLimit
	}
	lf, err := left.root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "skipped", folderReason(err), nil
	}
	defer lf.Close()
	rf, err := right.root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "skipped", folderReason(err), nil
	}
	defer rf.Close()
	stop := context.AfterFunc(ctx, func() { _ = lf.Close(); _ = rf.Close() })
	defer stop()
	stable := func() bool {
		a, ae := lf.Stat()
		b, be := rf.Stat()
		return ae == nil && be == nil && a.Mode().IsRegular() && b.Mode().IsRegular() && folderSnapshot(li, a) && folderSnapshot(ri, b) && folderPathStable(left, path, li) && folderPathStable(right, path, ri)
	}
	if !stable() {
		return "skipped", "changed_during_scan", nil
	}
	a, b := make([]byte, 64<<10), make([]byte, 64<<10)
	different := false
	for remaining := li.Size(); remaining > 0; {
		if err := ctx.Err(); err != nil {
			return "", "", err
		}
		size := int(min(remaining, int64(len(a))))
		an, ae := io.ReadFull(lf, a[:size])
		bn, be := io.ReadFull(rf, b[:size])
		budget.read += int64(an + bn)
		if err := ctx.Err(); err != nil {
			return "", "", err
		}
		if ae != nil || be != nil {
			if !stable() || errors.Is(ae, io.EOF) || errors.Is(ae, io.ErrUnexpectedEOF) || errors.Is(be, io.EOF) || errors.Is(be, io.ErrUnexpectedEOF) {
				return "skipped", "changed_during_scan", nil
			}
			return "skipped", "unreadable", nil
		}
		if !bytes.Equal(a[:an], b[:bn]) {
			different = true
			break
		}
		remaining -= int64(size)
	}
	if !different {
		// An EOF probe also rejects pseudo-files whose reported zero size hides data.
		for _, file := range []*os.File{lf, rf} {
			if err := ctx.Err(); err != nil {
				return "", "", err
			}
			if budget.read >= budget.limits.readBytes {
				// Known nonempty regular files were read exactly to their snapshotted size;
				// post-read metadata checks still detect growth without exceeding the cap.
				if li.Size() == 0 {
					return "", "", errFolderLimit
				}
				break
			}
			n, err := file.Read(a[:1])
			budget.read += int64(n)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", "", ctxErr
			}
			if n > 0 {
				return "skipped", "changed_during_scan", nil
			}
			if err != nil && !errors.Is(err, io.EOF) {
				return "skipped", "unreadable", nil
			}
		}
	}
	if !stable() {
		return "skipped", "changed_during_scan", nil
	}
	if different {
		return "changed", "", nil
	}
	return "same", "", nil
}
