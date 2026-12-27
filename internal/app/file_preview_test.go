package app

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func encodeUTF16(s string, order binary.ByteOrder, bom bool) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 0, len(u)*2+2)
	if bom {
		var b [2]byte
		order.PutUint16(b[:], 0xFEFF)
		out = append(out, b[:]...)
	}
	for _, v := range u {
		var b [2]byte
		order.PutUint16(b[:], v)
		out = append(out, b[:]...)
	}
	return out
}

func TestDecodeTextPreviewUTF16LEWithAndWithoutBOM(t *testing.T) {
	src := "<WRITER_METADATA name=\"测试\">\r\n  <ITEM id=\"1\"/>\r\n</WRITER_METADATA>"
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"BOM", encodeUTF16(src, binary.LittleEndian, true)},
		{"no-BOM", encodeUTF16(src, binary.LittleEndian, false)},
		{"BE-BOM", encodeUTF16(src, binary.BigEndian, true)},
		{"BE-no-BOM", encodeUTF16(src, binary.BigEndian, false)},
	} {
		got, truncated, err := decodeTextPreviewPrefix(tc.data, 256<<10)
		if err != nil || truncated {
			t.Fatalf("%s: got (%q, %v, %v)", tc.name, got, truncated, err)
		}
		if got != src || strings.ContainsRune(got, 0) {
			t.Fatalf("%s: decoded %q, want %q without NUL", tc.name, got, src)
		}
	}
}

func TestDecodeTextPreviewUTF16TruncationAlignsCodeUnits(t *testing.T) {
	src := strings.Repeat("中文abc<tag>\r\n", 100)
	raw := encodeUTF16(src, binary.LittleEndian, false)
	// Odd byte limit must not produce an unpaired code unit or invalid UTF-8.
	got, truncated, err := decodeTextPreviewPrefix(raw, 251)
	if err != nil || !truncated {
		t.Fatalf("got err=%v truncated=%v", err, truncated)
	}
	if !utf8.ValidString(got) || strings.ContainsRune(got, 0) || strings.ContainsRune(got, utf8.RuneError) {
		t.Fatalf("truncated UTF-16 preview has broken runes or NUL: %q", got[len(got)-20:])
	}
	if !strings.HasPrefix(src, got) {
		t.Fatalf("decoded prefix %q is not a prefix of source", got)
	}
}

func TestDecodeTextPreviewUTF8BoundaryAndNULStripped(t *testing.T) {
	full := append([]byte("aaaaaaaaaa"), []byte("中文")...)
	full = append(full, 0, 'b')
	got, truncated, err := decodeTextPreviewPrefix(full, 14)
	if err != nil || !truncated {
		t.Fatalf("got (%q, %v, %v)", got, truncated, err)
	}
	if !utf8.ValidString(got) || got != "aaaaaaaaaa中" {
		t.Fatalf("got %q, want aaaaaaaaaa中", got)
	}

	utf8BOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte("hello")...)
	got, _, err = decodeTextPreviewPrefix(utf8BOM, 256)
	if err != nil || got != "hello" {
		t.Fatalf("BOM UTF-8 got (%q, %v)", got, err)
	}
}

func TestDecodeTextPreviewRejectsNonUTF8Body(t *testing.T) {
	// 随机二进制（含大量非法 GBK 尾字节与 U+FFFD 触发序列）应被拒绝。
	_, _, err := decodeTextPreviewPrefix([]byte{0xff, 0x81, 0x20, 0xfe, 0x30, 0x20, 0x81, 0x30, 0xff, 0xff, 0x81, 0x7f}, 256)
	if err == nil {
		t.Fatal("expected invalid GBK/binary sequence to be rejected")
	}
}

func TestDecodeTextPreviewGBKAndGB18030(t *testing.T) {
	src := "中文日志：备份完成，错误码 0，欧元 € 符号\r\n第二行 plain ASCII\r\n"
	gbkBytes, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("中文日志：备份完成，错误码 0，欧元 € 符号\r\n第二行 plain ASCII\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	// 纯 ASCII GBK 与 UTF-8 字节相同，走 UTF-8 分支也应原样返回。
	asciiGot, _, err := decodeTextPreviewPrefix([]byte("hello world\r\nline 2"), 256)
	if err != nil || asciiGot != "hello world\r\nline 2" {
		t.Fatalf("ascii got (%q, %v)", asciiGot, err)
	}

	got, truncated, err := decodeTextPreviewPrefix(gbkBytes, 256<<10)
	if err != nil || truncated || got != src {
		t.Fatalf("GBK full: got (%q, %v, %v), want %q", got, truncated, err, src)
	}

	// 遍历所有字节截断位置：截断半个汉字也不报错，且不产生半个 UTF-8 字符。
	for cut := 1; cut < len(gbkBytes); cut++ {
		part, tr, err := decodeTextPreviewPrefix(gbkBytes, cut)
		if err != nil || !tr {
			t.Fatalf("GBK cut at %d: err=%v tr=%v", cut, err, tr)
		}
		if !strings.HasPrefix(src, part) || !utf8.ValidString(part) {
			t.Fatalf("GBK cut at %d produced %q not a clean UTF-8 prefix of %q", cut, part, src)
		}
	}

	// GB18030 四字节生僻字编码同样可解码。
	rare := "GB18030 生僻字：𠀀𪚥 完毕"
	rareBytes, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(rare))
	if err != nil {
		t.Fatal(err)
	}
	gotRare, _, err := decodeTextPreviewPrefix(rareBytes, 256)
	if err != nil || gotRare != rare {
		t.Fatalf("GB18030 rare chars: got (%q, %v), want %q", gotRare, err, rare)
	}
}
