// Package i18n 提供 mago 的轻量级、可扩展国际化支持。
//
// 设计要点（新增语言无需改动 Go 代码）：
//   - 每种语言一个 JSON 文件放在 locales/ 下，文件名即语言代码（如 en-US.json）。
//     构建时通过 embed.FS 自动发现并注册，新增语言只需复制一份并翻译。
//   - 文件是扁平的 key -> 文本映射；约定键 _meta.name / _meta.fallback 提供
//     显示名与回退语言。en-US 为基准语言（所有 key 必须存在），zh-CN 为中文默认。
//   - T(key, args...) 支持 fmt 占位符（可用 %[n] 调整语序）；缺失 key 会按
//     "当前语言 -> 声明的 fallback -> 基准语言 -> key 本身" 回退，并记录缺失项。
//   - 语言优先级：MAGO_LANG 环境变量 > 显式 Init(pref) > 系统语言 > 默认语言。
//   - Errorf/Error 生成可被 errors.Is 识别的本地化错误（模板中不写 %w）。
package i18n

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

//go:embed locales/*.json
var localeFS embed.FS

const (
	// DefaultLanguage 是首次启动且系统语言未知时使用的语言。
	DefaultLanguage = "zh-CN"
	// BaseLanguage 是基准（源）语言，所有 key 必须在其中定义；完整性测试以此为准。
	BaseLanguage = "en-US"
	// EnvLanguage 允许用环境变量覆盖语言，便于脚本、CI 与临时切换。
	EnvLanguage = "MAGO_LANG"

	metaName     = "_meta.name"
	metaFallback = "_meta.fallback"
)

// Language 描述一种可用语言，供设置界面列出选项。
type Language struct {
	Code string
	Name string
}

type catalog struct {
	code     string
	name     string
	fallback string
	messages map[string]string
}

type langState struct {
	code     string
	messages map[string]string
	fallback map[string]string
}

var (
	catalogs  map[string]*catalog
	languages []Language
	state     atomic.Value // *langState，运行时切换无锁读取
	missing   sync.Map     // 记录运行时缺失的 key，便于补全翻译
)

func init() {
	if err := loadCatalogs(); err != nil {
		panic("i18n: " + err.Error())
	}
	state.Store(newState(detect()))
}

func loadCatalogs() error {
	entries, err := localeFS.ReadDir("locales")
	if err != nil {
		return err
	}
	catalogs = make(map[string]*catalog)
	var codes []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		code := strings.TrimSuffix(e.Name(), ".json")
		data, err := localeFS.ReadFile(path.Join("locales", e.Name()))
		if err != nil {
			return err
		}
		var messages map[string]string
		if err := json.Unmarshal(data, &messages); err != nil {
			return fmt.Errorf("parse %s: %w", e.Name(), err)
		}
		name := messages[metaName]
		if name == "" {
			name = code
		}
		fallback := messages[metaFallback]
		if fallback == "" {
			fallback = BaseLanguage
		}
		catalogs[code] = &catalog{code: code, name: name, fallback: fallback, messages: messages}
		codes = append(codes, code)
	}
	if _, ok := catalogs[BaseLanguage]; !ok {
		return fmt.Errorf("missing base language %s", BaseLanguage)
	}
	if _, ok := catalogs[DefaultLanguage]; !ok {
		return fmt.Errorf("missing default language %s", DefaultLanguage)
	}
	sort.Strings(codes)
	ordered := []string{DefaultLanguage}
	for _, c := range codes {
		if c != DefaultLanguage {
			ordered = append(ordered, c)
		}
	}
	for _, c := range ordered {
		if cat, ok := catalogs[c]; ok {
			languages = append(languages, Language{Code: cat.code, Name: cat.name})
		}
	}
	return nil
}

func newState(code string) *langState {
	cat, ok := catalogs[code]
	if !ok {
		cat = catalogs[DefaultLanguage]
	}
	st := &langState{code: cat.code, messages: cat.messages}
	if fb, ok := catalogs[cat.fallback]; ok && fb.code != cat.code {
		st.fallback = fb.messages
	}
	return st
}

// Init 按偏好重新初始化语言，返回实际生效的语言代码。
// pref 为空时按系统语言自动检测；MAGO_LANG 始终优先。
func Init(pref string) string {
	code := detect()
	if p := strings.TrimSpace(pref); p != "" && strings.TrimSpace(os.Getenv(EnvLanguage)) == "" {
		code = match(p)
	}
	state.Store(newState(code))
	return Current()
}

