// Package localcfg 读取 exe 同目录的「润物AI配置.json」，决定本包配置哪个客户端、连哪台服务器。
//
// 版本只认本包（设计文档 v0.3 §4.2）：不按文件名、不按本机已装客户端推断，也不让用户选。
// 读不到配置（缺失 / JSON 损坏 / client 不认识 / server 非法）一律判失败，界面显示「请先解压」页。
package localcfg

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// FileName 配置文件名（随 zip 分发，放在 exe 旁边）。
const FileName = "润物AI配置.json"

// 读取失败原因（前端据此选文案；诊断信息原样输出）。
const (
	ReasonMissing   = "missing"   // 文件不存在
	ReasonInvalid   = "invalid"   // JSON 损坏 / server 不合法
	ReasonBadClient = "badclient" // client 缺失或取值不认识
)

// file 配置文件结构。
type file struct {
	Client string `json:"client"`
	Server string `json:"server"`
}

// Result 读取与判定结果。
type Result struct {
	OK        bool   // 配置可用
	Client    string // wb / dsh（OK 时有值）
	Server    string // 配置文件指定的服务器（可空；已去尾斜杠）
	Reason    string // 失败原因（OK=false 时有值）
	Detail    string // 失败细节（给诊断信息看）
	Path      string // 配置文件完整路径
	ExeDir    string // exe 所在目录
	InArchive bool   // 看起来是在压缩包里直接打开的
}

// Load 按 exe 路径读取同目录配置文件。supported 为允许的 client 取值（version.Supported）。
// tempDirs 为临时目录候选（%TEMP% / %TMP% 等），用于判断"在压缩包里直接打开"。
func Load(exePath string, supported []string, tempDirs []string) Result {
	dir := filepath.Dir(exePath)
	r := Result{
		ExeDir:    dir,
		Path:      filepath.Join(dir, FileName),
		InArchive: InArchive(exePath, tempDirs),
	}
	data, err := os.ReadFile(r.Path)
	if err != nil {
		r.Reason = ReasonMissing
		if !errors.Is(err, os.ErrNotExist) {
			r.Reason = ReasonInvalid
		}
		r.Detail = err.Error()
		return r
	}
	f, perr := Parse(data)
	if perr != nil {
		r.Reason, r.Detail = reasonOf(perr), perr.Error()
		return r
	}
	if !contains(supported, f.Client) {
		r.Reason, r.Detail = ReasonBadClient, "client 取值不认识："+f.Client
		return r
	}
	r.OK, r.Client, r.Server = true, f.Client, f.Server
	return r
}

// errBadClient / errInvalid 区分失败原因。
var (
	errBadClient = errors.New("client 缺失")
	errInvalid   = errors.New("配置文件格式不对")
)

func reasonOf(err error) string {
	if errors.Is(err, errBadClient) {
		return ReasonBadClient
	}
	return ReasonInvalid
}

// Parse 解析配置内容：容忍 UTF-8 BOM（记事本另存常带）、client 大小写与空白；
// server 去首尾空白与尾斜杠，必须是 http(s) 开头且不含空白，否则整体判无效（宁可停下也不连错服务器）。
func Parse(data []byte) (file, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return file{}, errors.Join(errInvalid, err)
	}
	f.Client = strings.ToLower(strings.TrimSpace(f.Client))
	if f.Client == "" {
		return file{}, errBadClient
	}
	if s := strings.TrimSpace(f.Server); s != "" {
		n := NormalizeServer(s)
		if n == "" {
			return file{}, errors.Join(errInvalid, errors.New("server 地址不合法："+s))
		}
		f.Server = n
	} else {
		f.Server = ""
	}
	return f, nil
}

// NormalizeServer 去首尾空白与尾斜杠；含内部空白或非 http(s) 开头返回空串。
func NormalizeServer(u string) string {
	u = strings.TrimSpace(u)
	if u == "" || strings.ContainsAny(u, " \t\r\n") {
		return ""
	}
	lu := strings.ToLower(u)
	if !strings.HasPrefix(lu, "http://") && !strings.HasPrefix(lu, "https://") {
		return ""
	}
	u = strings.TrimRight(u, "/")
	if i := strings.Index(u, "://"); i < 0 || len(u) <= i+3 {
		return ""
	}
	return u
}

// InArchive 判断 exe 是否是从压缩包里直接双击打开的：
// Windows 自带 / 360 压缩 / 好压 / 7-Zip / Bandizip 都会把 exe 解到临时目录再运行，
// 所以 exe 在临时目录下，或路径里带 ".zip"，就按"在压缩包里打开"处理。
func InArchive(exePath string, tempDirs []string) bool {
	p := strings.ToLower(filepath.Clean(exePath))
	if strings.Contains(p, ".zip") {
		return true
	}
	for _, t := range tempDirs {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		t = strings.ToLower(filepath.Clean(t))
		if strings.HasPrefix(p, t+string(filepath.Separator)) {
			return true
		}
	}
	// 环境变量取不到时的兜底：常见的用户临时目录形态
	return strings.Contains(p, `\appdata\local\temp\`)
}

// TempDirs 当前环境的临时目录候选。
func TempDirs() []string {
	return []string{os.Getenv("TEMP"), os.Getenv("TMP"), os.TempDir()}
}

// ServerCandidates 服务器候选顺序（设计文档 §4.3）：
// 配置文件有 server 时只用它；否则 本机上次连通记录 → 内置地址。去空去重，保持顺序。
func ServerCandidates(cfgServer, saved string, builtin []string) []string {
	if s := NormalizeServer(cfgServer); s != "" {
		return []string{s}
	}
	var out []string
	seen := map[string]bool{}
	for _, s := range append([]string{saved}, builtin...) {
		s = NormalizeServer(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
