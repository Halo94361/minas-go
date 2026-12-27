package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/image/font/sfnt"

	"minas-go/internal/config"
)

// 背景模式取值与配置保持一致。
const (
	BackgroundGlow   = config.BackgroundGlow
	BackgroundSystem = config.BackgroundSystem
	BackgroundImage  = config.BackgroundImage
	BackgroundSolid  = config.BackgroundSolid

	ThemeModeSystem = config.ThemeModeSystem
	ThemeModeDark   = config.ThemeModeDark
	ThemeModeLight  = config.ThemeModeLight

	FontWeightLight    = 300
	FontWeightRegular  = 400
	FontWeightMedium   = 500
	FontWeightSemibold = 600
	FontWeightBold     = 700
)

const (
	maxWallpaperFileBytes = 64 << 20
	maxFontFileBytes      = 64 << 20
)

// AppearanceSettings 是界面使用的外观与背景配置。
type AppearanceSettings struct {
	Background   string
	Wallpaper    string
	GlowStrength float32
	WashOpacity  float32
	CardOpacity  float32
	BlurRadius   float32
	FontFamily   string
	FontFile     string
	FontWeight   int
	ThemeMode    string
}

// NormalizeFontWeight 把未设置或超出 CSS 字重范围（100 到 900）的值收敛到有效字重，默认 400。
func NormalizeFontWeight(w int) int {
	if w == 0 {
		return FontWeightRegular
	}
	if w < config.MinFontWeight {
		return config.MinFontWeight
	}
	if w > config.MaxFontWeight {
		return config.MaxFontWeight
	}
	return w
}

// FontResource 保存字体文件的字节与解析出的字体族名称。
type FontResource struct {
	Data   []byte
	Family string
}

// LocalFont 描述字体目录中的一个字体文件及其字体族名称。
type LocalFont struct {
	Path   string
	Family string
}

// DefaultAppearance 返回默认外观配置。
func DefaultAppearance() AppearanceSettings {
	return fromConfigAppearance(config.DefaultAppearance())
}

// AppearanceService 提供外观配置持久化、壁纸图片读取与字体文件读取。
type AppearanceService interface {
	Appearance(ctx context.Context) (AppearanceSettings, error)
	SaveAppearance(ctx context.Context, settings AppearanceSettings) (AppearanceSettings, error)
	LoadWallpaper(ctx context.Context, path string) (image.Image, error)
	ReadFontFile(ctx context.Context, path string) (FontResource, error)
	ListLocalFonts(ctx context.Context) ([]LocalFont, error)
}

// UIService 汇总桌面界面使用的后端服务接口。
type UIService interface {
	DashboardService
	AppearanceService
	AlbumService
	AccessService
	WindowStateService
}

