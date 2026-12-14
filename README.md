# 润物AI 配置工具 v0.3

设计见 `设计文档-v0.3.md`。v0.3 起两个分发包共用同一颗 exe，版本和服务器由 exe 同目录的 `润物AI配置.json` 决定：

```json
{"client":"wb","server":"https://www.runwuai.com"}
```

`client` 必填（`wb` / `dsh`）；`server` 可选，有值时只连它。读不到配置文件时界面只显示「请先解压」页。

构建与打包（Windows）：`tools\build.cmd https://www.runwuai.com`。脚本只跑一次 `wails build`，再由 `tools\package.ps1` 生成
`dist\润物AI配置工具-WorkBuddy版（请先解压）.zip` 和 DSH 版，并比对两颗 exe 的 SHA256。
SmartScreen 引导图放在 `tools\assets\打不开先看这张图.png`，缺图时打包只警告。

以下为 v0.2 的历史说明，构建方式已过时。

---

# 润物AI 配置工具 · 新用户版

仅面向**新用户**的自动配置工具：打开 exe 直接进兑换配置页，填兑换码 + 手机号，点一次按钮，
自动完成「注册 → 兑换 → 配置客户端 → 打开客户端」。

由完整版 v0.1.0（已封存于 `封存\完整版-v0.1.0-20261204\`）分叉而来，独立维护。

## 两个版本（同一个代码库，构建期注入）

| 版本 | 产物 | 注入 | 说明 |
|---|---|---|---|
| WorkBuddy 版 | `润物AI-配置工具-WorkBuddy版.exe` | `ClientID=wb` | 固定配置 WorkBuddy |
| DSH 版 | `润物AI-配置工具-DSH版.exe` | `ClientID=dsh` | 固定配置 DeepSeek Harness |

ZCode 暂不提供（源码保留在 `internal/clients/zcode_disabled.go.txt`，未接线）。`version.Supported = ["wb","dsh"]` 是白名单。

## 构建

环境要求（新电脑首次）：Go ≥ 1.26（对齐 go.mod）、Node ≥ 18、Wails CLI v2
（`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`，与 go.mod 版本一致）、目标机装 WebView2 Runtime（Win11 自带）。
Go 依赖首次构建时自动下载（国内建议 `go env -w GOPROXY=https://goproxy.cn,direct`）；
`frontend\node_modules` 已随包带上，缺了就 `npm --prefix frontend install` 补。

双击 `tools\build-wb.cmd` / `tools\build-dsh.cmd`（内部调 `wails build` 并注入 ClientID），
产物保存在 **`build\release\`**：`runwu-config-WorkBuddy.exe` / `runwu-config-DSH.exe`，两颗互不影响。

手动构建等价命令：

```powershell
# 先构建前端（wails build 会自己跑一次，但改了前端后可先单独确认）
npm --prefix frontend install
npm --prefix frontend run build

