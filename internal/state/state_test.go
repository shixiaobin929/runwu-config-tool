package state

import (
	"testing"
)

func TestPasswordRule(t *testing.T) {
	// 规则：手机号后 8 位（确定性，不随日期变化，换机重输手机号即可登录）
	if got := MakePassword("13812345678"); got != "12345678" {
		t.Fatalf("MakePassword(13812345678) = %q, want 12345678", got)
	}
	// 过短手机号：原样返回，不 panic
	if got := MakePassword("123"); got != "123" {
		t.Fatalf("MakePassword(123) = %q, want 123", got)
	}
}

func TestNormalizePhone(t *testing.T) {
	cases := map[string]string{
		"13312345678":    "13312345678",
		"133 1234 5678":  "13312345678",
		"133-1234-5678":  "13312345678",
		"+8613312345678": "13312345678",
		"8613312345678":  "13312345678",
		"":               "",
		"abc":            "",
	}
	for in, want := range cases {
		if got := NormalizePhone(in); got != want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidPhone(t *testing.T) {
	cases := map[string]bool{
		"13312345678":  true,
		"19900000001":  true,
		"1234567890a":  false,
		"23312345678":  false,
		"1331234567":   false,
		"133123456789": false,
		"":             false,
	}
	for p, want := range cases {
		if ValidPhone(p) != want {
			t.Errorf("ValidPhone(%q) = %v, want %v", p, !want, want)
		}
	}
}

func TestMask(t *testing.T) {
	if Mask("13312345678") != "133****5678" {
		t.Errorf("Mask = %q", Mask("13312345678"))
	}
}

func TestSaveLoadServer(t *testing.T) {
	// 测试内重定向状态目录，不污染真实 %APPDATA%
	dirOverride = t.TempDir()
	defer func() { dirOverride = "" }()

	if got := LoadServer(); got != "" {
		t.Errorf("初始 LoadServer 应为空, got %q", got)
	}
	if err := SaveServer("https://www.runwuai.com/"); err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if got := LoadServer(); got != "https://www.runwuai.com/" {
		t.Errorf("LoadServer = %q", got)
	}
	// 覆盖写
	if err := SaveServer("https://new.example.com"); err != nil {
		t.Fatalf("SaveServer(2): %v", err)
	}
	if got := LoadServer(); got != "https://new.example.com" {
		t.Errorf("覆盖后 LoadServer = %q", got)
	}
}

func TestSaveLoad(t *testing.T) {
	// 测试内重定向状态目录，不污染真实 %APPDATA%
	dirOverride = t.TempDir()
	defer func() { dirOverride = "" }()
	s := &State{Phone: "19900000099", Password: "56785678", UID: "999", SK: "sk-test"}
	if err := Save(s); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got := Load("19900000099")
	if got == nil {
		t.Fatal("Load 返回 nil")
	}
	if got.Password != "56785678" || got.UID != "999" {
		t.Errorf("回读不一致: %+v", got)
	}
	if Load("19900000088") != nil {
		t.Error("不存在的凭据应返回 nil")
	}
	if LoadCurrent() != "" {
		t.Log("current.json 未写，LoadCurrent 应为空")
	}
	if err := SaveCurrent("19900000099"); err != nil {
		t.Fatalf("SaveCurrent: %v", err)
	}
	if LoadCurrent() != "19900000099" {
		t.Errorf("LoadCurrent = %q", LoadCurrent())
	}
}
