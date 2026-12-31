package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/zeebo/xxh3"
)

func TestPlanLocalUploadsExpandsFoldersAndKeepsEmptyDirs(t *testing.T) {
	dir := t.TempDir()
	top := filepath.Join(dir, "照片备份")
	mustWrite := func(p string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(filepath.Join(top, "a.jpg"))
	mustWrite(filepath.Join(top, "sub", "b.jpg"))
	emptyDir := filepath.Join(top, "sub", "empty_dir")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	single := filepath.Join(dir, "readme.txt")
	mustWrite(single)
	outside := filepath.Join(dir, "outside.txt")
	mustWrite(outside)
	if err := os.Symlink(outside, filepath.Join(top, "link.txt")); err != nil {
		t.Logf("本机不允许创建符号链接，跳过符号链接过滤验证: %v", err)
	}

	dest := "/home/u1/pool0/data"
	plan, err := planLocalUploads([]string{top, single}, dest)
	if err != nil {
		t.Fatalf("planLocalUploads error = %v", err)
	}
	if len(plan.files) != 3 {
		t.Fatalf("files count = %d, want 3: %+v", len(plan.files), plan.files)
	}
	gotByName := map[string]string{}
	for _, f := range plan.files {
		gotByName[f.name] = f.destDir
	}
	if gotByName["a.jpg"] != dest+"/照片备份" ||
		gotByName["b.jpg"] != dest+"/照片备份/sub" ||
		gotByName["readme.txt"] != dest {
		t.Fatalf("destDir mapping = %v", gotByName)
	}
	for _, f := range plan.files {
		if f.name == "link.txt" {
			t.Fatalf("symlink should be skipped: %+v", f)
		}
	}
	dirSet := map[string]bool{}
	for _, d := range plan.dirs {
		dirSet[d] = true
	}
	wantDirs := []string{dest + "/照片备份", dest + "/照片备份/sub", dest + "/照片备份/sub/empty_dir"}
	for _, d := range wantDirs {
		if !dirSet[d] {
			t.Fatalf("missing remote dir %q in %v", d, plan.dirs)
		}
	}

	onlyEmpty := filepath.Join(dir, "空目录")
	if err := os.MkdirAll(onlyEmpty, 0o755); err != nil {
		t.Fatal(err)
	}
	emptyPlan, err := planLocalUploads([]string{onlyEmpty}, dest)
	if err != nil || len(emptyPlan.files) != 0 || len(emptyPlan.dirs) != 1 {
		t.Fatalf("empty folder plan = %+v err=%v", emptyPlan, err)
	}

	if _, err := planLocalUploads(nil, dest); err == nil {
		t.Fatal("nil input should error")
	}
}

func TestLocalXXH3HexMatchesOneShot(t *testing.T) {
	content := bytes.Repeat([]byte("minas-go-upload-check"), 8192)
	p := filepath.Join(t.TempDir(), "hash.bin")
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := localXXH3Hex(p)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%016x", xxh3.Hash(content))
	if got != want {
		t.Fatalf("localXXH3Hex = %q, want %q", got, want)
	}
}