// Appearance 从便携配置读取外观参数。
func (s *Services) Appearance(ctx context.Context) (AppearanceSettings, error) {
	if err := ctx.Err(); err != nil {
		return AppearanceSettings{}, err
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	cfg, err := s.loadConfig()
	if err != nil {
		return AppearanceSettings{}, err
	}
	return fromConfigAppearance(*cfg.Appearance), nil
}

// SaveAppearance 校验并保存外观参数到便携配置，保留已有设备配置。
func (s *Services) SaveAppearance(ctx context.Context, settings AppearanceSettings) (AppearanceSettings, error) {
	if err := ctx.Err(); err != nil {
		return AppearanceSettings{}, err
	}
	appearance := toConfigAppearance(settings).Normalized()
	if err := appearance.Validate(); err != nil {
		return AppearanceSettings{}, err
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	if err := ctx.Err(); err != nil {
		return AppearanceSettings{}, err
	}
	cfg, err := s.loadConfig()
	if err != nil {
		return AppearanceSettings{}, err
	}
	cfg.Appearance = &appearance
	if err := config.Save(s.configPath(), cfg); err != nil {
		return AppearanceSettings{}, fmt.Errorf("保存外观配置: %w", err)
	}
	return fromConfigAppearance(appearance), nil
}

// LoadWallpaper 读取并解码本地壁纸图片，支持 PNG、JPEG 与 GIF。
func (s *Services) LoadWallpaper(ctx context.Context, path string) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, errors.New("壁纸图片路径为空")
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		return nil, fmt.Errorf("读取壁纸文件信息: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("壁纸路径需要指向普通图片文件: %s", trimmed)
	}
	if info.Size() > maxWallpaperFileBytes {
		return nil, fmt.Errorf("壁纸图片大小超过 64 MB 上限: %d 字节", info.Size())
	}
	file, err := os.Open(trimmed)
	if err != nil {
		return nil, fmt.Errorf("打开壁纸文件: %w", err)
	}
	defer file.Close()
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("解码壁纸图片（支持 PNG、JPEG、GIF）: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return img, nil
}

func (s *Services) configPath() string {
	return s.paths.ConfigFile
}

func (s *Services) loadConfig() (*config.Config, error) {
	if s.pathsErr != nil {
		return nil, fmt.Errorf("计算便携数据目录: %w", s.pathsErr)
	}
	if strings.TrimSpace(s.paths.ConfigFile) == "" {
		return nil, errors.New("配置文件路径为空")
	}
	cfg, err := config.Load(s.paths.ConfigFile)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

func fromConfigAppearance(a config.Appearance) AppearanceSettings {
	return AppearanceSettings{
		Background:   a.Background,
		Wallpaper:    a.Wallpaper,
		GlowStrength: a.GlowStrength,
		WashOpacity:  a.WashOpacity,
		CardOpacity:  a.CardOpacity,
		BlurRadius:   a.BlurRadius,
		FontFamily:   a.FontFamily,
		FontFile:     a.FontFile,
		FontWeight:   NormalizeFontWeight(a.FontWeight),
		ThemeMode:    a.ThemeMode,
	}
}

func toConfigAppearance(s AppearanceSettings) config.Appearance {
	return config.Appearance{
		Background:   s.Background,
		Wallpaper:    s.Wallpaper,
		GlowStrength: s.GlowStrength,
		WashOpacity:  s.WashOpacity,
		CardOpacity:  s.CardOpacity,
		BlurRadius:   s.BlurRadius,
		FontFamily:   s.FontFamily,
		FontFile:     s.FontFile,
		FontWeight:   NormalizeFontWeight(s.FontWeight),
		ThemeMode:    s.ThemeMode,
	}
}

// ReadFontFile 读取 TTF、OTF 或 TTC 字体文件并解析字体族名称。
func (s *Services) ReadFontFile(ctx context.Context, path string) (FontResource, error) {
	if err := ctx.Err(); err != nil {
		return FontResource{}, err
	}
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return FontResource{}, errors.New("字体文件路径为空")
	}
	switch strings.ToLower(filepath.Ext(trimmed)) {
	case ".ttf", ".otf", ".ttc", ".otc":
	default:
		return FontResource{}, fmt.Errorf("字体文件需要是 TTF、OTF 或 TTC 格式: %s", trimmed)
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		return FontResource{}, fmt.Errorf("读取字体文件信息: %w", err)
	}
	if !info.Mode().IsRegular() {
		return FontResource{}, fmt.Errorf("字体路径需要指向普通文件: %s", trimmed)
	}
	if info.Size() > maxFontFileBytes {
		return FontResource{}, fmt.Errorf("字体文件大小超过 64 MB 上限: %d 字节", info.Size())
	}
	data, err := os.ReadFile(trimmed)
	if err != nil {
		return FontResource{}, fmt.Errorf("读取字体文件: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return FontResource{}, err
	}
	family, err := fontFamilyName(data)
	if err != nil {
		return FontResource{}, fmt.Errorf("解析字体文件: %w", err)
	}
	return FontResource{Data: data, Family: family}, nil
}

func fontFamilyName(data []byte) (string, error) {
	font, err := sfnt.Parse(data)
	if err != nil {
		collection, cerr := sfnt.ParseCollection(data)
		if cerr != nil || collection.NumFonts() == 0 {
			return "", err
		}
		font, err = collection.Font(0)
		if err != nil {
			return "", err
		}
	}
	return familyNameOfFont(font)
}

func familyNameOfFont(font *sfnt.Font) (string, error) {
	var buf sfnt.Buffer
	for _, id := range []sfnt.NameID{sfnt.NameIDTypographicFamily, sfnt.NameIDFamily} {
		name, nameErr := font.Name(&buf, id)
		if nameErr == nil && strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name), nil
		}
	}
	return "", errors.New("字体缺少名称信息")
}

func isFontExtension(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ttf", ".otf", ".ttc", ".otc":
		return true
	default:
		return false
	}
}

func fontFamilyFromFile(path string, size int64) (string, error) {
	if size <= 0 || size > maxFontFileBytes {
		return "", errors.New("字体文件大小超出范围")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	font, err := sfnt.ParseReaderAt(file)
	if err != nil {
		collection, cerr := sfnt.ParseCollectionReaderAt(file)
		if cerr != nil || collection.NumFonts() == 0 {
			return "", err
		}
		font, err = collection.Font(0)
		if err != nil {
			return "", err
		}
	}
	return familyNameOfFont(font)
}

// ListLocalFonts 扫描程序同级 fonts、工作目录 fonts 与程序上级目录 fonts 中的字体文件。
func (s *Services) ListLocalFonts(ctx context.Context) ([]LocalFont, error) {
	roots := make([]string, 0, 3)
	seenRoot := make(map[string]bool)
	addRoot := func(dir string) {
		if dir == "" {
			return
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			return
		}
		key := strings.ToLower(filepath.Clean(abs))
		if seenRoot[key] {
			return
		}
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			seenRoot[key] = true
			roots = append(roots, abs)
		}
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		addRoot(filepath.Join(exeDir, "fonts"))
		addRoot(filepath.Join(filepath.Dir(exeDir), "fonts"))
	}
	if cwd, err := os.Getwd(); err == nil {
		addRoot(filepath.Join(cwd, "fonts"))
	}

	seenFile := make(map[string]bool)
	fonts := make([]LocalFont, 0)
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if d.IsDir() {
				if path != root && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !isFontExtension(d.Name()) {
				return nil
			}
			abs, err := filepath.Abs(path)
			if err != nil {
				return nil
			}
			key := strings.ToLower(filepath.Clean(abs))
			if seenFile[key] {
				return nil
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() || info.Size() > maxFontFileBytes {
				return nil
			}
			family, err := fontFamilyFromFile(abs, info.Size())
			if err != nil {
				return nil
			}
			seenFile[key] = true
			fonts = append(fonts, LocalFont{Path: abs, Family: family})
			return nil
		})
	}
	sort.Slice(fonts, func(i, j int) bool {
		if fonts[i].Family != fonts[j].Family {
			return fonts[i].Family < fonts[j].Family
		}
		return fonts[i].Path < fonts[j].Path
	})
	return fonts, nil
}
