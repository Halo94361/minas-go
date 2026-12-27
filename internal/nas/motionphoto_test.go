package nas

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func makeMP4Box(typ string, payloadLen int) []byte {
	sz := 8 + payloadLen
	b := make([]byte, sz)
	binary.BigEndian.PutUint32(b[:4], uint32(sz))
	copy(b[4:8], typ)
	for i := 8; i < sz; i++ {
		b[i] = byte(i % 251)
	}
	return b
}

func makeSyntheticMotionJPEG(trailingGarbage []byte) []byte {
	ftyp := make([]byte, 24)
	binary.BigEndian.PutUint32(ftyp[:4], 24)
	copy(ftyp[4:8], "ftyp")
	copy(ftyp[8:12], "mp42")
	copy(ftyp[12:16], []byte{0, 0, 0, 0})
	copy(ftyp[16:20], "mp42")
	copy(ftyp[20:24], "hvc1")

	out := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 16, 'J', 'F', 'I', 'F'}
	out = append(out, make([]byte, 4096)...)
	out = append(out, 0xFF, 0xD9)
	out = append(out, ftyp...)
	out = append(out, makeMP4Box("mdat", 1024)...)
	out = append(out, makeMP4Box("moov", 512)...)
	out = append(out, trailingGarbage...)
	return out
}

func TestExtractEmbeddedVideoSlicesExactBoxes(t *testing.T) {
	full := makeSyntheticMotionJPEG([]byte{0x00, 0x00, 0x00, 0x02, 0xFF, 0x01})
	v := ExtractEmbeddedVideo(full)
	if v == nil {
		t.Fatal("expected embedded video")
	}
	mdatLen := len(makeMP4Box("mdat", 1024))
	expectedLen := 24 + mdatLen + len(makeMP4Box("moov", 512))
	if string(v[4:8]) != "ftyp" || string(v[24+mdatLen+4:24+mdatLen+8]) != "moov" {
		t.Fatalf("video bounds wrong: first box %q", v[4:8])
	}
	if len(v) != expectedLen {
		t.Fatalf("video len = %d, want %d", len(v), expectedLen)
	}
	if bytes.Contains(v, []byte("JPEG")) {
		t.Fatal("JPEG bytes leaked into video slice")
	}
}

func TestExtractEmbeddedVideoRejectsPlainJPEG(t *testing.T) {
	if v := ExtractEmbeddedVideo([]byte{0xFF, 0xD8, 0xFF, 0xD9}); v != nil {
		t.Fatalf("plain jpeg must not yield video: %d", len(v))
	}
	// 仅有 ftyp 字样但大小不合法时不识别
	fake := []byte{0, 0, 0, 2, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 0, 0, 0, 0, 0, 0, 0, 0}
	if v := ExtractEmbeddedVideo(fake); v != nil {
		t.Fatal("invalid box size must be rejected")
	}
}
