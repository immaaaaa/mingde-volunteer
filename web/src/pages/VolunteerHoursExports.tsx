import { Button, Field, Input } from "@usememos/ui";
import { type FormEvent, useEffect, useState } from "react";
import ConfirmDialog from "@/components/ConfirmDialog";
import { volunteerServiceClient as api } from "@/connect";
import { useVolunteerApprovedHours, useVolunteerHoursExports } from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { showErrorToast } from "@/lib/toast";
import { formatHourTenths } from "@/lib/volunteer-hours";
import { downloadSchoolFile, type VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHoursExport } from "@/types/proto/api/volunteer_service_pb";

const exportStates: Record<string, string> = { pending: "待确认导入", archived: "已归档", restored: "已恢复" };
const exportScopes = { month: "按月", task: "按活动", dates: "按日期" } as const;

function download(batch: VolunteerHoursExport) {
  return downloadSchoolFile(`hours-exports/${batch.id}`, `义工时_${batch.startDate}_${batch.endDate}_${batch.id}.xlsx`);
}

export default function VolunteerHoursExports({ run, dateFormatter }: { run: VolunteerAction; dateFormatter: Intl.DateTimeFormat }) {
  const { data, error } = useVolunteerHoursExports();
  const [scope, setScope] = useState<"month" | "task" | "dates">("month");
  const [taskId, setTaskId] = useState("");
  const approved = useVolunteerApprovedHours(scope === "task");
  const activities = new Map<number, { title: string; startsAt: string }>();
  for (const record of approved.data?.records ?? []) {
    if (!record.exportState) activities.set(record.taskId, { title: record.taskTitle, startsAt: record.startsAt });
  }
  const activityOptions = [...activities].sort((a, b) => b[1].startsAt.localeCompare(a[1].startsAt) || b[0] - a[0]);
  const selectedTaskId = activities.has(Number(taskId)) ? taskId : "";
  const [startDate, setStartDate] = useState("");
  const [confirmation, setConfirmation] = useState<{ batch: VolunteerHoursExport; archive: boolean }>();
  const [showRecycle, setShowRecycle] = useState(false);
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 30_000);
    return () => window.clearInterval(timer);
  }, []);
  const batches = data?.exports ?? [];
  const canRestore = (batch: VolunteerHoursExport) => batch.state === "archived" && Date.parse(batch.restoreUntil) > now;
  const visibleBatches = showRecycle ? batches.filter(canRestore) : batches;

  function createBatch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    void run(async () => {
      const proofBy = String(form.get("proofBy") ?? "");
      const selection =
        scope === "month"
          ? { month: String(form.get("month") ?? "") }
          : scope === "task"
            ? { taskId: Number(selectedTaskId) }
            : { startDate, endDate: String(form.get("endDate") ?? "") };
      const batch = await api.createHoursExport({ ...selection, proofBy });
      try {
        await download(batch);
      } catch (error) {
        showErrorToast(getErrorMessage(error, "下载失败，可在批次列表中重试。"));
      }
    }, "已生成导出批次。导入外部系统成功后，请确认归档。");
  }

  return (
    <div className="school-report-sections">
      <div className="school-actions" role="group" aria-label="归档视图">
        <Button variant={showRecycle ? "neutral" : "primary"} aria-pressed={!showRecycle} onClick={() => setShowRecycle(false)}>
          导出批次
        </Button>
        <Button
          variant={showRecycle ? "primary" : "neutral"}
          aria-pressed={showRecycle}
          onClick={() => {
            setNow(Date.now());
            setShowRecycle(true);
          }}
        >
          回收站
        </Button>
      </div>
      {!showRecycle && (
        <form className="school-card grid gap-3.5" onSubmit={createBatch}>
          <h2 className="mu-label">导出已批准工时</h2>
          <p className="mu-body text-mu-text-secondary">
            按活动日期（北京时间）汇总，每个学生一行。跨日期的服务日期及未记录的签到、签退时间留空。
          </p>
          <div role="group" aria-label="导出范围" className="school-actions">
            {(Object.keys(exportScopes) as (keyof typeof exportScopes)[]).map((value) => (
              <Button
                key={value}
                type="button"
                variant={scope === value ? "primary" : "neutral"}
                aria-pressed={scope === value}
                onClick={() => setScope(value)}
              >
                {exportScopes[value]}
              </Button>
            ))}
          </div>
          {scope === "month" && (
            <Field.Root name="month">
              <Field.Label>活动月份</Field.Label>
              <Input type="month" pattern="[0-9]{4}-[0-9]{2}" placeholder="YYYY-MM" required />
            </Field.Root>
          )}
          {scope === "task" && (
            <div className="school-report-filter">
              <label htmlFor="volunteer-export-activity">志愿活动</label>
              <select
                id="volunteer-export-activity"
                className="min-w-0"
                value={selectedTaskId}
                onChange={(event) => setTaskId(event.target.value)}
                required
              >
                <option value="">{approved.isPending ? "正在读取活动…" : "请选择志愿活动"}</option>
                {activityOptions.map(([id, activity]) => (
                  <option key={id} value={id}>
                    {activity.title} · {dateFormatter.format(new Date(activity.startsAt))}
                  </option>
                ))}
              </select>
            </div>
          )}
          {scope === "task" && approved.error && (
            <p role="alert" className="school-error">
              {getErrorMessage(approved.error)}
            </p>
          )}
          {scope === "task" && approved.data && activityOptions.length === 0 && (
            <p className="mu-body text-mu-text-secondary">暂无含可导出工时的活动。</p>
          )}
          {scope === "dates" && (
            <div className="school-columns">
              <Field.Root name="startDate">
                <Field.Label>开始日期</Field.Label>
                <Input type="date" required value={startDate} onChange={(event) => setStartDate(event.target.value)} />
              </Field.Root>
              <Field.Root name="endDate">
                <Field.Label>结束日期（含当天）</Field.Label>
                <Input type="date" min={startDate || undefined} required />
              </Field.Root>
            </div>
          )}
          <div className="school-columns">
            <Field.Root name="proofBy">
              <Field.Label>证明人</Field.Label>
              <Input defaultValue="李伯威" maxLength={80} />
            </Field.Root>
          </div>
          <Button type="submit" variant="primary" className="justify-self-start" disabled={scope === "task" && !selectedTaskId}>
            导出 Excel
          </Button>
        </form>
      )}

      <section className="school-report-sections">
        <h2 className="mu-label">{showRecycle ? "可恢复的归档批次" : "导出与归档记录"}</h2>
        {showRecycle && <p className="mu-body text-mu-text-secondary">归档后 7 天内可恢复。到期批次继续保存在归档历史中。</p>}
        {error && (
          <p role="alert" className="school-error">
            {getErrorMessage(error)}
          </p>
        )}
        {!data && !error && <p role="status">正在读取导出批次…</p>}
        {data && visibleBatches.length === 0 && <p className="school-empty">{showRecycle ? "暂无可恢复的归档批次。" : "暂无导出批次。"}</p>}
        {visibleBatches.map((batch) => (
          <div className="school-card school-form" key={batch.id}>
            <strong>{batch.taskId ? batch.taskTitle : batch.month || `${batch.startDate} 至 ${batch.endDate}`}</strong>
            <p className="mu-body text-mu-text-secondary">
              {batch.state === "restored" && batch.invalidatedAt ? "已作废" : exportStates[batch.state]} · {batch.studentCount} 名学生 ·{" "}
              {batch.recordCount} 条 · {formatHourTenths(batch.hourTenths)} · 录入人 {batch.enteredBy}
            </p>
            {batch.state === "archived" && (
              <p className="mu-body text-mu-text-secondary">
                {canRestore(batch) ? `可恢复至 ${dateFormatter.format(new Date(batch.restoreUntil))}（北京时间）` : "已超过恢复期限"}
              </p>
            )}
            {batch.invalidatedAt && (
              <p className="mu-body text-mu-text-secondary">
                {batch.state === "archived"
                  ? "此批次有审批被撤回，请核对外部系统。下载内容为原始归档文件。"
                  : "此批次有审批被撤回，请按最新工时重新导出。"}
              </p>
            )}
            <div className="school-actions">
              {!(batch.state === "restored" && batch.invalidatedAt) && (
                <Button variant="neutral" onClick={() => void download(batch).catch((error) => showErrorToast(getErrorMessage(error)))}>
                  {batch.invalidatedAt ? "下载原始 Excel" : "下载 Excel"}
                </Button>
              )}
              {batch.state === "pending" && (
                <Button variant="primary" onClick={() => setConfirmation({ batch, archive: true })}>
                  确认已导入并归档
                </Button>
              )}
              {(batch.state === "pending" || (showRecycle && canRestore(batch))) && (
                <Button variant="ghost" onClick={() => setConfirmation({ batch, archive: false })}>
                  {batch.state === "pending" ? "取消批次" : "恢复工时"}
                </Button>
              )}
            </div>
          </div>
        ))}
      </section>

      {confirmation && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setConfirmation(undefined);
          }}
          title={
            confirmation.archive ? "确认归档这批工时？" : confirmation.batch.state === "pending" ? "取消这个导出批次？" : "恢复这批工时？"
          }
          description={
            confirmation.archive
              ? "请在外部系统导入成功后确认。归档后，这批工时可在回收站恢复，恢复期限为 7 天。"
              : confirmation.batch.state === "pending"
                ? "取消后，批次内仍获批的工时可重新导出。"
                : "批次内仍获批的工时可重新导出。请先处理外部系统中的原记录，避免重复导入。"
          }
          confirmLabel={confirmation.archive ? "确认归档" : confirmation.batch.state === "pending" ? "确认取消" : "确认恢复"}
          cancelLabel="返回"
          onConfirm={() => {
            const exportId = confirmation.batch.id;
            return confirmation.archive
              ? run(() => api.archiveHoursExport({ exportId }), "工时批次已归档。")
              : run(() => api.restoreHoursExport({ exportId }), "工时已恢复，可以重新导出。");
          }}
        />
      )}
    </div>
  );
}
