import { Dialog, Input } from "@usememos/ui";
import { Search } from "lucide-react";
import { useState } from "react";
import ConfirmDialog from "@/components/ConfirmDialog";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { SchoolGlassField } from "@/components/SchoolGlassField";
import VolunteerSelect from "@/components/VolunteerSelect";
import { useAuth } from "@/contexts/AuthContext";
import { useVolunteerAccounts } from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";

const roles: Record<string, string> = { admin: "管理员", teacher: "教师", student: "学生" };

export default function VolunteerAccounts({ run }: { run: VolunteerAction }) {
  const { currentUser } = useAuth();
  const { data, error } = useVolunteerAccounts();
  const [search, setSearch] = useState("");
  const [action, setAction] = useState<{ id: number; name: string; promote: boolean }>();
  const [roleAccount, setRoleAccount] = useState<{ id: number; name: string }>();
  const [selectedRole, setSelectedRole] = useState("teacher");
  const term = search.trim().toLowerCase();
  const accounts = data?.filter((account) => [account.name, account.username].some((value) => value.toLowerCase().includes(term)));
  return (
    <section className="school-card mt-4" data-glass-host>
      <SchoolGlass />
      <h2 className="mu-label">已启用账号</h2>
      <SchoolGlassField>
        <Input
          type="search"
          prefix={<Search className="mu-icon" aria-hidden="true" />}
          aria-label="搜索账号"
          placeholder="按姓名或账号搜索"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
      </SchoolGlassField>
      {error && <p role="alert">{getErrorMessage(error)}</p>}
      {!data && !error && <p role="status">正在读取账号…</p>}
      {accounts?.length === 0 && <p>没有匹配的账号。</p>}
      {accounts && accounts.length > 0 && (
        <div className="school-report-table">
          <table aria-label="已启用账号">
            <thead>
              <tr>
                <th>姓名</th>
                <th>账号</th>
                <th>角色</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {accounts.map((account) => (
                <tr key={account.id}>
                  <th scope="row">{account.name}</th>
                  <td>{account.username}</td>
                  <td>{account.owner ? "主管理员" : (roles[account.role] ?? account.role)}</td>
                  <td>
                    {currentUser?.username === account.username ? (
                      "当前账号"
                    ) : (
                      <div className="school-actions">
                        {account.role !== "admin" && (
                          <SchoolGlassButton variant="neutral" onClick={() => setAction({ ...account, promote: true })}>
                            设为管理员
                          </SchoolGlassButton>
                        )}
                        {!account.owner && (
                          <SchoolGlassButton
                            variant="neutral"
                            onClick={() => {
                              setRoleAccount(account);
                              setSelectedRole("teacher");
                            }}
                          >
                            调整角色
                          </SchoolGlassButton>
                        )}
                        {account.canDemote && (
                          <SchoolGlassButton
                            variant="neutral"
                            onClick={() =>
                              void run(
                                () =>
                                  schoolFetch(`accounts/${account.id}/role`, {
                                    method: "PUT",
                                    body: JSON.stringify({ role: "revoke-admin" }),
                                  }),
                                "管理员权限已撤销。",
                              )
                            }
                          >
                            撤销管理员权限
                          </SchoolGlassButton>
                        )}
                        {!account.owner && (
                          <SchoolGlassButton
                            variant="neutral"
                            onClick={() =>
                              void run(
                                () => schoolFetch(`accounts/${account.id}/reset-password`, { method: "POST" }),
                                "密码已重置为学号（非学生账号为登录用户名），原登录会话已退出。",
                              )
                            }
                          >
                            重置密码
                          </SchoolGlassButton>
                        )}
                        {!account.owner && (
                          <SchoolGlassButton variant="danger" onClick={() => setAction({ ...account, promote: false })}>
                            删除账号
                          </SchoolGlassButton>
                        )}
                      </div>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <Dialog.Root
        open={Boolean(roleAccount)}
        onOpenChange={(open) => {
          if (!open) setRoleAccount(undefined);
        }}
      >
        <Dialog.Popup>
          <Dialog.Title>调整 {roleAccount?.name} 的角色</Dialog.Title>
          <Dialog.Description>管理员权限单独保留；同时具有其他身份时可在顶部姓名菜单切换。</Dialog.Description>
          <label>
            业务角色
            <VolunteerSelect value={selectedRole} onValueChange={(selectedValue) => setSelectedRole(selectedValue)}>
              <option value="teacher">教师</option>
              <option value="student">学生</option>
            </VolunteerSelect>
          </label>
          <Dialog.Footer data-school-cancel="">
            <SchoolGlassButton variant="ghost" onClick={() => setRoleAccount(undefined)}>
              取消
            </SchoolGlassButton>
            <SchoolGlassButton
              variant="primary"
              onClick={() => {
                if (roleAccount)
                  void run(async () => {
                    await schoolFetch(`accounts/${roleAccount.id}/role`, { method: "PUT", body: JSON.stringify({ role: selectedRole }) });
                    setRoleAccount(undefined);
                  }, "角色已调整。");
              }}
            >
              保存角色
            </SchoolGlassButton>
          </Dialog.Footer>
        </Dialog.Popup>
      </Dialog.Root>
      {action && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setAction(undefined);
          }}
          title={action.promote ? `将 ${action.name} 设为管理员？` : `删除 ${action.name} 的账号？`}
          description={
            action.promote ? "该账号将获得全校数据和账号管理权限。" : "登录凭据将清除，学号和义工号释放；历史任务、工时和导出记录保留。"
          }
          confirmLabel={action.promote ? "确认设为管理员" : "确认删除账号"}
          confirmVariant={action.promote ? "primary" : "danger"}
          cancelLabel="取消"
          onConfirm={() =>
            run(
              () =>
                schoolFetch(action.promote ? `accounts/${action.id}/administrator` : `accounts/${action.id}`, {
                  method: action.promote ? "PUT" : "DELETE",
                }),
              action.promote ? "已设为管理员。" : "账号已删除。",
            )
          }
        />
      )}
    </section>
  );
}
