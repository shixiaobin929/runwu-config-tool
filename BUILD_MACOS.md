# 润物AI 配置工具 - macOS 构建说明

## GitHub Actions 自动构建

项目已配置 GitHub Actions，每次推送到 main/master 分支时会自动在 macOS 环境构建。

### 构建配置

- **平台**: macOS (macos-latest runner)
- **Go 版本**: 1.26.0
- **Node 版本**: 20
- **Wails 版本**: v2.17.1
- **构建命令**: `wails build -platform darwin/universal -skipbindings`

### 使用步骤

1. **创建 GitHub 仓库**（如果还没有）
2. **推送代码到 GitHub**:
   ```bash
   git remote add origin https://github.com/你的用户名/仓库名.git
   git branch -M main
   git push -u origin main
   ```
3. **查看构建结果**: 
   - 访问仓库的 Actions 标签页
   - 点击最新的 workflow run
   - 构建完成后，下载 "macos-build" artifact

### 本地 macOS 构建

如果有 macOS 环境，可以本地构建：

```bash
# 安装依赖
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
cd frontend && npm install && cd ..

# 构建
wails build -platform darwin/universal

# 产物在 build/bin/runwu-newbie.app
```

### 云 macOS 测试方案

#### 方案 1: GitHub Actions（免费）
- ✅ 每月 2000 分钟免费（macOS 消耗 10 倍，实际 200 分钟）
- ✅ 无需注册其他服务
- ❌ 只能验证编译，无法交互测试

#### 方案 2: MacStadium 免费试用
- ✅ 真实 macOS 环境，可交互测试
- ✅ 通常有 7-30 天免费试用
- ❌ 需要信用卡验证
- 价格: 试用后约 $79/月（按小时计费更便宜）

#### 方案 3: AWS EC2 Mac 实例
- ✅ 按需使用，用多少付多少
- ❌ 最低租用 24 小时（约 $24）
- 适合: 偶尔测试

#### 方案 4: 云 Mac 服务
- **MacinCloud**: $20-30/月，共享资源
- **Flow**: $5-10/月，适合自动化构建
- 适合: 长期需要 macOS 构建

### 下一步建议

1. ✅ GitHub Actions 已配置，推送代码即可验证编译
2. 如编译通过，可考虑 MacStadium 免费试用做实机测试
3. 确认无误后，根据使用频率选择长期方案

## Windows 构建（现有）

现有的 Windows 构建流程不变：

```bash
tools\build.cmd https://www.runwuai.com
```
