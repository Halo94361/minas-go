package minasgo

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 单个 Go 源文件（含测试）最大允许行数，超限应按职责拆分到同包小文件。
const maxGoFileLines = 1000

func TestGoFilesStayWithinLineLimit(t *testing.T) {
	skipDirs := map[string]bool{".git": true, ".agents": true, "node_modules": true}
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != "." && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines := bytes.Count(data, []byte{'\n'})
		if len(data) > 0 && data[len(data)-1] != '\n' {
			lines++
		}
		if lines > maxGoFileLines {
			t.Errorf("文件 %s 共 %d 行，超过 %d 行上限，请按职责拆分", filepath.ToSlash(path), lines, maxGoFileLines)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNoHardcodedBoldFontWeightInUI(t *testing.T) {
	patterns := []string{"FontWeight(style.Bold)", "FontWeight(s.Bold)"}
	err := filepath.WalkDir("internal/ui", func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, pat := range patterns {
			if strings.Contains(string(data), pat) {
				t.Errorf("文件 %s 包含写死的 %s，请改用 theme.EmphasisWeight 使重点字重跟随设置", filepath.ToSlash(path), pat)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
