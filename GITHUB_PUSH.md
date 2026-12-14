# GitHub 推送指南

## ✅ 已完成
- Git 仓库已初始化
- 所有文件已提交（commit b99e6fc）
- Git 用户配置已设置

## 📝 下一步操作

### 1. 在 GitHub 创建新仓库

访问：https://github.com/new

填写信息：
- **Repository name**: `runwu-config-tool`（或你想要的名字）
- **Description**: 润物AI 配置工具 - 一键配置 WorkBuddy/DSH
- **Visibility**: Private（推荐）或 Public
- ⚠️ **不要**勾选 "Add a README file"、".gitignore" 或 "license"（已有这些文件）

### 2. 推送代码到 GitHub

创建仓库后，GitHub 会显示推送命令。在项目目录执行：

```bash
# 切换到项目目录
cd "D:\Work\润物AI\配置工具"

# 添加远程仓库（替换为你的实际 GitHub 用户名和仓库名）
git remote add origin https://github.com/你的用户名/runwu-config-tool.git

# 重命名分支为 main（如果需要）
git branch -M main

# 推送代码
git push -u origin main
```

### 3. 查看构建结果

推送成功后：

1. 访问你的仓库页面
2. 点击顶部的 **Actions** 标签
3. 等待构建完成（约 5-10 分钟）
4. 构建成功后，点击 workflow run，下载 **macos-build** artifact

## 🔐 认证方式

GitHub 已不支持密码认证，需要使用以下方式之一：

### 方式 1: Personal Access Token（推荐）

1. 访问：https://github.com/settings/tokens
2. 点击 "Generate new token" → "Generate new token (classic)"
3. 勾选 `repo` 权限
4. 生成后复制 token（只显示一次！）
5. 推送时用 token 代替密码

### 方式 2: GitHub CLI

```bash
# 安装 GitHub CLI
winget install GitHub.cli

# 认证
gh auth login

# 推送
git push -u origin main
```

### 方式 3: SSH Key

如果你已配置 SSH key，使用 SSH URL：
```bash
git remote add origin git@github.com:你的用户名/runwu-config-tool.git
```

## 📊 构建状态

推送后，GitHub Actions 会：
- ✅ 在 macOS 环境安装 Go 1.26.0
- ✅ 安装 Node.js 20
- ✅ 安装 Wails CLI v2.17.1
- ✅ 编译 macOS universal 二进制（Intel + Apple Silicon）
- ✅ 上传构建产物

## ⚠️ 注意事项

1. **首次构建可能较慢**（需要下载依赖）
2. **构建失败不用担心**，可以查看日志找出原因
3. **私有仓库免费**，GitHub 每月提供 2000 分钟 Actions 时间（macOS 消耗 10 倍，实际 200 分钟）

## 🐛 常见问题

### Q: 推送时要求输入密码
A: 使用 Personal Access Token 或 GitHub CLI 认证

### Q: 构建失败怎么办
A: 点击失败的 workflow run，查看具体错误日志

### Q: 在哪里下载构建产物
A: Actions → 点击成功的 workflow run → 下方 Artifacts 区域

## 📞 需要帮助？

如果遇到问题，可以：
1. 查看 Actions 页面的构建日志
2. 检查 `BUILD_MACOS.md` 中的详细说明
3. 参考 GitHub Actions 官方文档
