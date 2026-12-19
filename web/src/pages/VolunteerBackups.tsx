import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Dialog } from "@usememos/ui";
import { useEffect, useRef, useState } from "react";
import { clearAccessToken } from "@/auth-state";
import ConfirmDialog from "@/components/ConfirmDialog";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import VolunteerCheckbox from "@/components/VolunteerCheckbox";
import VolunteerDateInput from "@/components/VolunteerDateInput";
import { volunteerBackupsKey, volunteerTodosKey } from "@/hooks/useVolunteerTodos";
import { getErrorMessage } from "@/lib/error";
import { downloadSchoolFile, schoolFetch } from "@/lib/volunteer-http";
import VolunteerHistory from "./VolunteerHistory";

interface BackupEntry {
  id: string;
  createdAt: string;
  reason: string;
  applicationVersion: string;
  bytes: number;
  sha256: string;
  database: {
    schoolSchema: number;
    foundationSchema: string;
    accounts: number;
    activities: number;
    approvedRecords: number;
    approvedMinutes: number;
  };
}
interface BackupSettings {
  enabled: boolean;
  time: string;
  retain: number;
}
interface BackupState {
  entries: BackupEntry[];
  settings: BackupSettings;
  status: { error: string; failedAt: string; operation: string };
}
interface Preview {
  entry: BackupEntry;
  uploaded: boolean;
}

const reasons: Record<string, string> = {
  manual: "手动备份",
  automatic: "自动备份",
  "pre-update": "更新前备份",
  "pre-restore": "恢复前备份",
  uploaded: "上传备份",
};
const dateFormatter = new Intl.DateTimeFormat("zh-CN", { timeZone: "Asia/Shanghai", dateStyle: "short", timeStyle: "medium" });

