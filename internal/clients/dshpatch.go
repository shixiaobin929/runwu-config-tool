package clients

// 新版 DSH（Cordis 架构）的配置写入：~/.dsh/profiles/desktop/cordis.patch.yml。
//
// 新版 DSH 真正读取的是 profile 的 patch 文件（顶层是 Loader patch 条目数组，每条按 id 覆盖插件配置）。
// 旧做法写 ~/.dsh/settings.yaml，要等 DSH 下次启动导入一次（导入后改名为 settings.yaml.imported），
// 期间体检读不到、用户在 DSH 界面改的内容也看不到。现在只要 profile 目录存在就直接改 patch：
//   - 只动两处：llm-pi-ai 条目里的 providers.runwu、agent-default-model 条目；
//     用户自己加的其它提供商（如 myapi）、其它插件条目、注释、!!js 表达式原样保留；
//   - 用 yaml.v3 的节点树读写，键顺序、引号风格尽量保持；
//   - 写前整体备份 .runwu-bak；文件不是 YAML 数组时拒绝写入，不冒险覆盖。
// profile 目录不存在（老版 DSH）时仍写 settings.yaml，见 dsh.go。

import (
	"bytes"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// dshProfile 桌面版 DSH 使用的 profile 名。
const dshProfile = "desktop"

// DSHProfilePatchPath ~/.dsh/profiles/desktop/cordis.patch.yml
func (m *Manager) DSHProfilePatchPath() string {
	return m.homeJoin(".dsh", "profiles", dshProfile, "cordis.patch.yml")
}

// dshUsesProfile 本机 DSH 是否为 profile 架构（profiles/desktop 目录存在）。
func (m *Manager) dshUsesProfile() bool {
	st, err := os.Stat(m.homeJoin(".dsh", "profiles", dshProfile))
	return err == nil && st.IsDir()
}

// dshModel / dshProvider 写入 patch 的 runwu 提供商（字段顺序即输出顺序）。
type dshModel struct {
	ID            string   `yaml:"id"`
	Name          string   `yaml:"name"`
	ContextWindow int      `yaml:"contextWindow"`
	Input         []string `yaml:"input"`
}

type dshProvider struct {
	DisplayName string     `yaml:"displayName"`
	APIKeyEnv   string     `yaml:"apiKeyEnv"`
	API         string     `yaml:"api"`
	BaseURL     string     `yaml:"baseURL"`
	Models      []dshModel `yaml:"models"`
}

func dshInputList() []string {
	if ModelImageInput {
		return []string{"text", "image"}
	}
	return []string{"text"}
}

// configureDSHProfile 改 profile patch，并清掉 settings.yaml 里残留的 runwu 段
// （否则 DSH 下次启动会把旧内容再导入一次，盖掉这次写的）。
func (m *Manager) configureDSHProfile(baseURL, apiType, sk string, models []string) error {
	path := m.DSHProfilePatchPath()
	if err := setEnvVar("RUNWU_API_KEY", sk); err != nil {
		return fmtErr("写入环境变量失败：%v", err)
	}
	// DSH 先用凭据文件里的密钥、再用环境变量：只改环境变量的话，换账号后 DSH 还会用旧密钥
	if err := m.setDSHCredential("RUNWU_API_KEY", sk); err != nil {
		return err
	}
	data, err := osReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	out, err := patchDSHProfile(data, baseURL, apiType, models)
	if err != nil {
		return err
	}
	if err := BackupFile(path); err != nil {
		return err
	}
	if err := WriteTextNoBOM(path, string(out)); err != nil {
		return err
	}
	return m.stripPendingSettingsYAML()
}

// stripPendingSettingsYAML settings.yaml 还没被 DSH 导入时，摘掉其中本工具写的 runwu 内容。
func (m *Manager) stripPendingSettingsYAML() error {
	p := m.DSHSettingsPath()
	data, err := osReadFile(p)
	if err != nil {
		return nil
	}
	lines := splitLines(string(data))
	kept := stripRunwu(lines)
	if len(kept) == len(lines) {
		return nil
	}
	if err := BackupFile(p); err != nil {
		return err
	}
	return WriteTextNoBOM(p, strings.Join(kept, "\r\n"))
}

// patchDSHProfile 在 patch 文档里设置 llm-pi-ai.providers.runwu 与 agent-default-model。纯函数，便于测试。
// 默认模型：用户已选的是 runwu 下仍存在的模型就保留，否则设为 runwu 的第一个模型。
func patchDSHProfile(data []byte, baseURL, apiType string, models []string) ([]byte, error) {
	if len(models) == 0 {
		return nil, fmtErr("没有可写入的模型")
	}
	var doc yaml.Node
	if len(bytes.TrimSpace(data)) > 0 {
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, fmtErr("DSH 配置文件格式不对，没有改动它：%v", err)
		}
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.SequenceNode, Tag: "!!seq"}}}
	}
	if doc.Kind != yaml.DocumentNode || doc.Content[0].Kind != yaml.SequenceNode {
		return nil, fmtErr("DSH 配置文件不是条目列表，没有改动它")
	}
	root := doc.Content[0]

	// llm-pi-ai.providers.runwu
	llm := findEntry(root, "llm-pi-ai", "@deepseek-ai/dsh-llm-pi-ai")
	cfg := mapGet(llm, "config", yaml.MappingNode)
	provs := mapGet(cfg, "providers", yaml.MappingNode)
	p := dshProvider{DisplayName: "润物AI", APIKeyEnv: "RUNWU_API_KEY", API: apiType, BaseURL: baseURL}
	for _, id := range models {
		p.Models = append(p.Models, dshModel{ID: id, Name: id, ContextWindow: ModelContextWindow, Input: dshInputList()})
	}
	var pn yaml.Node
	if err := pn.Encode(p); err != nil {
		return nil, err
	}
	mapSet(provs, "runwu", &pn)

	// agent-default-model
	adm := findEntry(root, "agent-default-model", "@deepseek-ai/dsh-agent-default-model")
	acfg := mapGet(adm, "config", yaml.MappingNode)
	model := models[0]
	if v := mapScalar(acfg, "provider"); v == "runwu" {
		if cur := mapScalar(acfg, "model"); contains(models, cur) {
			model = cur
		}
	}
	mapSet(acfg, "provider", scalar("runwu"))
	mapSet(acfg, "model", scalar(model))

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	_ = enc.Close()
	return buf.Bytes(), nil
}

