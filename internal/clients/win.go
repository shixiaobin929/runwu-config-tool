//go:build windows

package clients

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

type registryHive uintptr

const (
	hkcu registryHive = 0x80000001 // HKEY_CURRENT_USER
	hklm registryHive = 0x80000002 // HKEY_LOCAL_MACHINE
)

const (
	keyQueryValue       = 0x0001
	keySetValue         = 0x0002
	keyEnumerateSubKeys = 0x0008
	keyRead             = 0x20019
)

type hkey uintptr

var (
	modadvapi32         = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyEx    = modadvapi32.NewProc("RegOpenKeyExW")
	procRegCloseKey     = modadvapi32.NewProc("RegCloseKey")
	procRegQueryValueEx = modadvapi32.NewProc("RegQueryValueExW")
	procRegEnumKeyExW   = modadvapi32.NewProc("RegEnumKeyExW")

	moduser32                    = syscall.NewLazyDLL("user32.dll")
	procSendMessageTimeout       = moduser32.NewProc("SendMessageTimeoutW")
	procEnumWindows              = moduser32.NewProc("EnumWindows")
	procIsWindowVisible          = moduser32.NewProc("IsWindowVisible")
	procGetWindowThreadProcessId = moduser32.NewProc("GetWindowThreadProcessId")

	modkernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procCreateToolhelp32Snapshot = modkernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW          = modkernel32.NewProc("Process32FirstW")
	procProcess32NextW           = modkernel32.NewProc("Process32NextW")
	procCloseHandle              = modkernel32.NewProc("CloseHandle")
)

func regOpen(hive registryHive, path string) (hkey, error) {
	return regOpenWithAccess(hive, path, keyRead)
}

func regOpenWithAccess(hive registryHive, path string, access uint32) (hkey, error) {
	var k hkey
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	r, _, _ := procRegOpenKeyEx.Call(uintptr(hive), uintptr(unsafe.Pointer(p)), 0, uintptr(access), uintptr(unsafe.Pointer(&k)))
	if r != 0 {
		return 0, fmtErr("RegOpenKeyEx %s: %d", path, r)
	}
	return k, nil
}

func regGetString(hive registryHive, path, name string) (string, error) {
	k, err := regOpen(hive, path)
	if err != nil {
		return "", err
	}
	defer procRegCloseKey.Call(uintptr(k))
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", err
	}
	var buf [1024]uint16
	var size uint32 = uint32(len(buf))
	var typ uint32
	r, _, _ := procRegQueryValueEx.Call(uintptr(k), uintptr(unsafe.Pointer(np)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r != 0 || typ != syscall.REG_SZ {
		return "", fmtErr("not found")
	}
	return strings.TrimRight(syscall.UTF16ToString(buf[:size]), "\x00"), nil
}

func regSubKeys(hive registryHive, path string) ([]string, error) {
	k, err := regOpen(hive, path)
	if err != nil {
		return nil, err
	}
	defer procRegCloseKey.Call(uintptr(k))
	var out []string
	for i := 0; ; i++ {
		var buf [512]uint16
		size := uint32(len(buf))
		r, _, _ := procRegEnumKeyExW.Call(uintptr(k), uintptr(i), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, 0, 0, 0)
		if r != 0 {
			break
		}
		out = append(out, syscall.UTF16ToString(buf[:size]))
	}
	return out, nil
}

// hiddenCmd 构造不弹控制台黑窗的命令。GUI 程序（本工具）调用 tasklist / taskkill
// 这类控制台程序时，不设 HideWindow 每次都会闪一个黑框——轮询场景尤其明显。
func hiddenCmd(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}

// tasklistHas 用 tasklist 查进程是否存在（进程名可带或不带 .exe）。
func tasklistHas(name string) bool {
	exe := name
	if !strings.HasSuffix(strings.ToLower(exe), ".exe") {
		exe = name + ".exe"
	}
	cmd := hiddenCmd("tasklist", "/FI", "IMAGENAME eq "+exe, "/NH")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	// 匹配到进程时输出行包含镜像名；无匹配时是 "INFO: ..."（中英文均不含 .exe 行首名）
	return strings.Contains(strings.ToLower(string(out)), strings.ToLower(exe))
}

// procPIDs 列出进程名对应的 PID（进程名可带或不带 .exe）。
func procPIDs(name string) []uint32 {
	exe := name
	if !strings.HasSuffix(strings.ToLower(exe), ".exe") {
		exe = name + ".exe"
	}
	cmd := hiddenCmd("tasklist", "/FI", "IMAGENAME eq "+exe, "/FO", "CSV", "/NH")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var pids []uint32
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.Contains(strings.ToLower(line), strings.ToLower(exe)) {
			continue
		}
		// CSV 行："Name","PID","Session",...
		parts := strings.Split(line, "\",\"")
		if len(parts) < 2 {
			continue
		}
		pidStr := strings.Trim(parts[1], "\" ")
		if v, perr := strconv.ParseUint(pidStr, 10, 32); perr == nil && v > 0 {
			pids = append(pids, uint32(v))
		}
	}
	return pids
}

