package app

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeTestJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeTestAnimatedGIF(t *testing.T, w, h int) []byte {
	t.Helper()
	pal := color.Palette{color.Black, color.White}
	f1 := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	f2 := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	f2.SetColorIndex(0, 0, 1)
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{
		Image: []*image.Paletted{f1, f2},
		Delay: []int{10, 10},
	}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeWebPVP8X(w, h int, animated bool) []byte {
	// RIFF + size + WEBP + VP8X(10B) [+ ANIM(6B)]
	var chunks bytes.Buffer
	chunks.WriteString("VP8X")
	_ = binary.Write(&chunks, binary.LittleEndian, uint32(10))
	var flags uint32
	if animated {
		flags |= 0x02 // animation bit
	}
	var payload [10]byte
	binary.LittleEndian.PutUint32(payload[0:4], flags)
	wMinus1 := uint32(w - 1)
	hMinus1 := uint32(h - 1)
	payload[4] = byte(wMinus1)
	payload[5] = byte(wMinus1 >> 8)
	payload[6] = byte(wMinus1 >> 16)
	payload[7] = byte(hMinus1)
	payload[8] = byte(hMinus1 >> 8)
	payload[9] = byte(hMinus1 >> 16)
	chunks.Write(payload[:])
	if animated {
		chunks.WriteString("ANIM")
		_ = binary.Write(&chunks, binary.LittleEndian, uint32(6))
		chunks.Write([]byte{0, 0, 0, 0, 0, 0})
	}
	var out bytes.Buffer
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(4+chunks.Len()))
	out.WriteString("WEBP")
	out.Write(chunks.Bytes())
	return out.Bytes()
}

func makeWebPVP8L(w, h int) []byte {
	var chunks bytes.Buffer
	chunks.WriteString("VP8L")
	_ = binary.Write(&chunks, binary.LittleEndian, uint32(5))
	chunks.WriteByte(0x2f)
	bits := uint32(w-1) | (uint32(h-1) << 14)
	_ = binary.Write(&chunks, binary.LittleEndian, bits)
	chunks.WriteByte(0) // even pad
	var out bytes.Buffer
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(4+chunks.Len()))
	out.WriteString("WEBP")
	out.Write(chunks.Bytes())
	return out.Bytes()
}

func makeWebPVP8Lossy(w, h int) []byte {
	var chunks bytes.Buffer
	chunks.WriteString("VP8 ")
	_ = binary.Write(&chunks, binary.LittleEndian, uint32(10))
	var payload [10]byte
	payload[0] = 0x10 // keyframe (bit 0 = 0)
	payload[3] = 0x9d
	payload[4] = 0x01
	payload[5] = 0x2a
	binary.LittleEndian.PutUint16(payload[6:8], uint16(w))
	binary.LittleEndian.PutUint16(payload[8:10], uint16(h))
	chunks.Write(payload[:])
	var out bytes.Buffer
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(4+chunks.Len()))
	out.WriteString("WEBP")
	out.Write(chunks.Bytes())
	return out.Bytes()
}

func TestValidateImageBytes_ValidFormats(t *testing.T) {
	cases := []struct {
		name string
		ext  string
		data []byte
		mime string
	}{
		{"png", ".png", makeTestPNG(t, 16, 12), "image/png"},
		{"apng", ".apng", makeTestPNG(t, 16, 12), "image/png"},
		{"jpeg", ".jpg", makeTestJPEG(t, 20, 10), "image/jpeg"},
		{"animated-gif", ".gif", makeTestAnimatedGIF(t, 8, 8), "image/gif"},
		{"webp-vp8x-anim", ".webp", makeWebPVP8X(320, 240, true), "image/webp"},
		{"webp-vp8l", ".webp", makeWebPVP8L(128, 64), "image/webp"},
		{"webp-vp8", ".webp", makeWebPVP8Lossy(64, 48), "image/webp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateImageBytes(tc.ext, tc.data)
			if err != nil {
				t.Fatalf("expected valid %s, got err=%v", tc.name, err)
			}
			if got != tc.mime {
				t.Fatalf("mime=%q want %q", got, tc.mime)
			}
		})
	}
}

func TestValidateImageBytes_RejectCorruptAndPixelBomb(t *testing.T) {
	// 1. 截断 PNG 头（仅有 8B magic 无 IHDR）→ ErrImageCorrupt
	if _, err := ValidateImageBytes(".png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x00")); !errors.Is(err, ErrImageCorrupt) {
		t.Fatalf("truncated png want ErrImageCorrupt, got %v", err)
	}
	// 2. 畸形 GIF 像素炸弹（声明 9000x9000）→ ErrImageTooLargeDim
	gifBomb := make([]byte, 13)
	copy(gifBomb[0:6], "GIF89a")
	binary.LittleEndian.PutUint16(gifBomb[6:8], 9000)
	binary.LittleEndian.PutUint16(gifBomb[8:10], 9000)
	if _, err := ValidateImageBytes(".gif", gifBomb); !errors.Is(err, ErrImageTooLargeDim) {
		t.Fatalf("gif pixel bomb want ErrImageTooLargeDim, got %v", err)
	}
	// 3. WebP VP8X 单边超 8192 → ErrImageTooLargeDim
	if _, err := ValidateImageBytes(".webp", makeWebPVP8X(10000, 100, true)); !errors.Is(err, ErrImageTooLargeDim) {
		t.Fatalf("webp oversized dim want ErrImageTooLargeDim, got %v", err)
	}
	// 4. WebP VP8X 单边合规（7000x7000）但总像素 49M > 40M → ErrImageTooLargeDim
	if _, err := ValidateImageBytes(".webp", makeWebPVP8X(7000, 7000, false)); !errors.Is(err, ErrImageTooLargeDim) {
		t.Fatalf("webp oversized pixels want ErrImageTooLargeDim, got %v", err)
	}
	// 5. 脚本伪装 .gif → ErrFileTypeRejected
	if _, err := ValidateImageBytes(".gif", []byte("<script>alert(1)</script>")); !errors.Is(err, ErrFileTypeRejected) {
		t.Fatalf("fake gif want ErrFileTypeRejected, got %v", err)
	}
	// 6. ErrorCodeFor 映射
	if ErrorCodeFor(ErrImageTooLargeDim) != "IMAGE_TOO_LARGE_DIM" {
		t.Fatalf("ErrorCodeFor(ErrImageTooLargeDim)=%q", ErrorCodeFor(ErrImageTooLargeDim))
	}
	if ErrorCodeFor(ErrImageCorrupt) != "IMAGE_CORRUPT" {
		t.Fatalf("ErrorCodeFor(ErrImageCorrupt)=%q", ErrorCodeFor(ErrImageCorrupt))
	}
}
