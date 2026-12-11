# 明德书院志愿服务发布与部署

源码和版本标签由 Git 管理。书院版本使用 `school/YY.MM.N`。`release/YY.MM.N/` 存放 Windows 和 Linux x86-64 二进制、systemd 单元、SHA256 和对应提交号。构建产物由发布目录保管，Git 跟踪源码、打包脚本和部署配置。

## 主分支预览镜像

主分支更新后，`Build Canary Image` 工作流使用仓库的 `GITHUB_TOKEN` 将 Linux amd64 和 arm64 镜像发布到
`ghcr.io/<仓库所有者>/<仓库名称>:canary`，不需要配置 Docker Hub 凭据。当前学校仓库对应
`ghcr.io/immaaaaa/mingde-volunteer:canary`。镜像包的访问权限在 GitHub Packages 中管理；此工作流不修改包的公开或私有设置。
`canary` 随主分支移动，正式部署仍建议使用已验证的版本产物或固定镜像摘要。

## 生成版本

日常 GitHub 发布使用固定脚本（Python 3.12+、Go、Node.js、pnpm、Git，Git Credential Manager 已登录 GitHub）：

```powershell
python scripts/publish-volunteer.py --publish
```

脚本自动选择下一个 `school/YY.MM.N`，从已提交源码快照构建 Windows amd64、Linux amd64/arm64 包、源码 ZIP、SHA256 和发布说明，保存到 `release/版本/`。随后校验产物和 HEAD，推送 `github/main`，等待 Backend Tests、Frontend Tests、Proto Linter 全部通过，再推送学校版本标签、上传草稿附件并验证 GitHub SHA-256，最后发布为最新版本。
失败时停止；用 `--version 实际版本 --publish` 续传已准备好的产物。已上传同名附件只有摘要一致才复用，不删除或覆盖远端标签、Release 或附件。凭据只从 Git Credential Manager 读取，不保存到产物。
省略 `--publish` 时只准备产物，不推送或发布，也不修改当前工作区。发布说明默认取上个 Release 到当前提交的提交说明；可在发布前编辑 `release/版本/release-notes.md`。构建复用已安装的前端依赖，先执行 `pnpm --dir web install --frozen-lockfile` 保证其与锁文件一致。脚本回归检查：`python -m unittest discover -s scripts -p publish_volunteer_test.py`。

以下旧命令仅用于本地 Windows/Linux amd64 原始二进制打包：

在 Windows 安装 Go、Node.js 和 pnpm，把 `go.exe` 放进 `PATH`，在干净的已提交源码上执行。下面用 `26.11.4` 举例。

```powershell
git tag -a school/26.11.4 -m '明德书院志愿服务 26.11.4'
.\scripts\package-volunteer.ps1 -Version 26.11.4
```

## 在 Linux x86-64 安装

将版本目录上传到服务器，进入该目录并校验文件。以下命令在服务器执行。

```sh
sha256sum -c SHA256SUMS
sudo useradd --system --home-dir /var/lib/volunteer --shell /usr/sbin/nologin volunteer
sudo install -d -o volunteer -g volunteer -m 0750 /var/lib/volunteer
sudo install -d -m 0755 /opt/volunteer/releases/26.11.4
sudo install -m 0755 volunteer-linux-amd64 /opt/volunteer/releases/26.11.4/
sudo ln -sfn /opt/volunteer/releases/26.11.4 /opt/volunteer/current
sudo install -m 0644 volunteer.service /etc/systemd/system/volunteer.service
sudo systemctl daemon-reload
sudo systemctl enable --now volunteer
curl --fail http://127.0.0.1:8081/healthz
```

已有账号和工时需要迁移时，先停源服务，再复制完整数据目录，包括 SQLite、`proofs` 和 `task-files`。在目标服务停止时放到 `/var/lib/volunteer`，所有者设置为 `volunteer:volunteer`。全新数据库请通过 SSH 本地转发访问服务器的 `127.0.0.1:8081`，从转发端口初始化管理员，然后再配置对外访问。

对外访问由服务器的 HTTPS 反向代理提供。代理上游为 `127.0.0.1:8081`，保留原始 Host，覆盖客户端转发地址与协议头。把代理地址限制为实际代理节点，可在 `/etc/volunteer/volunteer.env` 设置 `MEMOS_TRUSTED_PROXIES=127.0.0.1/32`（适用于 IPv4 同机代理），并在同一文件中把 `MEMOS_INSTANCE_URL` 设为实际 HTTPS 地址。域名、TLS 和代理配置由目标服务器决定。

## 更新与回退

更新前停止服务并备份整个 `/var/lib/volunteer`，保留上一个版本目录。校验并安装新版本后切换 `current` 链接，再启动服务。检查 `/healthz`、登录和工时页面。若新版本已执行数据库迁移，回退时需在停机状态下恢复升级前的数据备份，再切回旧版。

## 设置页自动更新

自动更新适用于 Linux systemd 部署；Windows 和容器继续使用原部署方式更新。管理员在“设置 → 导入更新包”上传本系统对应架构的 tar.gz，服务验证归档路径、程序格式和架构以及版本检查后替换可执行文件，优雅退出，由 systemd 自动重启。安装包中的脚本不会执行。旧程序保存在原程序旁的 `.previous` 文件；数据目录不被更新包覆盖。升级前仍应备份完整数据目录。

已有 VPS 需要一次性启用程序目录的写权限并更新 systemd 配置（目录按实际部署位置调整）：

```sh
sudo chown -R volunteer:volunteer /opt/volunteer/releases
sudo systemctl edit volunteer
```

在覆盖配置中写入：

```ini
[Service]
Restart=always
ReadWritePaths=/opt/volunteer/releases
```

然后执行 `sudo systemctl daemon-reload && sudo systemctl restart volunteer`。只授予应用自己的版本目录写权限。更新失败时页面显示错误，原程序继续运行；替换完成但新版本启动失败时，管理员应停止服务，将 `.previous` 恢复为原文件名后启动，并按需要恢复升级前数据库备份。