// pidHasVisibleWindow 判断 PID 是否拥有可见的顶层窗口。
func pidHasVisibleWindow(pid uint32) bool {
	found := false
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var wpid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if wpid == pid && vis != 0 {
			found = true
			return 0 // 停止枚举
		}
		return 1 // 继续
	})
	procEnumWindows.Call(cb, 0)
	return found
}

// processEntry32W 与 PROCESSENTRY32W（x64）布局一致。
type processEntry32W struct {
	dwSize              uint32
	cntUsage            uint32
	th32ProcessID       uint32
	th32DefaultHeapID   uint64
	th32ModuleID        uint32
	cntThreads          uint32
	th32ParentProcessID uint32
	pcPriClassBase      int32
	dwFlags             uint32
	szExeFile           [260]uint16
}

// procLiveZombie 按线程数区分目标进程名的「活进程」与「僵尸残留」：
//   - live：存在 cntThreads > 0 的实例（真正在跑，可能是进程本体）；
//   - zombie：存在 cntThreads == 0 的实例（已终止，只剩进程表空壳——无窗口、无线程、
//     不锁文件，taskkill 报拒绝访问且永远杀不掉，重启或句柄持有方退出后自动消失）。
func procLiveZombie(names []string) (live, zombie bool) {
	want := make(map[string]bool, len(names))
	for _, n := range names {
		n = strings.ToLower(n)
		want[n] = true
		want[n+".exe"] = true
	}
	snap, _, _ := procCreateToolhelp32Snapshot.Call(0x2 /*TH32CS_SNAPPROCESS*/, 0)
	if snap == 0 || snap == ^uintptr(0) {
		return live, zombie // 枚举失败按保守处理：调用方回退到 IsRunning
	}
	defer procCloseHandle.Call(snap)
	var e processEntry32W
	e.dwSize = uint32(unsafe.Sizeof(e))
	r, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&e)))
	for r != 0 {
		if want[strings.ToLower(syscall.UTF16ToString(e.szExeFile[:]))] {
			if e.cntThreads > 0 {
				live = true
			} else {
				zombie = true
			}
		}
		r, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&e)))
	}
	return live, zombie
}

// LiveRunning 进程名列表里是否有「活」实例（线程数>0）。
// 已终止的僵尸残留不算运行——它们弹不出窗口也锁不了文件，守卫应当放行。
func LiveRunning(names ...string) bool {
	l, _ := procLiveZombie(names)
	return l
}

// ZombieRunning 是否存在已终止的僵尸残留（仅用于日志提示）。
func ZombieRunning(names ...string) bool {
	_, z := procLiveZombie(names)
	return z
}

// VisibleRunning 进程在跑且拥有可见窗口（真·正在使用中，而非后台残留）。
func VisibleRunning(names ...string) bool {
	for _, n := range names {
		for _, pid := range procPIDs(n) {
			if pidHasVisibleWindow(pid) {
				return true
			}
		}
	}
	return false
}

// KillProcesses 强制结束进程名列表对应的所有进程（含子进程树）。
func KillProcesses(names ...string) error {
	var first error
	for _, n := range names {
		exe := n
		if !strings.HasSuffix(strings.ToLower(exe), ".exe") {
			exe = n + ".exe"
		}
		if err := hiddenCmd("taskkill", "/F", "/T", "/IM", exe).Run(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// setEnvVarUser 写用户级环境变量（HKCU\Environment）并广播 WM_SETTINGCHANGE。
func setEnvVarUser(name, value string) error {
	// 写值需要 KEY_SET_VALUE
	k, err := regOpenWithAccess(hkcu, `Environment`, keyRead|keySetValue)
	if err != nil {
		return fmtErr("无权限写入环境变量，请以管理员身份运行本工具")
	}
	defer procRegCloseKey.Call(uintptr(k))
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	vp, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		return err
	}
	// RegSetValueExW
	proc := modadvapi32.NewProc("RegSetValueExW")
	r, _, _ := proc.Call(uintptr(k), uintptr(unsafe.Pointer(np)), 0, syscall.REG_SZ, uintptr(unsafe.Pointer(vp)), uintptr((len(value)+1)*2))
	if r != 0 {
		return fmtErr("RegSetValueEx %s: %d", name, r)
	}
	broadcastEnvChange()
	// 本进程也更新：工具里点「打开 DSH」启动的子进程继承本进程环境，不更新就会拿到旧密钥
	_ = os.Setenv(name, value)
	return nil
}

func broadcastEnvChange() {
	hwnd := uintptr(0)
	msg := uintptr(0x001A) // WM_SETTINGCHANGE
	sp, _ := syscall.UTF16PtrFromString("Environment")
	procSendMessageTimeout.Call(hwnd, msg, 0, uintptr(unsafe.Pointer(sp)), 0x0002 /*SMTO_ABORTIFHUNG*/, 1000, 0)
}

// execStart 分离启动 exe。
func execStart(exe, dir string) error {
	cmd := exec.Command(exe)
	if dir != "" {
		cmd.Dir = dir
	}
	return cmd.Start()
}

// homeDirOf 供沙盒测试使用。
func homeDirOf(m *Manager, parts ...string) string {
	return m.homeJoin(parts...)
}

var _ = filepath.Join // 保持导入