export default function VolunteerBackups() {
  const uploadInput = useRef<HTMLInputElement>(null);
  const client = useQueryClient();
  const { data, error } = useQuery({
    queryKey: volunteerBackupsKey,
    queryFn: async (): Promise<BackupState> => (await schoolFetch("backups")).json(),
    refetchInterval: 30_000,
  });
  const [enabled, setEnabled] = useState(true);
  const [time, setTime] = useState("02:00");
  const [retain, setRetain] = useState("7");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [failure, setFailure] = useState("");
  const [preview, setPreview] = useState<Preview>();
  const [deleting, setDeleting] = useState<BackupEntry>();
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  useEffect(() => {
    if (data) {
      setEnabled(data.settings.enabled);
      setTime(data.settings.time);
      setRetain(String(data.settings.retain));
    }
  }, [data?.settings]);

  async function execute(action: () => Promise<void>, success: string) {
    if (busy) return;
    setBusy(true);
    setFailure("");
    setMessage("");
    try {
      await action();
      setMessage(success);
    } catch (error) {
      setFailure(getErrorMessage(error));
    } finally {
      setBusy(false);
      await Promise.all([
        client.invalidateQueries({ queryKey: volunteerBackupsKey }),
        client.invalidateQueries({ queryKey: volunteerTodosKey }),
      ]);
    }
  }
  function showPreview(value: Preview) {
    setPassword("");
    setConfirmation("");
    setPreview(value);
  }
  return (
    <section id="school-backup-panel" className="school-card school-form school-backup-panel" aria-busy={busy} data-glass-host>
      <SchoolGlass />
      <h3>备份与恢复</h3>
      <p>完整保存账号、角色、活动、工时、审批记录、签名和活动附件。备份不包含应用程序，最大 1 GB。</p>
      <p className="school-muted">服务器备份不能防止磁盘损坏，请定期下载保存到电脑。备份包含账号及签名资料，请妥善保管。</p>
      {data?.status.error && (
        <p className="school-error" role="alert">
          上次操作失败：{data.status.error}
        </p>
      )}
      {error && (
        <p className="school-error" role="alert">
          {getErrorMessage(error)}
        </p>
      )}
      <form
        className="school-form"
        onSubmit={(event) => {
          event.preventDefault();
          void execute(async () => {
            await schoolFetch("backups/settings", { method: "PUT", body: JSON.stringify({ enabled, time, retain: Number(retain) }) });
          }, "自动备份设置已保存。");
        }}
      >
        <label className="school-choice">
          <VolunteerCheckbox checked={enabled} disabled={busy} onChange={(event) => setEnabled(event.target.checked)} />
          每天自动备份
        </label>
        <div className="school-task-capacity-grid">
          <label>
            备份时间（北京时间）
            <VolunteerDateInput
              type="time"
              step={300}
              required
              value={time}
              disabled={busy}
              onValueChange={(nextValue) => setTime(nextValue)}
            />
          </label>
          <label>
            保留自动备份数量
            <input
              type="number"
              required
              min={1}
              max={30}
              value={retain}
              disabled={busy}
              onChange={(event) => setRetain(event.target.value)}
            />
          </label>
        </div>
        <p className="school-muted">手动备份、更新前和恢复前的安全备份不自动删除。</p>
        <div className="school-actions">
          <SchoolGlassButton type="submit" variant="neutral" disabled={busy || !data}>
            保存备份设置
          </SchoolGlassButton>
          <SchoolGlassButton
            type="button"
            variant="primary"
            disabled={busy}
            onClick={() =>
              void execute(async () => {
                await schoolFetch("backups", { method: "POST" });
              }, "完整备份已生成，可在下方下载。")
            }
          >
            立即备份
          </SchoolGlassButton>
        </div>
      </form>
      <p className="school-muted">仅支持此处生成的数据备份 ZIP，源码压缩包和更新包不能用于恢复。</p>
      <div>
        <p>上传备份包并校验</p>
        <SchoolGlassButton type="button" variant="neutral" disabled={busy} onClick={() => uploadInput.current?.click()}>
          选择文件
        </SchoolGlassButton>
        <input
          ref={uploadInput}
          hidden
          aria-label="上传备份包并校验"
          type="file"
          accept=".zip,application/zip"
          disabled={busy}
          onChange={(event) => {
            const file = event.target.files?.[0];
            event.target.value = "";
            if (!file) return;
            if (file.size > 1024 ** 3) {
              setFailure("备份包不能超过 1 GB。");
              return;
            }
            void execute(async () => {
              showPreview(await (await schoolFetch("backups/import", { method: "POST", body: file })).json());
            }, "备份校验通过，请核对后确认恢复。");
          }}
        />
      </div>
      {busy && <p role="status">正在处理备份数据，请稍候…</p>}
      {message && (
        <p role="status" className="school-success">
          {message}
        </p>
      )}
      {failure && (
        <p role="alert" className="school-error">
          {failure}
        </p>
      )}
      <div className="school-backup-list">
        {data?.entries.length === 0 && <p className="school-empty">暂无服务器备份。</p>}
        {data?.entries.map((entry) => (
          <article key={entry.id} className="school-backup-entry">
            <div className="school-card-title">
              <strong>{dateFormatter.format(new Date(entry.createdAt))}</strong>
              <span className="school-tag">{reasons[entry.reason]}</span>
            </div>
            <p className="school-muted">
              {(entry.bytes / 1024 / 1024).toFixed(2)} MB · {entry.database.accounts} 个账号 · {entry.database.activities} 个活动 ·{" "}
              {entry.database.approvedRecords} 条获批记录
            </p>
            <p className="school-muted">校验完成 · 程序版本 {entry.applicationVersion}</p>
            <details>
              <summary>SHA-256 校验值</summary>
              <code>{entry.sha256}</code>
            </details>
            <div className="school-actions">
              <SchoolGlassButton
                variant="neutral"
                size="sm"
                disabled={busy}
                onClick={() =>
                  void execute(async () => {
                    await downloadSchoolFile(`backups/${entry.id}/download`, `volunteer-backup-${entry.id}.zip`);
                  }, "备份已下载。")
                }
              >
                下载备份
              </SchoolGlassButton>
              <SchoolGlassButton
                variant="neutral"
                size="sm"
                disabled={busy}
                onClick={() =>
                  void execute(async () => {
                    showPreview(await (await schoolFetch(`backups/${entry.id}/preview`)).json());
                  }, "备份校验通过，请核对后确认恢复。")
                }
              >
                校验并恢复
              </SchoolGlassButton>
              <SchoolGlassButton variant="ghost" size="sm" disabled={busy} onClick={() => setDeleting(entry)}>
                删除备份
              </SchoolGlassButton>
            </div>
          </article>
        ))}
      </div>
      {deleting && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setDeleting(undefined);
          }}
          title="删除这个备份？"
          description={`将删除 ${dateFormatter.format(new Date(deleting.createdAt))} 的服务器备份，请确认已保留需要的副本。`}
          confirmLabel="确认删除备份"
          cancelLabel="取消"
          confirmVariant="danger"
          onConfirm={async () => {
            const id = deleting.id;
            setDeleting(undefined);
            await execute(async () => {
              await schoolFetch(`backups/${id}`, { method: "DELETE" });
            }, "备份已删除。");
          }}
        />
      )}
      <Dialog.Root
        open={Boolean(preview)}
        onOpenChange={(open) => {
          if (!open && !busy) {
            setPreview(undefined);
            setPassword("");
          }
        }}
      >
        <Dialog.Popup className="school-location-dialog school-backup-restore">
          <Dialog.Title>核对备份并恢复</Dialog.Title>
          <Dialog.Description>
            恢复会覆盖当前数据，账号和密码也会回到备份状态。操作前会自动备份当前数据，成功后所有人需要重新登录。
          </Dialog.Description>
          {preview && (
            <>
              <dl className="school-meta">
                <div>
                  <dt>备份时间</dt>
                  <dd>{dateFormatter.format(new Date(preview.entry.createdAt))}</dd>
                </div>
                <div>
                  <dt>程序版本</dt>
                  <dd>{preview.entry.applicationVersion}</dd>
                </div>
                <div>
                  <dt>数据范围</dt>
                  <dd>
                    {preview.entry.database.accounts} 个账号、{preview.entry.database.activities} 个活动、
                    {preview.entry.database.approvedRecords} 条获批记录
                  </dd>
                </div>
              </dl>
              <form
                className="school-form"
                onSubmit={(event) => {
                  event.preventDefault();
                  void execute(async () => {
                    await schoolFetch("backups/restore", {
                      method: "POST",
                      body: JSON.stringify({ id: preview.entry.id, uploaded: preview.uploaded, password, confirmation }),
                    });
                    clearAccessToken();
                    window.location.assign("/auth?restored=1");
                  }, "数据已恢复，请重新登录。");
                }}
              >
                <label>
                  当前管理员密码
                  <input
                    type="password"
                    required
                    autoComplete="current-password"
                    maxLength={72}
                    disabled={busy}
                    value={password}
                    onChange={(event) => setPassword(event.target.value)}
                  />
                </label>
                <label>
                  输入“恢复”确认覆盖
                  <input
                    required
                    pattern="恢复"
                    disabled={busy}
                    value={confirmation}
                    onChange={(event) => setConfirmation(event.target.value)}
                  />
                </label>
                {failure && (
                  <p role="alert" className="school-error">
                    {failure}
                  </p>
                )}
                {busy && <p role="status">正在恢复数据，请勿关闭页面…</p>}
                <Dialog.Footer data-school-cancel="">
                  <SchoolGlassButton
                    type="button"
                    variant="ghost"
                    disabled={busy}
                    onClick={() => {
                      setPreview(undefined);
                      setPassword("");
                    }}
                  >
                    取消
                  </SchoolGlassButton>
                  <SchoolGlassButton type="submit" variant="danger" disabled={busy || confirmation !== "恢复" || !password}>
                    备份当前数据并恢复
                  </SchoolGlassButton>
                </Dialog.Footer>
              </form>
            </>
          )}
        </Dialog.Popup>
      </Dialog.Root>
      <VolunteerHistory />
    </section>
  );
}
