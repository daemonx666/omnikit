package capturetools

// bgraToRGBA converts GDI's BGRX pixels to opaque RGBA (dst and src have the same length).
func bgraToRGBA(dst, src []byte) {
	for i := 0; i+3 < len(src) && i+3 < len(dst); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], 0xFF
	}
}
