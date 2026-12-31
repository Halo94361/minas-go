package app

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"minas-go/internal/nas"
)

const maxSubtitleFileBytes int64 = 16 << 20

const (
	// SubtitleSourceDir 表示视频所在目录扫描到的外挂字幕。
	SubtitleSourceDir = "dir"
	// SubtitleSourceDevice 表示通过设备 subtitle_get_list 已登记的字幕。
	SubtitleSourceDevice = "device"
)

// SubtitleTrack 是可加载到本机播放器的一条字幕轨（路径指向设备文件，经 WebDAV 读取正文）。
type SubtitleTrack struct {
	Path      string
	Name      string
	Source    string
	Score     int
	AutoMatch bool
}

// OnlineSubtitleResult 是一条在线字幕候选，Index 对应本次搜索返回列表的原始下标。
type OnlineSubtitleResult struct {
	Name  string
	Index int
}

// AddOnlineSubtitleRequest 提交在线字幕添加；Keyword 必须与产生 Index 的那次搜索关键词一致。
type AddOnlineSubtitleRequest struct {
	VideoPath    string
	Keyword      string
	Index        int
	ExpectedName string
}

// OnlineSubtitleAddResult 返回添加后的完整字幕轨列表与应自动选中的字幕路径。
type OnlineSubtitleAddResult struct {
	Tracks       []SubtitleTrack
	SelectedPath string
}

// VideoSubtitleTracks 汇总视频所在目录的外挂字幕与设备已登记的外部字幕，去重并按匹配度排序。
func (s *Services) VideoSubtitleTracks(ctx context.Context, videoPath string) ([]SubtitleTrack, error) {
	videoPath = strings.TrimSpace(videoPath)
	if videoPath == "" {
		return nil, wrapAppError(fmt.Errorf("视频路径为空"), "SUB_LIST", "视频路径无效")
	}
	dir := path.Dir(videoPath)
	var local []FileEntry
	var token string
	var localErr error
	for page := 0; page < 4; page++ {
		res, err := s.List(ctx, FileQuery{Parent: dir, PageSize: 500, Token: token})
		if err != nil {
			localErr = err
			break
		}
		local = append(local, res.Entries...)
		token = strings.TrimSpace(res.NextToken)
		if token == "" {
			break
		}
	}

	var device []nas.PlayerSubtitleItem
	if client, _, cerr := s.clientForDevice(); cerr == nil {
		if list, derr := client.SubtitleGetList(ctx, videoPath); derr == nil {
			device = list
		}
	}

	tracks := BuildSubtitleTracks(videoPath, local, device)
	if len(tracks) == 0 && localErr != nil {
		return nil, wrapAppError(localErr, "SUB_LIST", "读取目录字幕列表失败")
	}
	return tracks, nil
}

// ReadSubtitleText 通过 WebDAV 读取字幕文件并解码为 UTF-8 文本（支持 UTF-8/UTF-16/GB18030，上限 16 MiB）。
func (s *Services) ReadSubtitleText(ctx context.Context, subtitlePath string) (string, error) {
	subtitlePath = strings.TrimSpace(subtitlePath)
	if subtitlePath == "" {
		return "", wrapAppError(fmt.Errorf("字幕路径为空"), "SUB_READ", "字幕文件路径无效")
	}
	var raw []byte
	err := s.withWebDAV(ctx, func(client *nas.Client, creds nas.WebDAVCredentials) error {
		rc, _, _, openErr := client.OpenWebDAVStream(ctx, creds, subtitlePath, "", false)
		if openErr != nil {
			return openErr
		}
		defer rc.Close()
		data, readErr := io.ReadAll(io.LimitReader(rc, maxSubtitleFileBytes))
		if readErr != nil {
			return readErr
		}
		raw = data
		return nil
	})
	if err != nil {
		return "", wrapAppError(err, "SUB_READ", "读取字幕文件失败")
	}
	return decodeSubtitleBytes(raw), nil
}

// SearchOnlineSubtitles 搜索设备在线字幕库，只读不写盘。
func (s *Services) SearchOnlineSubtitles(ctx context.Context, videoPath, keyword string) ([]OnlineSubtitleResult, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, wrapAppError(fmt.Errorf("关键词为空"), "SUB_SEARCH", "请输入字幕搜索关键词")
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return nil, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	items, err := client.SubtitleSearchOnline(ctx, keyword, strings.TrimSpace(videoPath))
	if err != nil {
		return nil, wrapAppError(err, "SUB_SEARCH", "搜索在线字幕失败，请稍后重试")
	}
	out := make([]OnlineSubtitleResult, 0, len(items))
	for i, it := range items {
		out = append(out, OnlineSubtitleResult{Name: it.Name, Index: i})
	}
	return out, nil
}

