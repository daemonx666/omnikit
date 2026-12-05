package imagetools

import (
	"bytes"
	"encoding/binary"
)

type icoEntry struct {
	w, h int
	png  []byte
}

// buildICO assembles an ICO file whose images are PNG-encoded (Vista and later).
func buildICO(entries []icoEntry) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, [3]uint16{0, 1, uint16(len(entries))})
	offset := 6 + 16*len(entries)
	for _, e := range entries {
		dim := func(v int) byte {
			if v >= 256 {
				return 0
			}
			return byte(v)
		}
		buf.Write([]byte{dim(e.w), dim(e.h), 0, 0})
		binary.Write(&buf, binary.LittleEndian, [2]uint16{1, 32})
		binary.Write(&buf, binary.LittleEndian, [2]uint32{uint32(len(e.png)), uint32(offset)})
		offset += len(e.png)
	}
	for _, e := range entries {
		buf.Write(e.png)
	}
	return buf.Bytes()
}
