package i18n

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func withLanguage(t *testing.T, code string) {
	t.Helper()
	original := Current()
	if !SetLanguage(code) {
		t.Fatalf("无法切换到语言 %s", code)
	}
	t.Cleanup(func() { SetLanguage(original) })
}

func TestCatalogsLoaded(t *testing.T) {
	if len(Languages()) < 2 {
		t.Fatalf("至少应自动发现两种语言，实际: %+v", Languages())
	}
	if _, ok := catalogs[BaseLanguage]; !ok {
		t.Fatal("缺少基准语言 en-US")
	}
	if _, ok := catalogs[DefaultLanguage]; !ok {
		t.Fatal("缺少默认语言 zh-CN")
	}
}

// TestCatalogsComplete 保证每种语言的 key 集合与基准语言完全一致：
// 新增语言时只要复制 JSON 并翻译，测试会立刻指出漏译或多出的键。
func TestCatalogsComplete(t *testing.T) {
	base := catalogs[BaseLanguage].messages
	for _, lang := range Languages() {
		cat := catalogs[lang.Code]
		for key := range base {
			if _, ok := cat.messages[key]; !ok {
				t.Errorf("%s 缺少 key: %s", lang.Code, key)
			}
		}
		for key := range cat.messages {
			if _, ok := base[key]; !ok {
				t.Errorf("%s 存在基准语言没有的 key: %s", lang.Code, key)
			}
		}
	}
}

// TestPlaceholdersMatch 防止翻译时漏掉格式化占位符（如 %d、%s、%%）。
func TestPlaceholdersMatch(t *testing.T) {
	base := catalogs[BaseLanguage].messages
	for _, lang := range Languages() {
		if lang.Code == BaseLanguage {
			continue
		}
		for key, text := range base {
			other := catalogs[lang.Code].messages[key]
			if strings.Count(text, "%") != strings.Count(other, "%") {
				t.Errorf("%s 的 %s 占位符数量与基准语言不一致", lang.Code, key)
			}
		}
	}
}

// TestSourceKeysExist 扫描源码里所有 T/tr/Errorf/Error/Lookup 引用，
// 确保每个 key 都在基准语言中定义，避免运行时回退到 key 本身。
func TestSourceKeysExist(t *testing.T) {
	re := regexp.MustCompile(`\b(?:T|tr|Error|Errorf|Lookup)\(\s*"([a-zA-Z0-9._-]+)"`)
	base := catalogs[BaseLanguage].messages
	root := filepath.Join("..", "..")
	seen := 0
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, m := range re.FindAllStringSubmatch(string(data), -1) {
				seen++
				if _, ok := base[m[1]]; !ok {
					t.Errorf("%s 引用了未定义的 key: %s", p, m[1])
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫描 %s 失败: %v", dir, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, "main.go")); err == nil {
		for _, m := range re.FindAllStringSubmatch(string(data), -1) {
			seen++
			if _, ok := base[m[1]]; !ok {
				t.Errorf("main.go 引用了未定义的 key: %s", m[1])
			}
		}
	}
	if seen == 0 {
		t.Fatal("没有扫描到任何翻译 key，检查正则或路径")
	}
}

func TestTranslateAndFallback(t *testing.T) {
	withLanguage(t, "zh-CN")
	if got := T("scope.all"); got != "全部任务" {
		t.Fatalf("中文翻译错误: %q", got)
	}
	withLanguage(t, "en-US")
	if got := T("scope.all"); got != "All Tasks" {
		t.Fatalf("英文翻译错误: %q", got)
	}
	if got := T("detail.add_count_value", 3); got != "3 times" {
		t.Fatalf("带参数翻译错误: %q", got)
	}
	if got := T("definitely.missing.key"); got != "definitely.missing.key" {
		t.Fatalf("缺失 key 应回退为 key 本身，得到 %q", got)
	}
	found := false
	for _, k := range MissingKeys() {
		if k == "definitely.missing.key" {
			found = true
		}
	}
	if !found {
		t.Fatal("缺失 key 未被记录")
	}
}

func TestLanguageAliases(t *testing.T) {
	if !SetLanguage("zh") || Current() != "zh-CN" {
		t.Fatal("zh 应映射到 zh-CN")
	}
	if !SetLanguage("en_US.UTF-8") || Current() != "en-US" {
		t.Fatal("en_US.UTF-8 应映射到 en-US")
	}
	if SetLanguage("xx-YY") {
		t.Fatal("未注册语言不应切换成功")
	}
	SetLanguage(DefaultLanguage)
}

func TestStatusAndErrors(t *testing.T) {
	withLanguage(t, "en-US")
	if got := Status("downloading"); got != "Downloading" {
		t.Fatalf("状态本地化错误: %q", got)
	}
	if got := Status("custom"); got != "custom" {
		t.Fatalf("未知状态应原样返回: %q", got)
	}
	cause := errors.New("disk full")
	err := Errorf("err.create_download_dir", cause, "/tmp/x")
	if !errors.Is(err, cause) {
		t.Fatal("Errorf 必须保留 errors.Is 链")
	}
	if !strings.Contains(err.Error(), "disk full") || !strings.Contains(err.Error(), "/tmp/x") {
		t.Fatalf("错误信息缺少上下文: %q", err.Error())
	}
	if err := Error("store.not_found"); err.Error() != "Task not found" {
		t.Fatalf("Error 文案错误: %q", err.Error())
	}
	_ = fmt.Sprintf("%v", Languages())
}

func TestInitPrefersEnvironment(t *testing.T) {
	t.Setenv(EnvLanguage, "en-US")
	if got := Init("zh-CN"); got != "en-US" {
		t.Fatalf("MAGO_LANG 应优先于显式偏好，得到 %s", got)
	}
	t.Setenv(EnvLanguage, "")
	if got := Init("zh-CN"); got != "zh-CN" {
		t.Fatalf("显式偏好应生效，得到 %s", got)
	}
	if got := Init(""); got == "" {
		t.Fatal("自动检测应返回有效语言")
	}
	SetLanguage(DefaultLanguage)
}
