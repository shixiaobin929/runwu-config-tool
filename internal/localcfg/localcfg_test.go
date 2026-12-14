package localcfg

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

var supported = []string{"wb", "dsh"}

func writeCfg(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadOK(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, `{"client":"wb","server":"https://api.example.com/"}`)
	r := Load(filepath.Join(dir, "x.exe"), supported, nil)
	if !r.OK || r.Client != "wb" || r.Server != "https://api.example.com" {
		t.Fatalf("got %+v", r)
	}
}

func TestLoadBOMAndCase(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, "\xEF\xBB\xBF{\"client\":\" DSH \"}")
	r := Load(filepath.Join(dir, "x.exe"), supported, nil)
	if !r.OK || r.Client != "dsh" || r.Server != "" {
		t.Fatalf("got %+v", r)
	}
}

func TestLoadFailures(t *testing.T) {
	cases := []struct {
		name, content, reason string
		write                 bool
	}{
		{"missing", "", ReasonMissing, false},
		{"broken json", `{"client":"wb"`, ReasonInvalid, true},
		{"no client", `{"server":"https://a.com"}`, ReasonBadClient, true},
		{"unknown client", `{"client":"zcode"}`, ReasonBadClient, true},
		{"bad server scheme", `{"client":"wb","server":"ftp://a.com"}`, ReasonInvalid, true},
		{"server with space", `{"client":"wb","server":"https://a .com"}`, ReasonInvalid, true},
		{"server no host", `{"client":"wb","server":"https://"}`, ReasonInvalid, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if c.write {
				writeCfg(t, dir, c.content)
			}
			r := Load(filepath.Join(dir, "x.exe"), supported, nil)
			if r.OK || r.Reason != c.reason {
				t.Fatalf("want reason %s, got %+v", c.reason, r)
			}
		})
	}
}

func TestInArchive(t *testing.T) {
	tmp := filepath.Join(string(filepath.Separator)+"users", "a", "temp")
	cases := []struct {
		path string
		want bool
	}{
		{filepath.Join(tmp, "Temp1_润物AI.zip", "a.exe"), true},
		{filepath.Join(tmp, "7zO1234", "a.exe"), true},
		{filepath.Join(string(filepath.Separator)+"dl", "润物AI配置工具.ZIP", "a.exe"), true},
		{filepath.Join(string(filepath.Separator)+"desktop", "润物AI", "a.exe"), false},
		{tmp + "x" + string(filepath.Separator) + "a.exe", false}, // 前缀相同但不是子目录
	}
	for _, c := range cases {
		if got := InArchive(c.path, []string{"", tmp}); got != c.want {
			t.Errorf("InArchive(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestServerCandidates(t *testing.T) {
	builtin := []string{"https://www.runwuai.com"}
	if got := ServerCandidates("https://new.example.com/", "https://old.example.com", builtin); !reflect.DeepEqual(got, []string{"https://new.example.com"}) {
		t.Errorf("配置文件有 server 时只用它，got %v", got)
	}
	if got := ServerCandidates("", "https://old.example.com/", builtin); !reflect.DeepEqual(got, []string{"https://old.example.com", "https://www.runwuai.com"}) {
		t.Errorf("got %v", got)
	}
	if got := ServerCandidates("", "https://www.runwuai.com", builtin); !reflect.DeepEqual(got, []string{"https://www.runwuai.com"}) {
		t.Errorf("去重失败 got %v", got)
	}
	if got := ServerCandidates("", "", builtin); !reflect.DeepEqual(got, builtin) {
		t.Errorf("got %v", got)
	}
}
