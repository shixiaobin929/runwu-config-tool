# 在 PowerShell 中执行以下命令来清理 git 锁文件

# 1. 删除锁文件
Remove-Item -Path "D:\Work\润物AI\配置工具\.git\HEAD.lock" -Force -ErrorAction SilentlyContinue
Remove-Item -Path "D:\Work\润物AI\配置工具\.git\index.lock" -Force -ErrorAction SilentlyContinue
Remove-Item -Path "D:\Work\润物AI\配置工具\.git\refs\heads\*.lock" -Force -ErrorAction SilentlyContinue
Remove-Item -Path "D:\Work\润物AI\配置工具\.git\objects\maintenance.lock" -Force -ErrorAction SilentlyContinue

Write-Host "锁文件已清理" -ForegroundColor Green

# 2. 重命名分支为 main
cd "D:\Work\润物AI\配置工具"
git branch -M main

# 3. 推送到 GitHub
git push -u origin main
