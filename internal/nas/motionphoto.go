package nas

import (
	"encoding/binary"
	"strings"
)

// ExtractEmbeddedVideo 从动态照片 JPEG 中提取内嵌 MP4 的字节区间。
// 通过 ftyp 盒子大小与品牌字段定位起点，再按 MP4 盒子边界裁剪尾部，未找到时返回 nil。
func ExtractEmbeddedVideo(data []byte) []byte {
	start := embeddedVideoStart(data)
	if start < 0 || start+16 > len(data) {
		return nil
	}
	end := embeddedVideoEnd(data, start)
	if end-start < 16 {
		return nil
	}
	return data[start:end]
}

func embeddedVideoStart(data []byte) int {
	if len(data) < 32 {
		return -1
	}
	for i := 4; i+8 <= len(data); i++ {
		if data[i] != 'f' || data[i+1] != 't' || data[i+2] != 'y' || data[i+3] != 'p' {
			continue
		}
		boxSize := binary.BigEndian.Uint32(data[i-4 : i])
		if boxSize < 16 || boxSize > 256 || uint64(i-4)+uint64(boxSize) > uint64(len(data)) {
			continue
		}
		if isMotionPhotoBrand(data[i+4 : i+8]) {
			return i - 4
		}
	}
	return -1
}

func isMotionPhotoBrand(brand []byte) bool {
	if len(brand) != 4 {
		return false
	}
	s := string(brand)
	switch {
	case strings.HasPrefix(s, "mp4"), strings.HasPrefix(s, "iso"), strings.HasPrefix(s, "3gp"), strings.HasPrefix(s, "mmp4"), strings.HasPrefix(s, "avc1"):
		return true
	case s == "qt  " || s == "M4V ":
		return true
	}
	return false
}

func embeddedVideoEnd(data []byte, start int) int {
	end := len(data)
	sawMediaBox := false
	t := start
	for t+8 <= len(data) {
		headerSize := uint64(8)
		boxSize := uint64(binary.BigEndian.Uint32(data[t : t+4]))
		if boxSize == 1 {
			if uint64(t+16) > uint64(len(data)) {
				if sawMediaBox {
					end = t
				}
				break
			}
			boxSize = binary.BigEndian.Uint64(data[t+8 : t+16])
			headerSize = 16
		}
		if !isMP4BoxType(data[t+4:t+8]) || boxSize < headerSize || uint64(t)+boxSize > uint64(len(data)) {
			if sawMediaBox {
				end = t
			}
			break
		}
		typ := string(data[t+4 : t+8])
		if typ == "mdat" || typ == "moov" {
			sawMediaBox = true
		}
		t += int(boxSize)
	}
	if sawMediaBox && t < end {
		end = t
	}
	return end
}

func isMP4BoxType(b []byte) bool {
	if len(b) != 4 {
		return false
	}
	for _, c := range b {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c != ' ' {
			return false
		}
	}
	return true
}
