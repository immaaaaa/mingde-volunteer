# 校园志愿服务

学校义工时管理系统。管理员审核学生注册并创建教师账号，教师发布全校任务并审核完成申请，学生领取任务、提交证明和查询累计工时。

本项目由 [Memos 26.11.2](https://github.com/usememos/memos/releases/tag/26.11.2) 派生，基线提交为 `00fcd170281a75fc0e95ec4f2f54f43d32fe81bd`。学校版在自身 Git 仓库维护。原版权声明和 MIT 许可保留于 [LICENSE](LICENSE)。

## Windows 本地运行

从项目根目录运行已构建的程序。

```powershell
.\bin\volunteer.exe --data data --port 8081
```

打开 [本地系统](http://127.0.0.1:8081)。空数据库首次访问会显示管理员初始化界面。填写姓名、账号和密码，创建后登录。账号支持英文字母、数字和中间的连字符。系统默认只在本机地址监听。

1. 退出管理员账号，点「学生注册」，提交学号、姓名、班级和密码。
2. 登录管理员账号，在「账号管理」批准学生注册并创建教师账号。
3. 登录教师账号，在「任务广场」顶部的快捷发布栏填写任务、预计工时和报名时间。
4. 登录学生账号，领取任务，在「我的工时」填写完成说明，按需附上 JPEG 或 PNG。
5. 登录发布老师账号，在「完成审核」查看证明、批准或退回。调整预计工时时需填写原因。学生可在「我的工时」查询获批结果。

教师可在「个人资料」选填学院、部门和职位，在「义工时」查看全校记录及已批准工时的学生汇总和明细。新工时以 0.1 小时递增。历史记录保留原始分钟数，列表按 0.1 小时显示，统计先按原始分钟数汇总再取整。

`VolunteerService.GetHoursRecords` 和 `VolunteerService.GetApprovedHours` 提供教师及管理员的只读 Connect 接口。统计数据包括学生 ID、任务 ID、报名 ID 和批准时间，`hour_tenths` 字段以 0.1 小时为单位。历史批准记录如有非整步长，`legacy_approved_minutes` 保留精确分钟数。

## 从源码构建

需要 Go 1.27.4 或兼容补丁版、Node.js 24 和 pnpm。若使用 MSYS2 的 Go，可在相应的 MINGW64 终端运行，或在 PowerShell 中将 `GOROOT` 和 `PATH` 指向相应工具链。Go 1.27.1 可由 Go 自动选择 1.27.4 工具链。

```powershell
pnpm --dir web install --frozen-lockfile
pnpm --dir web release
go build -o bin/volunteer.exe ./cmd/memos
```

`pnpm release` 将 React 应用构建到服务端的嵌入目录。修改校务 Protobuf 后，从 `proto` 目录运行 `buf generate` 刷新客户端和服务端类型。

```powershell
pnpm --dir web exec tsc --noEmit --skipLibCheck
pnpm --dir web test
go test ./server/api -run TestVolunteerWorkflow -v
```

## 备份和恢复

默认数据目录是 `data/`。SQLite 保存账号、任务、工时、头像和校园图标。活动证明照片写入同目录下的 `proofs/`，与数据库记录一一关联。证明文件由鉴权接口提供。

先停止程序，再复制完整的 `data/` 目录。恢复时在停机状态下将备份放到新的数据目录，通过 `--data` 指向该目录并启动程序，确认登录、工时合计和活动照片均可读取。
