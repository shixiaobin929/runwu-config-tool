package installer

import "testing"

// 下载的安装包保留官方文件名（取下载地址最后一段）。
func TestOfficialFileName(t *testing.T) {
	cases := map[string]string{
		"https://download.deepseek.com/desktop/dsh-latest-windows-x64.exe":                                                             "dsh-latest-windows-x64.exe",
		"https://download.codebuddy.cn/workbuddy/saas/win32-x64-user/WorkBuddy-win32-x64-user-5.11.3.43806934-ecace0f7.exe?src_fp=d03": "WorkBuddy-win32-x64-user-5.11.3.43806934-ecace0f7.exe",
		"https://a.com/dl/%E5%AE%89%E8%A3%85%E5%8C%85.exe":                                                                             "安装包.exe",
		"https://a.com/download?id=3": "wb-setup.exe",
		"https://a.com/":              "wb-setup.exe",
		"not a url":                   "wb-setup.exe",
		"https://a.com/x.zip":         "wb-setup.exe",
	}
	for in, want := range cases {
		if got := OfficialFileName(in, "wb"); got != want {
			t.Errorf("OfficialFileName(%q) = %q, want %q", in, got, want)
		}
	}
}