// AddOnlineSubtitle 请求设备下载在线字幕到视频目录并登记，随后重新拉取字幕轨列表定位新字幕。
func (s *Services) AddOnlineSubtitle(ctx context.Context, req AddOnlineSubtitleRequest) (OnlineSubtitleAddResult, error) {
	keyword := strings.TrimSpace(req.Keyword)
	if strings.TrimSpace(req.VideoPath) == "" || keyword == "" || req.Index < 0 {
		return OnlineSubtitleAddResult{}, wrapAppError(fmt.Errorf("添加字幕参数无效"), "SUB_ADD", "在线字幕参数无效")
	}
	beforeTracks, _ := s.VideoSubtitleTracks(ctx, req.VideoPath)
	beforePaths := make(map[string]bool, len(beforeTracks))
	for _, t := range beforeTracks {
		beforePaths[t.Path] = true
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return OnlineSubtitleAddResult{}, wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.SubtitleAddOnline(ctx, keyword, req.Index, strings.TrimSpace(req.VideoPath)); err != nil {
		return OnlineSubtitleAddResult{}, wrapAppError(err, "SUB_ADD", "添加在线字幕失败，请稍后重试")
	}
	tracks, _ := s.VideoSubtitleTracks(ctx, req.VideoPath)
	return OnlineSubtitleAddResult{
		Tracks:       tracks,
		SelectedPath: pickAddedSubtitlePath(beforePaths, tracks, req.ExpectedName),
	}, nil
}

// PrepareWebVideoStream 为播放列表中的指定视频路径注册本地回环媒体流并返回播放 URL。
func (s *Services) PrepareWebVideoStream(ctx context.Context, videoPath, name string) (string, error) {
	videoPath = strings.TrimSpace(videoPath)
	if videoPath == "" {
		return "", wrapAppError(fmt.Errorf("视频路径为空"), "VIDEO_STREAM", "视频路径无效")
	}
	return s.VideoStreamURL(ctx, PhotoItem{
		Path: videoPath,
		Name: strings.TrimSpace(name),
	})
}

func pickAddedSubtitlePath(before map[string]bool, after []SubtitleTrack, expectedName string) string {
	expectedStem := strings.ToLower(subtitleStem(expectedName))
	for _, t := range after {
		if !before[t.Path] {
			return t.Path
		}
	}
	if expectedStem != "" {
		for _, t := range after {
			if strings.ToLower(subtitleStem(t.Name)) == expectedStem {
				return t.Path
			}
		}
	}
	if len(after) > 0 {
		return after[0].Path
	}
	return ""
}

var (
	reEpisodeToken = regexp.MustCompile(`(?i)s(\d{1,2})e(\d{1,3})`)
	reCNEpisode    = regexp.MustCompile(`第\s*(\d{1,3})\s*集`)
	reQualityTag   = regexp.MustCompile(`(?i)(2160p|1080p|720p|480p|4k|8k|web[- ]?dl|blu[- ]?ray|remux|hdtv)`)
)

// BuildSubtitleTracks 合并本地目录字幕与设备字幕（按 Path 去重），按匹配评分排序。
func BuildSubtitleTracks(videoPath string, local []FileEntry, device []nas.PlayerSubtitleItem) []SubtitleTrack {
	seen := make(map[string]bool)
	tracks := make([]SubtitleTrack, 0, len(local)+len(device))
	for _, e := range local {
		p := strings.TrimSpace(e.Path)
		if e.IsDir || p == "" || seen[p] || !IsSubtitleFileName(e.Name) {
			continue
		}
		seen[p] = true
		score := ScoreSubtitleMatch(e.Name, videoPath)
		tracks = append(tracks, SubtitleTrack{
			Path: p, Name: e.Name, Source: SubtitleSourceDir,
			Score: score, AutoMatch: score >= 60,
		})
	}
	for _, d := range device {
		p := strings.TrimSpace(d.SubtitlePath)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		name := strings.TrimSpace(d.Name)
		if name == "" {
			name = path.Base(p)
		}
		score := ScoreSubtitleMatch(name, videoPath)
		tracks = append(tracks, SubtitleTrack{
			Path: p, Name: name, Source: SubtitleSourceDevice,
			Score: score, AutoMatch: score >= 60,
		})
	}
	sort.SliceStable(tracks, func(i, j int) bool {
		if tracks[i].AutoMatch != tracks[j].AutoMatch {
			return tracks[i].AutoMatch
		}
		if tracks[i].Score != tracks[j].Score {
			return tracks[i].Score > tracks[j].Score
		}
		return tracks[i].Name < tracks[j].Name
	})
	return tracks
}

// IsSubtitleFileName 判断文件名是否为支持解析的外挂字幕格式。
func IsSubtitleFileName(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".srt", ".ass", ".ssa", ".vtt":
		return true
	default:
		return false
	}
}