# 两颗 exe（注意别加 -clean：它会清空 build\bin，把另一颗一起删掉）
wails build -ldflags "-X runwu-newbie-gui/internal/version.ClientID=wb -X runwu-newbie-gui/internal/version.BuildLabel=wb"
wails build -ldflags "-X runwu-newbie-gui/internal/version.ClientID=dsh -X runwu-newbie-gui/internal/version.BuildLabel=dsh"
```

## 密码与账号规则（v0.2.1 起）

- **密码 = 手机号后 8 位**（确定性规则，换机重输手机号即可登录），不再随机生成。
- 正常流程全程无需输密码；**自动登录 / 自动注册失败时弹窗让用户手动输入**（最多 3 次，取消即中止且不消耗兑换码）。
- 账号 / 密钥**登录即落盘**（步骤 2 / 4 各提前保存一次），后续任何一步失败都不丢凭据。
- 登录成功后先检查客户端是否在运行，**再消耗兑换码**；写配置前再查一次。
- **兑换码按用户输入原样提交**（只去空格/横线等复制杂质，不转大小写）——服务器端兑换码查找区分大小写
  （实测 new-api + SQLite，大写查不到报「Redemption failed」）；兑换失败时自动换大小写形态各重试一次。
- **兑换报错先复核余额再定失败（v0.2.3）**：429 限流自动退避重试（3s/6s 两轮，网关纯文本与业务 JSON 两种形态都覆盖）；
  重试后仍报错会用兑换前后余额差复核——服务端已扣码到账的按成功继续，不再出现「提示兑换失败、额度却已更新」（问题清单 #3）。
- 「只修复配置」模式（`fixconfig`）：兑换成功但配置写入失败时，重新登录并只重写客户端配置，**不消耗兑换码**。错误面板对应按钮一键进入。

## 新用户版新增能力

| 能力 | 入口 |
|---|---|
| 欢迎回来页（老用户直达） | 本机已登录兑换过 → 打开 exe 直接显示账号 / 余额 / 已用 / 密钥 / 模型 / 客户端状态；「再次兑换」只填一个兑换码（自动用本机账号登录）；「换一个手机号」走新用户表单 |
| 手动输入密码兜底（flow:needpw 弹窗） | 自动登录失败时自动弹出 |
| 只修复配置（不消耗兑换码） | 错误面板按钮 / 兑换码为空时无法进入（本就不需要） |
| 保存账号信息到桌面 | 完成页「我的账号」→ 💾 保存到桌面（不含明文密码与密钥） |
| 还原客户端配置 | 完成页「我的账号」→ 还原（恢复 `.runwu-bak` 备份） |
| 查看使用日志 | 完成页按钮（浏览器打开 `{server}/console`） |
| 关窗保护 | 任务执行中点 ✕ 弹确认框，防误关 |
| 后台残留进程自动清理 | 客户端只剩无窗口后台进程（托盘/僵尸）时自动结束并记日志，不再弹「请先关闭客户端」打断；有可见窗口才弹确认。**已终止的僵尸残留（0 线程，taskkill 报拒绝访问且永远杀不掉）直接忽略放行**，僵尸不算运行 |
| WebView2 缺失兜底 | 启动失败弹原生 MessageBox 并打开官方下载页 |
| 推荐模型白名单 | 远端配置 `RecommendedModels`，过滤写入客户端的模型列表（全过滤光回退全量） |
| **服务器地址远程化（v0.2.2）** | 后台「API地址」页加一条路由为「服务地址」（含"服务地址/服务器地址"字样均可）的条目（值 = 新服务器 URL），已发版 exe 下次启动自动切换，**换服务器不再需要改代码发版**；本机记住最后连通地址（`server.json`）。两台服务器**互不兜底**：老用户固定旧服务器（旧版 exe 内置旧 IP），新用户固定最新域名 |
| **公告条（v0.2.2）** | 后台「公告」设置（`/api/notice`）远程下发到工具首页顶部，可关闭（按内容记忆，改公告会重新弹出）；改公告免发版 |

## 分发（SmartScreen / 杀软拦截）

exe 未签名，买家从资源管理器双击会触发 SmartScreen「Windows 已保护你的电脑」，且每次启动都弹。
`build\release\` 里的两颗 exe 各自随附一个**启动器 cmd**（`启动-WorkBuddy版.cmd` / `启动-DSH版.cmd`）：
SmartScreen 只检查资源管理器直接双击的启动，由 cmd `start` 拉起的进程不触发。分发包 = exe + 对应启动器放同一目录。

注意：启动器内容**必须纯 ASCII + CRLF**（`tools\launch-wb.cmd` / `launch-dsh.cmd`，构建脚本会自动复制为
`start-WorkBuddy.cmd` / `start-DSH.cmd`）。`启动-*.cmd` 是 `start-*.cmd` 的改名副本——这一步不能写进 .cmd
构建脚本（会引入中文破坏 ASCII 规则），重新构建后打包分发前用资源管理器复制改名一次即可。

- 帮助弹窗 FAQ 已写明三种解法（启动器 / 右键属性解除锁定 / 仍要运行）
- **正式解法是代码签名**：Azure Trusted Signing（约 $9.99/月，微软云签名，直接有信誉）或 OV/EV 证书；签名后所有拦截（含火绒误报）都会大幅减少
- 实测：构建刚完成几秒内立即双击，可能被 Defender 首次扫描吞掉（表现为「没反应」），过一两秒再双击即可

## 与完整版的差异

| | 完整版 v0.1.0 | 新用户版 |
|---|---|---|
| 首页 | 新用户 / 已有账号二选一 | **直接进兑换配置页** |
| 流程 | 兑换并配置 / 只兑换 / 只配置 | **只有兑换并配置** |
| 客户端 | 用户选（DSH/ZCode/WorkBuddy） | **版本固定，不可选** |
| 布局 | 侧边栏 5 页 | **单窗口 3 步向导** |
| 控制台 | 内嵌 iframe + 本地代理 | **系统浏览器打开** |
| 再次兑换 | — | **手机号锁定，用本机密码自动验证** |

复用未改：`internal/api`、`internal/state`、`internal/installer`、`internal/remoteconfig`、`internal/clients`（仅移除 ZCode 分支）。

## 关键实现点

- `internal/version/version.go`：`ClientID` / `BuildLabel` 是 `-ldflags -X` 注入点
- `app.StartFlow(mode, code, phone)`：`mode` 为 `new` / `redeemagain` / `fixconfig`
- `app.LaunchClient / app.WaitClientWindow`：打开客户端后轮询可见窗口（最长 45 秒）；
  前端「打开」按钮随即变「启动中…」，窗口真出现才提示成功——首次启动约 10 秒的黑盒等待不再让人反复点击
- `app.GetSavedAccount()`：欢迎回来页数据（账号 / 实时余额 / 已用 / 密钥 / 模型 / 上次配置时间 / 客户端状态），
  本机无凭据返回 `authed:false`（走新用户表单）；离线时 `online:false`（余额显示「—」不误报 $0）
- `app.GetResult()`：完成页数据（到账额度、余额、已使用、sk、模型列表、模式；**不含密码**，密码规则即手机号后 8 位）
- **额度展示与 new-api 控制台完全一致**：`GetAppInfo().display` 透传 `/api/status` 的
  `quota_display_type / custom_currency_symbol / custom_currency_exchange_rate / usd_exchange_rate / quota_per_unit`；
  后端只给原始 quota（`balanceQuota / usedQuota / amountQuota`），前端 `main.js` 的 `fmtQuota()` 一处格式化
  （公式照搬 new-api `useCurrencyFormatters.f()`：`quota / quotaPerUnit × exchangeRate`，符号后一个空格，≥1 最多 2 位小数、<1 最多 4 位，整数不带小数点，自动千分位）。
  当前线上的 CUSTOM 规则渲染为 `TOKEN- 10` 这种形态；商家改符号 / 汇率后工具自动跟随，**不要在前端写死 `$`**。
  后端进度文案只给占位符 `{amount:<quota>}`，由前端 `fillAmount()` 替换。
- `internal/flow/flow.go`：7 步流程，成功返回 `*Result`；失败通过 `flow:error` 事件带结构化 `kind`
  （net / auth / exists / register / code / token / models / install / av / config / cancel），前端按 kind 选面板与按钮
- 进度页节点**按模式渲染**（`main.js` 的 `STEP_DEFS`，不在 HTML 里写死）：
  | 模式 | 显示的节点（括号内为后端 step） |
  |---|---|
  | `new` 新用户 | 连接(1) → 注册/登录(2) → 兑换(3) → 创建令牌(4) → 获取模型(5) → 配置客户端(6) → 保存账号(7) |
  | `redeemagain` 老用户再次兑换 | 连接(1) → 登录(2) → 兑换(3) → 完成(7)；后端 4~6 步（令牌/模型/写配置）**照常执行但不展示** |
  | `fixconfig` 只修复配置 | 连接(1) → 登录(2) → 创建令牌(4) → 获取模型(5) → 配置客户端(6) |
  后端 step 号经 `stepRMap` 换算成显示行；错误面板也按同一映射挂到对应行（不在列表里的 step 挂到兑换行下）。
  修改节点只需改 `STEP_DEFS`，后端 `flow.go` 的 step 号不要动。
- `app.RequestPassword / PasswordAnswer`：密码弹窗的阻塞问答（channel + 10 分钟超时）
- `internal/clients/win.go`：`LiveRunning`/`ZombieRunning`（Toolhelp32 快照按线程数区分活进程与已终止残留）、
  `VisibleRunning`（EnumWindows 判有无可见窗口）+ `KillProcesses`（taskkill /F /T）；
  守卫逻辑见 `flow.IsRunningGuard`——僵尸放行、无窗口活残留自动结束、有窗口才弹确认。
  所有 `tasklist` / `taskkill` 调用走 `hiddenCmd`（`SysProcAttr.HideWindow`）——GUI 进程轮询控制台程序时不闪黑窗
- `internal/clients/dsh.go`：`~/.dsh/settings.yaml` 按行级合并（stripRunwu → merge），只动 runwu 相关块，用户已有配置逐字节保留、重跑幂等
- `internal/clients/workbuddy.go`：`~/.workbuddy/models.json` 数组合并；损坏 JSON 先存 `.runwu-invalid` 再重写
- `main.go`：WebView2 启动失败时 user32 MessageBoxW 提示 + shell32 打开官方运行时下载页

## 换服务器 SOP（v0.2.2 起）

客户端实际连接的服务器由 **远程配置「服务地址」条目** 决定，不再写死在代码里：

1. 当前服务器的后台（「控制台内容 → API地址」）维护一条：
   路由 = `服务地址`（含"服务地址/服务器地址"字样即可），URL = 最新服务器基地址（http/https，不带尾斜杠）。
2. 已发版 exe 启动时的引导顺序：本机上次连通记录（`%APPDATA%\润物AI\state\server.json`）→
   内置最新域名（构建时 `api.DefaultServer`）。
   连上后读它的「服务地址」，指向别处且可达就整体切换（注册/兑换/写进客户端的 baseURL/console 全跟随），并重新记忆。
3. **换服务器操作 = 只改后台条目**。回滚同理：把条目 URL 改回旧地址即可。
4. **两台服务器互不兜底**（2026-12 与商家确认的策略）：老用户不动，继续用旧版 exe（内置旧 IP）连旧服务器；
   新用户发新版 exe（内置新域名）。新版 exe 不回退历史 IP，避免新用户误注册到旧机器。
   新域名故障 = 新用户暂时连不上，修复域名或临时发版即可。
5. 自查方法：浏览器打开 `{服务器}/api/status`，`api_info` 数组里能看到「服务地址」条目即生效。

后台各契约条目（改名工具就找不到）：

| 路由（名称含即可） | 值 | 作用 |
|---|---|---|
| `DSH安装包` | 安装包直链 | DSH 版自动下载安装 |
| `WorkBuddy安装包` | 安装包直链 | WorkBuddy 版自动下载安装 |
| `服务地址` | 服务器基地址 | 客户端实际连接的服务器（换服务器免发版） |
| `推荐模型` | 模型 id 列表（逗号/顿号分隔） | 只写白名单内模型，第一个为默认 |
| （FAQ）问题含 `客服` | 答案文案 | 错误面板/联系客服话术 |
| （公告设置） | 公告文本 | 工具首页顶部公告条（`/api/notice`） |

## 已知问题

**WebView2 在部分环境无法创建控制器**（`error creating controller with 8000ffff`）。
现已加原生弹窗兜底：提示原因并打开 WebView2 官方下载页；目标用户机器遇到时，安装/修复
Microsoft Edge WebView2 Runtime 即可。

## 目录

```
runwu-newbie-gui\
  main.go                窗口尺寸/标题
  app.go                 Wails 绑定层
  internal\version\      构建期注入
  internal\flow\         7 步流程（含单测）
  internal\clients\      DSH / WorkBuddy 配置写入
  internal\api\          new-api 客户端（含多候选连通探测 Probe）
  internal\state\        本机凭据（含 server.json 上次连通服务器）
  internal\installer\    下载 + 静默安装
  internal\remoteconfig\ 安装包地址 / 服务器地址 / 客服话术
  frontend\              单窗口前端（index.html + src/main.js + src/style.css）
```
