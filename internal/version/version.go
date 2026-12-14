// Package version 版本信息。
//
// v0.3 起两个分发包共用同一颗 exe：客户端不再在构建时注入，
// 而是启动时由 exe 同目录的「润物AI配置.json」决定（见 internal/localcfg），main 读到后写入 ClientID。
package version

// AppVersion 应用版本号。
// v0.3.0：一颗 exe + 配置文件决定版本与服务器；界面重做（每页一个主按钮、联系客服入口）；
// 复购只兑换不重写配置 + 配置体检；客户端安装拆成独立步骤并前移到兑换之后。
const AppVersion = "0.3.0"

// ClientID 本包服务的客户端：wb | dsh。启动时由配置文件填充；读不到配置时为空串。
var ClientID = ""

// BuildLabel 构建渠道标记，便于客服排查（可由 -ldflags 覆盖，默认 release）。
var BuildLabel = "release"

// Supported 本版支持的客户端（ZCode 暂不提供）。
var Supported = []string{"wb", "dsh"}

// IsSupported 判断取值是否合法。
func IsSupported(id string) bool {
	for _, v := range Supported {
		if v == id {
			return true
		}
	}
	return false
}