// ScoreSubtitleMatch 评估外挂字幕与当前视频的匹配程度；集数冲突直接返回 0 防止串集。
func ScoreSubtitleMatch(subName, videoPath string) int {
	subStem := strings.ToLower(subtitleStem(path.Base(subName)))
	videoStem := strings.ToLower(subtitleStem(path.Base(videoPath)))
	if subStem == "" || videoStem == "" {
		return 0
	}
	if subStem == videoStem {
		return 100
	}
	subEp, subHasEp := subtitleEpisode(subStem)
	vidEp, vidHasEp := subtitleEpisode(videoStem)
	if subHasEp && vidHasEp {
		if subEp != vidEp {
			return 0
		}
	}
	if strings.HasPrefix(subStem, videoStem+".") || strings.HasPrefix(subStem, videoStem+" ") ||
		strings.HasPrefix(subStem, videoStem+"-") || strings.HasPrefix(subStem, videoStem+"_") {
		return 90
	}
	if subHasEp && vidHasEp {
		subTitle := episodeTitlePrefix(subStem)
		vidTitle := episodeTitlePrefix(videoStem)
		if subTitle != "" && subTitle == vidTitle {
			return 85
		}
	}
	if len(subStem) >= 4 && (strings.Contains(videoStem, subStem) || strings.Contains(subStem, videoStem)) {
		return 75
	}
	if subHasEp && vidHasEp {
		return 50
	}
	return 10
}

func episodeTitlePrefix(s string) string {
	idx := -1
	if m := reEpisodeToken.FindStringIndex(s); len(m) == 2 {
		idx = m[0]
	} else if m := reCNEpisode.FindStringIndex(s); len(m) == 2 {
		idx = m[0]
	}
	if idx <= 0 {
		return ""
	}
	return strings.Join(strings.Fields(strings.NewReplacer(".", " ", "_", " ", "-", " ").Replace(s[:idx])), " ")
}

func subtitleStem(name string) string {
	return strings.TrimSuffix(name, path.Ext(name))
}

func subtitleEpisode(s string) (string, bool) {
	if m := reEpisodeToken.FindStringSubmatch(s); len(m) == 3 {
		return "se:" + normalizeDigits(m[1]) + ":" + normalizeDigits(m[2]), true
	}
	if m := reCNEpisode.FindStringSubmatch(s); len(m) == 2 {
		return "cn:" + normalizeDigits(m[1]), true
	}
	return "", false
}

func normalizeDigits(s string) string {
	s = strings.TrimLeft(s, "0")
	if s == "" {
		return "0"
	}
	return s
}

// DefaultOnlineSubtitleKeyword 从视频文件名提炼适合在线字幕搜索的关键词（保留标题与 SxxExx 集数）。
func DefaultOnlineSubtitleKeyword(videoName string) string {
	base := subtitleStem(path.Base(strings.TrimSpace(videoName)))
	joined := strings.Join(strings.Fields(strings.NewReplacer(".", " ", "_", " ").Replace(base)), " ")
	if m := reEpisodeToken.FindStringIndex(joined); len(m) == 2 {
		cut := strings.TrimSpace(joined[:m[1]])
		if cut != "" {
			return cut
		}
	}
	if loc := reQualityTag.FindStringIndex(joined); len(loc) == 2 {
		if cut := strings.TrimSpace(joined[:loc[0]]); cut != "" {
			return cut
		}
	}
	return joined
}

func decodeSubtitleBytes(data []byte) string {
	order, bomLen := detectTextByteOrder(data)
	payload := data[min(bomLen, len(data)):]
	if order == textOrderUTF8 {
		if utf8.Valid(payload) {
			return strings.TrimRight(strings.ReplaceAll(string(payload), "\x00", ""), "\uFEFF")
		}
		if s, err := decodeGB18030Prefix(payload); err == nil {
			return s
		}
		return strings.ToValidUTF8(string(payload), "")
	}
	payload = payload[:len(payload)&^1]
	u := make([]uint16, len(payload)/2)
	for i := range u {
		if order == textOrderLE {
			u[i] = binary.LittleEndian.Uint16(payload[i*2:])
		} else {
			u[i] = binary.BigEndian.Uint16(payload[i*2:])
		}
	}
	s := strings.ToValidUTF8(string(utf16.Decode(u)), "")
	return strings.ReplaceAll(s, "\x00", "")
}
