import { Button, Input } from "@usememos/ui";
import { useState } from "react";
import ConfirmDialog from "@/components/ConfirmDialog";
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
  const term = search.trim().toLowerCase();
  const accounts = data?.filter((account) => [account.name, account.username].some((value) => value.toLowerCase().includes(term)));
  return (
    <section className="school-card mt-4">
      <h2 className="mu-label">已启用账号</h2>
      <Input
        type="search"
        aria-label="搜索账号"
        placeholder="按姓名或账号搜索"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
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
                  <td>{roles[account.role] ?? account.role}</td>
                  <td>
                    {currentUser?.username === account.username ? (
                      "当前账号"
                    ) : (
                      <div className="school-actions">
                        {account.role !== "admin" && (
                          <Button variant="neutral" onClick={() => setAction({ ...account, promote: true })}>
                            设为管理员
                          </Button>
                        )}
                        <Button variant="danger" onClick={() => setAction({ ...account, promote: false })}>
                          删除账号
                        </Button>
                      </div>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {action && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setAction(undefined);
          }}
          title={action.promote ? `将 ${action.name} 设为管理员？` : `删除 ${action.name} 的账号？`}
          description={action.promote ? "该账号将获得全校数据和账号管理权限。" : "账号将无法登录，历史任务、工时和导出记录会保留。"}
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
