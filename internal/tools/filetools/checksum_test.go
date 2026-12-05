package filetools

import (
	"context"
	"strings"
	"testing"
)

func TestChecksumKnownVectors(t *testing.T) {
	got, err := Checksum(context.Background(), strings.NewReader("abc"), ChecksumAlgos, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"md5":    "900150983cd24fb0d6963f7d28e17f72",
		"sha1":   "a9993e364706816aba3e25717850c26c9cd0d89d",
		"sha256": "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		"crc32":  "352441c2",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %s want %s", k, got[k], v)
		}
	}
	if len(got["sha512"]) != 128 {
		t.Errorf("sha512 length %d", len(got["sha512"]))
	}
}

func TestChecksumRejectsUnknownAndCancels(t *testing.T) {
	if _, err := Checksum(context.Background(), strings.NewReader("x"), []string{"rot13"}, 1, nil); err == nil {
		t.Fatal("want error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Checksum(ctx, strings.NewReader("x"), nil, 1, nil); err == nil {
		t.Fatal("want cancel error")
	}
}