// SetLanguage 运行时切换语言（不影响 MAGO_LANG 的优先级），返回是否成功。
// 只接受已注册语言或其常见别名（zh / en_US.UTF-8 等），未知语言返回 false。
func SetLanguage(code string) bool {
	resolved, ok := resolveAlias(code)
	if !ok {
		return false
	}
	state.Store(newState(resolved))
	return true
}

// Current 返回当前语言代码。
func Current() string {
	return state.Load().(*langState).code
}

// Languages 返回全部可用语言（默认语言在首位）。
func Languages() []Language {
	out := make([]Language, len(languages))
	copy(out, languages)
	return out
}

// T 返回 key 对应的本地化文本；args 存在时用 fmt.Sprintf 格式化。
func T(key string, args ...any) string {
	st := state.Load().(*langState)
	msg, ok := st.messages[key]
	if !ok && st.fallback != nil {
		msg, ok = st.fallback[key]
	}
	if !ok {
		base := catalogs[BaseLanguage]
		if base != nil && base.code != st.code {
			msg, ok = base.messages[key]
		}
	}
	if !ok {
		missing.Store(key, struct{}{})
		msg = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(msg, args...)
	}
	return msg
}

// Lookup 返回 key 的文本及是否存在（不触发缺失记录，也不回退到 key 本身）。
func Lookup(key string) (string, bool) {
	st := state.Load().(*langState)
	if msg, ok := st.messages[key]; ok {
		return msg, true
	}
	if st.fallback != nil {
		if msg, ok := st.fallback[key]; ok {
			return msg, true
		}
	}
	if base := catalogs[BaseLanguage]; base != nil {
		if msg, ok := base.messages[key]; ok {
			return msg, true
		}
	}
	return "", false
}

// Status 把内部状态值（downloading/completed/paused）转成显示文本。
func Status(v string) string {
	if v == "" {
		return T("status.unknown")
	}
	key := "status." + v
	if _, ok := Lookup(key); ok {
		return T(key)
	}
	return v
}

// Error 返回一个本地化的、不带包装的错误。
func Error(key string, args ...any) error {
	return errors.New(T(key, args...))
}

// Errorf 返回本地化错误，并把 err 以 ": %w" 追加，保证 errors.Is 可用。
// 模板中不要写 %w。
func Errorf(key string, err error, args ...any) error {
	return fmt.Errorf("%s: %w", T(key, args...), err)
}

// MissingKeys 返回运行时遇到过的缺失 key，便于补全翻译与排查。
func MissingKeys() []string {
	var out []string
	missing.Range(func(k, _ any) bool {
		out = append(out, k.(string))
		return true
	})
	sort.Strings(out)
	return out
}

// detect 按优先级推断应使用的语言代码。
func detect() string {
	if v := strings.TrimSpace(os.Getenv(EnvLanguage)); v != "" {
		return match(v)
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LC_CTYPE"} {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			continue
		}
		// C / POSIX 是中性的 locale，不表达用户语言；跳过它继续用系统区域 API，
		// 否则中文 Windows 下的终端（LANG=C.UTF-8）会被误判成英文。
		lower := strings.ToLower(v)
		if lower == "c" || lower == "posix" || strings.HasPrefix(lower, "c.") || strings.HasPrefix(lower, "posix.") {
			continue
		}
		return match(v)
	}
	if v := systemLocale(); v != "" {
		return match(v)
	}
	return DefaultLanguage
}

// resolveAlias 把 "zh_CN.UTF-8" / "zh-Hans" / "zh" 等写法映射到已注册语言代码。
func resolveAlias(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", false
	}
	if i := strings.IndexAny(v, ".@"); i >= 0 {
		v = v[:i]
	}
	v = strings.ReplaceAll(v, "_", "-")
	if _, ok := catalogs[v]; ok {
		return v, true
	}
	lang := strings.ToLower(v)
	if i := strings.Index(lang, "-"); i >= 0 {
		lang = lang[:i]
	}
	for _, l := range languages {
		if strings.EqualFold(strings.SplitN(l.Code, "-", 2)[0], lang) {
			return l.Code, true
		}
	}
	switch lang {
	case "c", "posix":
		return BaseLanguage, true
	}
	return "", false
}

// match 在 resolveAlias 失败时退回默认语言（用于自动检测，不用于显式切换）。
func match(v string) string {
	if code, ok := resolveAlias(v); ok {
		return code
	}
	return DefaultLanguage
}
