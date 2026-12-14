package clients

// 新版 DSH 的密钥存储：~/.dsh/.credentials.yaml（dsh-credentials-local）。
//
// DSH 解析 apiKeyEnv 引用（我们用 RUNWU_API_KEY）时，先查这个文件的 refs，再查 DSH 启动时的环境变量。
// 所以只要文件里有 RUNWU_API_KEY（比如曾在 DSH 设置页给润物AI 填过密钥），
// 只改环境变量就不生效，DSH 会一直用旧密钥（换账号、重新生成密钥后都会出问题）。
// 因此 profile 架构的 DSH 同时写这里；文件由 DSH 热重载，写完立即生效，不用重启。
//
// 文件格式（version: 1，refs 按环境变量名存密钥值，records 存插件凭据）：
//   version: 1
//   refs:
//     RUNWU_API_KEY: sk-…
// 只改 refs.RUNWU_API_KEY 一项，其余内容（注释、其它密钥、records、未知键）原样保留；
// 文件含密钥，内容和值都不写日志。

import (
	"bytes"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// DSHCredentialsPath ~/.dsh/.credentials.yaml
func (m *Manager) DSHCredentialsPath() string { return m.homeJoin(".dsh", ".credentials.yaml") }

// errCredLayout 凭据文件是我们不认识的形态（如没有 version 的旧扁平格式），不碰它。
var errCredLayout = fmtErr("DSH 凭据文件格式不认识")

// setDSHCredentialDoc 在凭据文档里设置 refs[name]=value。纯函数，便于测试。
// 空文档新建 version: 1；根不是映射、或是没有 version 的旧扁平格式时返回 errCredLayout。
func setDSHCredentialDoc(data []byte, name, value string) ([]byte, error) {
	var doc yaml.Node
	if len(bytes.TrimSpace(data)) > 0 {
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, fmtErr("DSH 凭据文件格式不对，没有改动它")
		}
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		mapSet(root, "version", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "1"})
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}
	}
	root := doc.Content[0]
	if doc.Kind != yaml.DocumentNode || root.Kind != yaml.MappingNode || mapLookup(root, "version") == nil {
		return nil, errCredLayout
	}
	refs := mapGet(root, "refs", yaml.MappingNode)
	if cur := mapLookup(refs, name); cur != nil && cur.Kind == yaml.ScalarNode {
		cur.Value, cur.Tag, cur.Style = value, "!!str", 0 // 原位改值，保留它上方的注释
	} else {
		mapSet(refs, name, scalar(value))
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	_ = enc.Close()
	return buf.Bytes(), nil
}

// readDSHCredential 取凭据文件里 refs[name]；没有返回 ok=false。
func readDSHCredential(data []byte, name string) (string, bool) {
	var doc struct {
		Refs map[string]string `yaml:"refs"`
	}
	if yaml.Unmarshal(data, &doc) != nil {
		return "", false
	}
	v, ok := doc.Refs[name]
	return v, ok && v != "" // DSH 规则：空值视为不存在
}

// setDSHCredential 写 ~/.dsh/.credentials.yaml 的 refs[name]。
// 文件是不认识的旧格式时跳过（返回 nil）：旧格式里没有本工具的条目，环境变量仍会生效。
func (m *Manager) setDSHCredential(name, value string) error {
	p := m.DSHCredentialsPath()
	data, err := osReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return fmtErr("读取 DSH 凭据文件失败：%v", err)
	}
	out, err := setDSHCredentialDoc(data, name, value)
	if err == errCredLayout {
		return nil
	}
	if err != nil {
		return err
	}
	return writeFileAtomic(p, out, 0o600)
}

// dshKeyInUse DSH 实际会用的润物AI 密钥：凭据文件优先，其次环境变量。
func (m *Manager) dshKeyInUse() string {
	if data, err := osReadFile(m.DSHCredentialsPath()); err == nil {
		if v, ok := readDSHCredential(data, "RUNWU_API_KEY"); ok {
			return v
		}
	}
	return getEnvVar("RUNWU_API_KEY")
}

// writeFileAtomic 先写同目录临时文件再改名替换，DSH 的文件监视不会读到写了一半的内容。
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".runwu-tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
