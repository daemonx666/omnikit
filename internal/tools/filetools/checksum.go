package filetools

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"os"
	"slices"

	"github.com/daemonx666/omnikit/internal/jobs"
)

// ChecksumAlgos are the supported algorithms, in display order.
var ChecksumAlgos = []string{"md5", "sha1", "sha256", "sha512", "crc32"}

type checksumOptions struct {
	Algos []string `json:"algos"`
}

func newHash(name string) hash.Hash {
	switch name {
	case "md5":
		return md5.New()
	case "sha1":
		return sha1.New()
	case "sha256":
		return sha256.New()
	case "sha512":
		return sha512.New()
	case "crc32":
		return crc32.NewIEEE()
	}
	return nil
}

// Checksum hashes r with every algorithm in one pass. total is used for progress (0 = unknown).
func Checksum(ctx context.Context, r io.Reader, algos []string, total int64, progress func(float64)) (map[string]string, error) {
	if len(algos) == 0 {
		algos = []string{"sha256"}
	}
	hashes := map[string]hash.Hash{}
	var writers []io.Writer
	for _, a := range algos {
		if !slices.Contains(ChecksumAlgos, a) {
			return nil, fmt.Errorf("unknown algorithm %q", a)
		}
		if _, dup := hashes[a]; dup {
			continue
		}
		h := newHash(a)
		hashes[a] = h
		writers = append(writers, h)
	}
	w := io.MultiWriter(writers...)
	buf := make([]byte, 1<<20)
	var done int64
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, err := r.Read(buf)
		if n > 0 {
			w.Write(buf[:n])
			done += int64(n)
			if progress != nil && total > 0 {
				progress(float64(done) / float64(total))
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	out := map[string]string{}
	for a, h := range hashes {
		out[a] = hex.EncodeToString(h.Sum(nil))
	}
	return out, nil
}

func checksumTool() jobs.Tool {
	return jobs.Tool{
		ID:   "file.checksum",
		Mode: jobs.Each,
		Run: func(ctx context.Context, t *jobs.Task) (jobs.Result, error) {
			var o checksumOptions
			if err := t.Decode(&o); err != nil {
				return jobs.Result{}, err
			}
			f, err := os.Open(t.Input)
			if err != nil {
				return jobs.Result{}, err
			}
			defer f.Close()
			fi, err := f.Stat()
			if err != nil {
				return jobs.Result{}, err
			}
			if fi.IsDir() {
				return jobs.Result{}, errors.New("is a folder")
			}
			sums, err := Checksum(ctx, f, o.Algos, fi.Size(), t.Progress)
			if err != nil {
				return jobs.Result{}, err
			}
			return jobs.Result{Data: sums}, nil
		},
	}
}
