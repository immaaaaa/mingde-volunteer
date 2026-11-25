# 明德书院志愿服务

学校义工时管理系统。管理员审核学生注册并创建教师账号，教师发布全校任务并审核完成申请，学生领取任务、提交证明和查询累计工时。

本项目由 [Memos 26.11.2](https://github.com/usememos/memos/releases/tag/26.11.2) 派生，基线提交为 `00fcd170281a75fc0e95ec4f2f54f43d32fe81bd`。学校版在自身 Git 仓库维护。原版权声明和 MIT 许可保留于 [LICENSE](LICENSE)。

## Windows 本地运行

从项目根目录运行已构建的程序。

```powershell
.\scripts\start-volunteer.ps1
```

打开 [本地系统](http://127.0.0.1:8081)。空数据库首次访问会显示管理员初始化界面。填写姓名、账号和密码，创建后登录。账号支持英文字母、数字和中间的连字符。系统默认只在本机地址监听。

Windows 启动脚本使用 `bin/data/`。版本打包及 Linux 部署见 [release/README.md](release/README.md)。

1. 退出管理员账号，点「学生注册」，提交学号、义工号、姓名、班级和密码。已有学生可在「个人资料」补填义工号。
2. 管理员在「账号管理」创建教师账号。教师可在「学生注册」批准学生，管理员也可在「账号管理」处理注册申请。
3. 登录教师账号，在「任务广场」顶部的快捷发布栏填写任务、预计工时和报名时间，可选填一名学生负责人，插入地图位置，上传图片和音频，或直接录音。每项任务最多添加 5 个附件，每个附件最大 20 MB。
4. 登录学生账号，领取任务，在「我的工时」填写完成说明，按需附上 JPEG 或 PNG。
5. 发布老师在「义工时 → 待审批」查看证明、批准或退回。被指派的学生可在「我的工时 → 待审批」处理该任务的其他学生申请。调整预计工时时需填写原因。学生可在「我的工时」查询获批结果。

发布老师可在任务卡片修改任务或删除任务。删除后任务退出广场并停止报名和提交新申请，已提交的申请可继续审核，已批准工时会保留。

教师可在「个人资料」选填学院、部门和职位，在「义工时」查看全校记录及已批准工时的学生汇总和明细。工时按 0.1 小时录入、显示和汇总。

教师和管理员可在「义工时 → 全部记录」按任务、学生姓名、学号、义工号、班级或教师搜索，并叠加状态筛选。在「导出与归档」可按活动月份或指定志愿活动汇总已批准工时，自定义日期在「更多选项」中。日期按北京时间计算，包含起止日期。Excel 每位学生一行，证明人默认李伯威，录入人为当前操作者。跨日期汇总的服务日期和未采集的签到、签退时间留空。导出后可再次下载同批次文件，确认外部系统导入成功后手动归档。恢复或取消批次后，工时可再次导出。学生已获批的工时合计仍包含归档记录。

`VolunteerService.GetHoursRecords` 和 `VolunteerService.GetApprovedHours` 提供教师及管理员的只读 Connect 接口。统计数据包括学生 ID、任务 ID、报名 ID 和批准时间，`hour_tenths` 字段以 0.1 小时为单位。

## 从源码构建

校务 API 通过 `store/volunteer.Repository` 访问数据，数据库由服务器启动时注入。`core/volunteer` 负责工时导出范围和汇总，`store/volunteer/sqlite` 负责 SQLite 查询、事务和校务迁移。接入 PostgreSQL 时需实现同一仓储契约，并提供 PostgreSQL 校务迁移和并发验证。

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

默认数据目录是 `data/`。SQLite 保存账号、任务、工时、头像和校园图标。活动证明照片写入同目录下的 `proofs/`，任务图片和音频写入 `task-files/`，文件与数据库记录关联。证明文件由鉴权接口提供。

先停止程序，再复制完整的 `data/` 目录。恢复时在停机状态下将备份放到新的数据目录，通过 `--data` 指向该目录并启动程序，确认登录、工时合计和活动照片均可读取。
