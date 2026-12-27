package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"minas-go/internal/nas"
)

type fileListProbe struct {
	Candidate  string         `json:"candidate"`
	OK         bool           `json:"ok"`
	Error      string         `json:"error,omitempty"`
	EntryCount int            `json:"entry_count"`
	DataKeys   []string       `json:"data_keys,omitempty"`
	FileKeys   []string       `json:"file_keys,omitempty"`
	PageKeys   []string       `json:"page_keys,omitempty"`
	HasToken   bool           `json:"has_token"`
	Sample     map[string]any `json:"sample,omitempty"`
}

type fileSortProbe struct {
	Basis string `json:"basis"`
	Desc  bool   `json:"desc"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	Count int    `json:"count"`
}

type fileSearchProbe struct {
	OK         bool           `json:"ok"`
	Error      string         `json:"error,omitempty"`
	DataKeys   []string       `json:"data_keys,omitempty"`
	EntryCount int            `json:"entry_count"`
	Sample     map[string]any `json:"sample,omitempty"`
}

type fileDetailProbe struct {
	OK    bool           `json:"ok"`
	Error string         `json:"error,omitempty"`
	Shape any            `json:"shape,omitempty"`
	Keys  []string       `json:"keys,omitempty"`
	Extra map[string]any `json:"extra,omitempty"`
}

type fileProbeReport struct {
	PoolKeys       []string         `json:"pool_keys,omitempty"`
	DataDir        string           `json:"data_dir,omitempty"`
	AliasRootShape string           `json:"alias_root_shape,omitempty"`
	RootCandidates []string         `json:"root_candidates,omitempty"`
	Lists          []fileListProbe  `json:"lists,omitempty"`
	PaginationOK   *bool            `json:"pagination_ok,omitempty"`
	PaginationNote string           `json:"pagination_note,omitempty"`
	Sorts          []fileSortProbe  `json:"sorts,omitempty"`
	Detail         *fileDetailProbe `json:"detail,omitempty"`
	Search         *fileSearchProbe `json:"search,omitempty"`
	TrashBins      any              `json:"trash_bins,omitempty"`
	TrashBinsErr   string           `json:"trash_bins_err,omitempty"`
	Trashes        any              `json:"trashes,omitempty"`
	TrashesErr     string           `json:"trashes_err,omitempty"`
	TrashesVariant int              `json:"trashes_variant,omitempty"`
	TaskStatus     any              `json:"task_status,omitempty"`
	TaskStatusErr  string           `json:"task_status_err,omitempty"`
	TaskInfo       any              `json:"task_info,omitempty"`
	TaskInfoErr    string           `json:"task_info_err,omitempty"`
}

func runFileProbe(ctx context.Context, client *nas.Client) *fileProbeReport {
	report := &fileProbeReport{}
	poolRaw := map[string]any{}
	if err := client.DoRead(ctx, "/cgi-bin/luci/filemgr/get_pool_info", struct{}{}, &poolRaw); err != nil {
		report.PoolKeys = []string{"error: " + describeProbeError(err)}
		return report
	}
	report.PoolKeys = sortedKeys(poolRaw)

	aliasRoot := ""
	if wd, ok := poolRaw["webDAV"].(map[string]any); ok {
		if s, ok := wd["alias_root"].(string); ok {
			aliasRoot = strings.TrimRight(strings.TrimSpace(s), "/")
		}
	}
	dataDir := ""
	if pools, ok := poolRaw["internal_pool"].([]any); ok && len(pools) > 0 {
		if first, ok := pools[0].(map[string]any); ok {
			if s, ok := first["data_dir"].(string); ok {
				dataDir = strings.TrimRight(strings.TrimSpace(s), "/")
			}
		}
	}
	report.DataDir = dataDir
	if aliasRoot != "" {
		report.AliasRootShape = fmt.Sprintf("<alias_root len=%d depth=%d>", len(aliasRoot), pathDepth(aliasRoot))
	}

	candidates := make([]string, 0, 3)
	if dataDir != "" {
		if aliasRoot != "" {
			candidates = append(candidates, aliasRoot+dataDir)
		}
		candidates = append(candidates, dataDir)
	}
	if aliasRoot != "" {
		candidates = append(candidates, aliasRoot)
	}
	seenCand := map[string]bool{}
	for _, cand := range candidates {
		if cand == "" || seenCand[cand] {
			continue
		}
		seenCand[cand] = true
		report.RootCandidates = append(report.RootCandidates, reportPath(cand, aliasRoot))
	}

	var workingParent string
	var firstFile map[string]any
	for _, cand := range candidates {
		probe := fileListProbe{Candidate: reportPath(cand, aliasRoot)}
		body := map[string]any{
			"page":         map[string]any{"size": 10, "token": ""},
			"order":        map[string]any{"basis": "name", "desc": false},
			"path":         map[string]any{"parent": cand, "recursion": false},
			"show_dotfile": false,
		}
		data := map[string]any{}
		if err := client.DoRead(ctx, "/cgi-bin/luci/filemgr/list_directory", body, &data); err != nil {
			probe.Error = describeProbeError(err)
		} else {
			probe.OK = true
			probe.DataKeys = sortedKeys(data)
			files := filesFromAny(data)
			probe.EntryCount = len(files)
			if page, ok := data["page"].(map[string]any); ok {
				probe.PageKeys = sortedKeys(page)
				if tok, ok := page["token"].(string); ok && strings.TrimSpace(tok) != "" {
					probe.HasToken = true
				}
			}
			if len(files) > 0 {
				if first, ok := files[0].(map[string]any); ok {
					probe.FileKeys = sortedKeys(first)
					probe.Sample = summarizeFileMap(first)
					if workingParent == "" {
						firstFile = first
					}
				}
			}
			if workingParent == "" {
				workingParent = cand
			}
		}
		report.Lists = append(report.Lists, probe)
	}
	if workingParent == "" {
		return report
	}

	if token := firstPageToken(ctx, client, workingParent); token != "" {
		ok, note := probeSecondPage(ctx, client, workingParent, token)
		report.PaginationOK = &ok
		report.PaginationNote = note
	} else {
		report.PaginationNote = "首页未返回分页 token"
	}

	for _, basis := range []string{"name", "modified_time", "size", "type", "file_type"} {
		for _, desc := range []bool{false, true} {
			item := fileSortProbe{Basis: basis, Desc: desc}
			body := map[string]any{
				"page":         map[string]any{"size": 3, "token": ""},
				"order":        map[string]any{"basis": basis, "desc": desc},
				"path":         map[string]any{"parent": workingParent, "recursion": false},
				"show_dotfile": false,
			}
			data := map[string]any{}
			if err := client.DoRead(ctx, "/cgi-bin/luci/filemgr/list_directory", body, &data); err != nil {
				item.Error = describeProbeError(err)
			} else {
				item.OK = true
				item.Count = len(filesFromAny(data))
			}
			report.Sorts = append(report.Sorts, item)
		}
	}

	detail := &fileDetailProbe{}
	detailPath := ""
	if firstFile != nil {
		if p, ok := firstFile["path"].(string); ok && p != "" {
			detailPath = p
		} else if name, ok := firstFile["name"].(string); ok && name != "" {
			detailPath = strings.TrimRight(workingParent, "/") + "/" + name
		}
	}
	if detailPath == "" {
		detail.Error = "未取到样本文件路径"
	} else {
		for attempt := 0; attempt < 6; attempt++ {
			detail.Extra = nil
			err := client.DoRead(ctx, "/cgi-bin/luci/filemgr/get_detail_info", map[string]any{"path": []string{detailPath}}, &detail.Extra)
			if err == nil {
				detail.OK = true
				detail.Error = ""
				detail.Keys = sortedKeys(detail.Extra)
				detail.Shape = shapeOf(detail.Extra)
				break
			}
			var apiErr *nas.APIError
			if errors.As(err, &apiErr) && apiErr.Code == 1110 && attempt < 5 {
				time.Sleep(700 * time.Millisecond)
				continue
			}
			detail.Error = describeProbeError(err)
			break
		}
	}
	report.Detail = detail

	search := &fileSearchProbe{}
	searchBody := map[string]any{
		"type":         "all",
		"page":         map[string]any{"size": 2, "token": ""},
		"order":        map[string]any{"basis": "modified_time", "desc": true},
		"show_dotfile": false,
		"options":      map[string]any{"option": []any{}},
	}
	searchData := map[string]any{}
	if err := client.DoRead(ctx, "/cgi-bin/luci/filemgr/search", searchBody, &searchData); err != nil {
		search.Error = describeProbeError(err)
	} else {
		search.OK = true
		search.DataKeys = sortedKeys(searchData)
		files := filesFromAny(searchData)
		search.EntryCount = len(files)
		if len(files) > 0 {
			if first, ok := files[0].(map[string]any); ok {
				search.Sample = summarizeFileMap(first)
			}
		}
	}
	report.Search = search

	bins := any(nil)
	binsBody := map[string]any{"is_private": true, "is_public": false}
	if err := client.DoRead(ctx, "/cgi-bin/luci/filemgr/get_trashbins", binsBody, &bins); err != nil {
		report.TrashBinsErr = describeProbeError(err)
	} else {
		report.TrashBins = shapeOf(bins)
		if trashID, ok := findFirstID(bins); ok {
			variants := []map[string]any{
				{
					"trash_id": []any{trashID},
					"type":     "filemgr",
					"page":     map[string]any{"size": 500, "token": ""},
					"order":    map[string]any{"basis": "deleted_time", "desc": true},
				},
				{
					"trash_id": trashID,
					"type":     "filemgr",
					"page":     map[string]any{"size": 5, "token": ""},
					"order":    map[string]any{"basis": "modified_time", "desc": true},
				},
				{
					"trash_id": []any{trashID},
					"type":     "filemgr",
					"simple":   true,
					"page":     map[string]any{"size": 5, "token": ""},
					"order":    map[string]any{"basis": "modified_time", "desc": true},
				},
			}
			var lastErr string
			for i, trashBody := range variants {
				trashes := any(nil)
				if err := client.DoRead(ctx, "/cgi-bin/luci/filemgr/get_trashes", trashBody, &trashes); err != nil {
					lastErr = fmt.Sprintf("variant%d: %s", i, describeProbeError(err))
					continue
				}
				report.Trashes = shapeOf(trashes)
				report.TrashesVariant = i
				lastErr = ""
				break
			}
			if lastErr != "" {
				report.TrashesErr = lastErr
			}
		} else {
			report.TrashesErr = "回收站目录响应中未识别到 id 字段"
		}
	}

	status := any(nil)
	statusBody := map[string]any{"selector": []any{map[string]any{"key": "module", "value": []any{"filemgr"}}}}
	if err := client.DoRead(ctx, "/cgi-bin/luci/taskcenter/get_task_status", statusBody, &status); err != nil {
		report.TaskStatusErr = describeProbeError(err)
	} else {
		report.TaskStatus = shapeOf(status)
	}
	info := any(nil)
	infoBody := map[string]any{
		"selector": []any{
			map[string]any{"key": "module", "value": []any{"filemgr"}},
			map[string]any{"key": "type", "value": []any{"history"}},
		},
		"page": map[string]any{"size": 3, "id": 1},
	}
	if err := client.DoRead(ctx, "/cgi-bin/luci/taskcenter/get_taskinfo", infoBody, &info); err != nil {
		report.TaskInfoErr = describeProbeError(err)
	} else {
		report.TaskInfo = shapeOf(info)
	}
	return report
}

func firstPageToken(ctx context.Context, client *nas.Client, parent string) string {
	data := map[string]any{}
	body := map[string]any{
		"page":         map[string]any{"size": 1, "token": ""},
		"order":        map[string]any{"basis": "name", "desc": false},
		"path":         map[string]any{"parent": parent, "recursion": false},
		"show_dotfile": false,
	}
	if err := client.DoRead(ctx, "/cgi-bin/luci/filemgr/list_directory", body, &data); err != nil {
		return ""
	}
	if page, ok := data["page"].(map[string]any); ok {
		if tok, ok := page["token"].(string); ok {
			return strings.TrimSpace(tok)
		}
	}
	return ""
}

func probeSecondPage(ctx context.Context, client *nas.Client, parent, token string) (bool, string) {
	data := map[string]any{}
	body := map[string]any{
		"page":         map[string]any{"size": 1, "token": token},
		"order":        map[string]any{"basis": "name", "desc": false},
		"path":         map[string]any{"parent": parent, "recursion": false},
		"show_dotfile": false,
	}
	if err := client.DoRead(ctx, "/cgi-bin/luci/filemgr/list_directory", body, &data); err != nil {
		return false, describeProbeError(err)
	}
	files := filesFromAny(data)
	if len(files) == 0 {
		return false, "第二页条目数为 0"
	}
	return true, fmt.Sprintf("第二页返回 %d 条", len(files))
}

func filesFromAny(data map[string]any) []any {
	if files, ok := data["files"].([]any); ok {
		return files
	}
	if nested, ok := data["data"].(map[string]any); ok {
		if files, ok := nested["files"].([]any); ok {
			return files
		}
	}
	return nil
}

func pathDepth(p string) int {
	n := 0
	for _, part := range strings.Split(strings.Trim(p, "/"), "/") {
		if part != "" {
			n++
		}
	}
	return n
}

func reportPath(p, aliasRoot string) string {
	if aliasRoot != "" && strings.HasPrefix(p, aliasRoot) {
		return "<alias_root>" + strings.TrimPrefix(p, aliasRoot)
	}
	return fmt.Sprintf("<path depth=%d>", pathDepth(p))
}

func describeProbeError(err error) string {
	var apiErr *nas.APIError
	if errors.As(err, &apiErr) {
		return fmt.Sprintf("code=%d message=%s", apiErr.Code, truncateString(apiErr.Message, 80))
	}
	return truncateString(err.Error(), 160)
}

func summarizeFileMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m)+1)
	out["__keys"] = sortedKeys(m)
	for k, v := range m {
		lk := strings.ToLower(k)
		switch val := v.(type) {
		case string:
			if strings.Contains(lk, "name") || strings.Contains(lk, "path") || strings.Contains(lk, "id") {
				out[k] = fmt.Sprintf("<string len=%d>", len(val))
			} else if len(val) <= 24 && (lk == "type" || lk == "kind" || lk == "file_type" || lk == "ext" || lk == "mimetype" || lk == "mime_type") {
				out[k] = val
			} else {
				out[k] = fmt.Sprintf("<string len=%d>", len(val))
			}
		case map[string]any:
			out[k] = shapeOf(val)
		case []any:
			out[k] = fmt.Sprintf("<list len=%d>", len(val))
		default:
			out[k] = val
		}
	}
	return out
}

func isShortTokenText(s string) bool {
	if len(s) > 24 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_' || r == '-' || r == '.' || r == ':':
		default:
			return false
		}
	}
	return true
}

func shapeOf(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = shapeOf(item)
		}
		return out
	case []any:
		out := map[string]any{"__len": len(val)}
		if len(val) > 0 {
			out["first"] = shapeOf(val[0])
		}
		return out
	case string:
		if len(val) <= 24 && isShortTokenText(val) {
			return val
		}
		return fmt.Sprintf("<string len=%d>", len(val))
	default:
		return val
	}
}

func findFirstID(v any) (any, bool) {
	switch val := v.(type) {
	case map[string]any:
		keys := sortedKeys(val)
		for _, k := range keys {
			if k == "id" || k == "trash_id" {
				return val[k], true
			}
		}
		for _, k := range keys {
			if id, ok := findFirstID(val[k]); ok {
				return id, true
			}
		}
	case []any:
		for _, item := range val {
			if id, ok := findFirstID(item); ok {
				return id, true
			}
		}
	}
	return nil, false
}

func printFileProbe(r *fileProbeReport) {
	fmt.Println("======== 文件管理只读探测 ========")
	fmt.Printf("get_pool_info 顶层键: %v\n", r.PoolKeys)
	fmt.Printf("data_dir=%s alias_root=%s\n", r.DataDir, r.AliasRootShape)
	fmt.Printf("根路径候选: %v\n", r.RootCandidates)
	for _, l := range r.Lists {
		if l.OK {
			fmt.Printf("list_directory %s: OK 条目=%d data键=%v page键=%v token=%t 条目键=%v\n",
				l.Candidate, l.EntryCount, l.DataKeys, l.PageKeys, l.HasToken, l.FileKeys)
			fmt.Printf("  样本字段: %s\n", compactJSON(l.Sample))
		} else {
			fmt.Printf("list_directory %s: 失败 %s\n", l.Candidate, l.Error)
		}
	}
	if r.PaginationNote != "" {
		fmt.Printf("分页续页: %s\n", r.PaginationNote)
	}
	for _, s := range r.Sorts {
		state := "OK"
		if !s.OK {
			state = "失败 " + s.Error
		}
		fmt.Printf("排序 basis=%-13s desc=%-5t %s (条目=%d)\n", s.Basis, s.Desc, state, s.Count)
	}
	if r.Detail != nil {
		if r.Detail.OK {
			fmt.Printf("get_detail_info: OK 键=%v 结构=%s\n", r.Detail.Keys, compactJSON(r.Detail.Shape))
		} else {
			fmt.Printf("get_detail_info: 失败 %s\n", r.Detail.Error)
		}
	}
	if r.Search != nil {
		if r.Search.OK {
			fmt.Printf("search: OK 条目=%d data键=%v 样本=%s\n", r.Search.EntryCount, r.Search.DataKeys, compactJSON(r.Search.Sample))
		} else {
			fmt.Printf("search: 失败 %s\n", r.Search.Error)
		}
	}
	if r.TrashBinsErr != "" {
		fmt.Printf("get_trashbins: 失败 %s\n", r.TrashBinsErr)
	} else {
		fmt.Printf("get_trashbins 结构: %s\n", compactJSON(r.TrashBins))
	}
	if r.TrashesErr != "" {
		fmt.Printf("get_trashes: %s\n", r.TrashesErr)
	} else if r.Trashes != nil {
		fmt.Printf("get_trashes 结构: %s\n", compactJSON(r.Trashes))
	}
	if r.TaskStatusErr != "" {
		fmt.Printf("get_task_status: 失败 %s\n", r.TaskStatusErr)
	} else {
		fmt.Printf("get_task_status 结构: %s\n", compactJSON(r.TaskStatus))
	}
	if r.TaskInfoErr != "" {
		fmt.Printf("get_taskinfo: 失败 %s\n", r.TaskInfoErr)
	} else {
		fmt.Printf("get_taskinfo 结构: %s\n", compactJSON(r.TaskInfo))
	}
}
