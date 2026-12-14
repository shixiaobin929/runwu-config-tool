// Package state 管理本机凭据文件 <APPDATA>\润物AI\state\<手机号>.json。
//
// 目录选择：两颗 exe（WorkBuddy 版 / DSH 版）可能被下载到不同文件夹，
// 凭据若存在 exe 旁边，换一个版本 exe 就「丢失」账号 → 走注册撞"已存在"死路。
// 统一放 %APPDATA%\润物AI\state 后，两版共用一套账号。
//
// 兼容：旧版（含 PowerShell 版）把 .state 放 exe 同目录。Load 时若新目录没有、
// 旧目录有，会自动迁移（复制）到新目录后再返回，用户无感。
package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// State 凭据。
type State struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
	UID      string `json:"uid"`
	SK       string `json:"sk"`
	// AccessToken 登录拿到的访问令牌。下次先用它调接口，失效了才重新登录：
	// 服务器对登录按 IP 限频，每次打开工具都登录一次很容易被限（HTTP 429）。
	AccessToken string `json:"accessToken,omitempty"`
	Updated     string `json:"updated"` // yyyy-MM-dd HH:mm:ss
}

// dirOverride 供测试覆盖状态目录（默认空 = 用 %APPDATA%）。
var dirOverride string

// Dir 返回状态目录：%APPDATA%\润物AI\state（创建失败返回 exe 旁 .state 兜底）。
func Dir() string {
	if dirOverride != "" {
		return dirOverride
	}
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		return filepath.Join(appdata, "润物AI", "state")
	}
	// 无 APPDATA（极少见）：退回旧位置，保证能用
	return legacyDir()
}

// legacyDir 旧版状态目录（exe 同目录 .state\），仅迁移用。
func legacyDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), ".state")
}

// path 凭据文件路径。
func path(phone string) string {
	return filepath.Join(Dir(), phone+".json")
}

// Load 读取凭据；新目录没有时尝试旧目录并迁移。不存在或解析失败返回 nil（不报错）。
func Load(phone string) *State {
	b, err := os.ReadFile(path(phone))
	if err != nil {
		// 新目录没有 → 找旧目录，找到就迁移过来
		if lg := legacyDir(); lg != "" {
			ob, oerr := os.ReadFile(filepath.Join(lg, phone+".json"))
			if oerr == nil && json.Valid(ob) {
				var s State
				if json.Unmarshal(ob, &s) == nil && s.Phone == phone {
					_ = Save(&s) // 迁移到新目录（失败不影响本次读取）
					return &s
				}
			}
		}
		return nil
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil
	}
	return &s
}

// Save 写入凭据（UTF-8 无 BOM）。
// 合并保护：新状态缺 SK / UID / 密码时保留旧值——流程早期（登录后、建令牌前）的
// 覆盖写不得弄丢之前存过的密钥，否则欢迎页密钥/模型会显示为空。
func Save(s *State) error {
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	if old := loadRaw(path(s.Phone)); old != nil {
		if s.SK == "" && old.SK != "" {
			s.SK = old.SK
		}
		if s.UID == "" && old.UID != "" {
			s.UID = old.UID
		}
		if s.Password == "" && old.Password != "" {
			s.Password = old.Password
		}
		if s.AccessToken == "" && old.AccessToken != "" && s.Password == old.Password {
			s.AccessToken = old.AccessToken
		}
	}
	s.Updated = time.Now().Format("2006-01-02 15:04:05")
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path(s.Phone), b, 0o644)
}

// loadRaw 读取原始凭据（不做迁移），仅用于 Save 的合并保护。
func loadRaw(p string) *State {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil
	}
	return &s
}

// MakePassword 密码规则：手机号后 8 位（确定性，不随日期变化）。
// 换电脑 / 重装后重新输入同一手机号即可自动登录，无需再找客服重置。
// 旧规则（后 4 位 + 当天 MMDD）只影响旧注册；本机存过旧密码的凭据会自动迁移沿用。
func MakePassword(phone string) string {
	if len(phone) >= 8 {
		return phone[len(phone)-8:]
	}
	return phone
}

// CurrentPath 当前账号指针文件（current.json）。
func CurrentPath() string {
	return filepath.Join(Dir(), "current.json")
}

// ---- 服务器地址记忆 ----

// SaveServer 记录最近一次成功连通的服务器基地址（server.json）。
// 下次启动优先探测它，再退回内置候选；换服务器后老用户也能最快连上新地址。
func SaveServer(server string) error {
	if server = strings.TrimSpace(server); server == "" {
		return nil
	}
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]string{"server": server})
	return os.WriteFile(filepath.Join(Dir(), "server.json"), b, 0o644)
}

// LoadServer 读取上次连通的服务器；没有返回空串。
func LoadServer() string {
	b, err := os.ReadFile(filepath.Join(Dir(), "server.json"))
	if err != nil {
		return ""
	}
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		return ""
	}
	return strings.TrimSpace(m["server"])
}

// legacyCurrentPath 旧版指针文件。
func legacyCurrentPath() string {
	if lg := legacyDir(); lg != "" {
		return filepath.Join(lg, "current.json")
	}
	return ""
}

// SaveCurrent 记录最近一次使用的账号，供下次打开自动登录。
func SaveCurrent(phone string) error {
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]string{"phone": phone})
	return os.WriteFile(CurrentPath(), b, 0o644)
}

// LoadCurrent 读取当前账号；没有返回空串。新目录没有时读旧目录并迁移。
func LoadCurrent() string {
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			return ""
		}
		var m map[string]string
		if err := json.Unmarshal(b, &m); err != nil {
			return ""
		}
		return m["phone"]
	}
	if phone := read(CurrentPath()); phone != "" {
		return phone
	}
	if lcp := legacyCurrentPath(); lcp != "" {
		if phone := read(lcp); phone != "" {
			_ = SaveCurrent(phone) // 迁移
			return phone
		}
	}
	return ""
}

// NormalizePhone 规整手机号输入：去掉空格 / 横线 / +86、86 前缀，只留数字。
func NormalizePhone(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) > 11 && strings.HasPrefix(s, "86") {
		s = s[len(s)-11:]
	}
	return s
}

// ValidPhone 手机号校验：1 开头的 11 位数字。
func ValidPhone(phone string) bool {
	if len(phone) != 11 {
		return false
	}
	if phone[0] != '1' {
		return false
	}
	for i := 0; i < 11; i++ {
		if phone[i] < '0' || phone[i] > '9' {
			return false
		}
	}
	return true
}

// Mask 手机号掩码：133****5201。
func Mask(phone string) string {
	if len(phone) != 11 {
		return phone
	}
	return phone[:3] + "****" + phone[7:]
}
