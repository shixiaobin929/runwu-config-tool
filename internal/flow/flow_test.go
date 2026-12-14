package flow

import (
	"testing"

	"runwu-newbie-gui/internal/clients"
)

// TestModeValues 模式常量必须与 app.go / 前端约定一致。
func TestModeValues(t *testing.T) {
	if ModeNew != "new" {
		t.Errorf("ModeNew = %q", ModeNew)
	}
	if ModeRedeemAgain != "redeemagain" {
		t.Errorf("ModeRedeemAgain = %q", ModeRedeemAgain)
	}
	if ModeFixConfig != "fixconfig" {
		t.Errorf("ModeFixConfig = %q", ModeFixConfig)
	}
}

// TestClientIDRequired 未注入客户端时应明确报错，而不是静默走 wb。
func TestClientIDRequired(t *testing.T) {
	d := &Deps{ClientID: ""}
	_, err := Run(d, ModeNew, "CODE", "13333305203")
	if err == nil {
		t.Fatal("应因未指定客户端而报错")
	}
}

// TestEmptyCodeRejected 空兑换码在连服务器前就应拒绝（fixconfig 除外）。
func TestEmptyCodeRejected(t *testing.T) {
	d := &Deps{ClientID: clients.WB, Em: &fakeEmitter{}}
	_, err := Run(d, ModeNew, "  ", "13333305203")
	if err == nil {
		t.Fatal("空兑换码应报错")
	}
	_, err = Run(d, ModeRedeemAgain, "", "13333305203")
	if err == nil {
		t.Fatal("再次兑换空码应报错")
	}
}

// TestFixConfigNeedsNoCode 只修复配置模式不需要兑换码：应通过校验进入后续步骤。
// （后续会因 fake 依赖停在连接服务器，这里只断言不是"兑换码不能为空"错误。）
func TestFixConfigNeedsNoCode(t *testing.T) {
	d := &Deps{ClientID: clients.WB, Em: &fakeEmitter{}}
	_, err := Run(d, ModeFixConfig, "", "13333305203")
	if err == nil {
		t.Fatal("fake 依赖下应停在连接服务器")
	}
	if err.Error() == "兑换码不能为空" {
		t.Fatalf("fixconfig 不应要求兑换码：%v", err)
	}
}

// TestInvalidPhoneRejected 手机号格式不对应拒绝。
func TestInvalidPhoneRejected(t *testing.T) {
	d := &Deps{ClientID: clients.WB, Em: &fakeEmitter{}}
	_, err := Run(d, ModeNew, "CODE", "12345")
	if err == nil {
		t.Fatal("非法手机号应报错")
	}
}

// TestNormalizeCode 兑换码原样提交：只去空白，大小写、横线、其它字符都不动。
func TestNormalizeCode(t *testing.T) {
	cases := map[string]string{
		"abcd1234":     "abcd1234",
		" abcd1234 \n": "abcd1234",
		"ABCD　1234":    "ABCD1234", // 全角空格
		"aB-cd_12":     "aB-cd_12",
		"":             "",
	}
	for in, want := range cases {
		if got := normalizeCode(in); got != want {
			t.Errorf("normalizeCode(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestFilterRecommended 白名单过滤：大小写不敏感、保序、全过滤光返回空（由调用方回退全量）。
func TestFilterRecommended(t *testing.T) {
	models := []string{"deepseek-v4.1-flash-1017", "glm-5.3-flash", "other-model"}
	got := filterRecommended(models, []string{"GLM-5.3-FLASH", "deepseek-v4.1-flash-1017"})
	if len(got) != 2 || got[0] != "glm-5.3-flash" || got[1] != "deepseek-v4.1-flash-1017" { // 按白名单顺序，第一个为默认
		t.Fatalf("filterRecommended = %v", got)
	}
	if got := filterRecommended(models, []string{"no-such"}); got != nil {
		t.Fatalf("全部过滤光应返回空切片，got %v", got)
	}
	if got := filterRecommended(models, nil); got != nil {
		t.Fatalf("空白名单应返回空切片，got %v", got)
	}
}

// TestAlreadyRegistered 注册被拒时识别"手机号已存在"类错误。
func TestAlreadyRegistered(t *testing.T) {
	for _, msg := range []string{"", "用户名已存在", "该手机号已注册", "username already exists"} {
		if !alreadyRegistered(msg) {
			t.Errorf("alreadyRegistered(%q) 应为 true", msg)
		}
	}
	for _, msg := range []string{"密码强度不足", "服务器内部错误"} {
		if alreadyRegistered(msg) {
			t.Errorf("alreadyRegistered(%q) 应为 false", msg)
		}
	}
}

// fakeEmitter 记录事件，验证错误路径不会漏发；RequestPassword 默认取消（返回空）。
type fakeEmitter struct {
	steps    []int
	sts      []string
	errs     []string
	kinds    []string
	states   []string
	askedPW  []string
	pwAnswer string // 预设密码答复（空 = 取消）
	credited []bool
}

func (f *fakeEmitter) Step(step int, st string, detail string) {
	f.steps = append(f.steps, step)
	f.sts = append(f.sts, st)
}
func (f *fakeEmitter) ClientState(txt, chip, chipKind string)     { f.states = append(f.states, txt) }
func (f *fakeEmitter) DownloadProgress(pct float64, label string) {}
func (f *fakeEmitter) Error(e ErrInfo) {
	f.errs = append(f.errs, e.Title)
	f.kinds = append(f.kinds, e.Kind)
	f.credited = append(f.credited, e.Credited)
}
func (f *fakeEmitter) Log(line string)                                        {}
func (f *fakeEmitter) Done(kind string, amountUSD float64, clientName string) {}
func (f *fakeEmitter) ConfirmRunning(name string) bool                        { return false }
func (f *fakeEmitter) RequestPassword(reason, maskedPhone string) string {
	f.askedPW = append(f.askedPW, reason)
	return f.pwAnswer
}