// readDSHProfileRunwu 从 patch 读出 runwu 提供商与默认模型（体检用）。found=false 表示没有 runwu。
func readDSHProfileRunwu(data []byte) (baseURL string, models []string, capsOK, found bool, err error) {
	var doc yaml.Node
	if err = yaml.Unmarshal(data, &doc); err != nil {
		return
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.SequenceNode {
		return
	}
	var llm *yaml.Node
	for _, e := range doc.Content[0].Content {
		if e.Kind == yaml.MappingNode && mapScalar(e, "id") == "llm-pi-ai" {
			llm = e
		}
	}
	if llm == nil {
		return
	}
	cfg := mapLookup(llm, "config")
	provs := mapLookup(cfg, "providers")
	rn := mapLookup(provs, "runwu")
	if rn == nil {
		return
	}
	var p struct {
		BaseURL string `yaml:"baseURL"`
		Models  []struct {
			ID            string   `yaml:"id"`
			ContextWindow int      `yaml:"contextWindow"`
			Input         []string `yaml:"input"`
		} `yaml:"models"`
	}
	if err = rn.Decode(&p); err != nil {
		return
	}
	found = true
	baseURL = p.BaseURL
	capsOK = len(p.Models) > 0
	for _, mm := range p.Models {
		models = append(models, mm.ID)
		hasImg := false
		for _, in := range mm.Input {
			if in == "image" {
				hasImg = true
			}
		}
		if mm.ContextWindow != ModelContextWindow || hasImg != ModelImageInput {
			capsOK = false
		}
	}
	return
}

// checkDSHProfile 用 profile patch 做体检。默认模型不参与比较：用户在 DSH 里改了默认模型不算配置坏了。
func (m *Manager) checkDSHProfile(baseURL, sk string, models []string) string {
	data, err := osReadFile(m.DSHProfilePatchPath())
	if err != nil {
		if os.IsNotExist(err) {
			return CheckMissing
		}
		return CheckUnknown
	}
	gotURL, gotModels, capsOK, found, perr := readDSHProfileRunwu(data)
	if perr != nil {
		return CheckUnknown
	}
	if !found {
		return CheckMissing
	}
	if gotURL != baseURL || m.dshKeyInUse() != sk || !capsOK {
		return CheckMismatch
	}
	if models != nil && !sameList(gotModels, models) {
		return CheckMismatch
	}
	return CheckOK
}

// ---- yaml 节点小工具 ----

// findEntry 在条目数组里按 id 找条目；没有就追加一条 {config:{}, id, name}。
func findEntry(root *yaml.Node, id, name string) *yaml.Node {
	for _, e := range root.Content {
		if e.Kind == yaml.MappingNode && mapScalar(e, "id") == id {
			return e
		}
	}
	e := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	mapSet(e, "config", &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"})
	mapSet(e, "id", scalar(id))
	mapSet(e, "name", scalar(name))
	root.Content = append(root.Content, e)
	return e
}

// mapLookup 取映射里 key 对应的值节点；没有返回 nil。
func mapLookup(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// mapGet 取映射里 key 对应的值；不存在或类型不对（如 null）就换成空的 kind 节点。
func mapGet(n *yaml.Node, key string, kind yaml.Kind) *yaml.Node {
	if v := mapLookup(n, key); v != nil && v.Kind == kind {
		return v
	}
	tag := "!!map"
	if kind == yaml.SequenceNode {
		tag = "!!seq"
	}
	v := &yaml.Node{Kind: kind, Tag: tag}
	mapSet(n, key, v)
	return v
}

// mapSet 设置映射里 key 的值（已有则原位替换，保持键顺序）。
func mapSet(n *yaml.Node, key string, v *yaml.Node) {
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			n.Content[i+1] = v
			return
		}
	}
	n.Content = append(n.Content, scalar(key), v)
}

func mapScalar(n *yaml.Node, key string) string {
	if v := mapLookup(n, key); v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}

func scalar(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
