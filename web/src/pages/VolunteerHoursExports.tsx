import { Button, Field, Input } from "@usememos/ui";
import { type FormEvent, useState } from "react";
import ConfirmDialog from "@/components/ConfirmDialog";
import { volunteerServiceClient as api } from "@/connect";
import { useVolunteerHoursExports } from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { showErrorToast } from "@/lib/toast";
import { formatHourTenths } from "@/lib/volunteer-hours";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHoursExport } from "@/types/proto/api/volunteer_service_pb";

const exportStates: Record<string, string> = { pending: "待确认导入", archived: "已归档", restored: "已恢复" };

async function download(batch: VolunteerHoursExport) {
  const response = await schoolFetch(`hours-exports/${batch.id}`);
  const url = URL.createObjectURL(await response.blob());
  const link = document.createElement("a");
  link.href = url;
  link.download = `义工时_${batch.startDate}_${batch.endDate}_${batch.id}.xlsx`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export default function VolunteerHoursExports({ run }: { run: VolunteerAction }) {
  const { data, error } = useVolunteerHoursExports();
  const [startDate, setStartDate] = useState("");
  const [confirmation, setConfirmation] = useState<{ batch: VolunteerHoursExport; archive: boolean }>();

  function createBatch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    void run(async () => {
      const batch = await api.createHoursExport({
        startDate,
        endDate: String(form.get("endDate") ?? ""),
        proofBy: String(form.get("proofBy") ?? ""),
      });
      try {
        await download(batch);
      } catch (error) {
        showErrorToast(getErrorMessage(error, "下载失败，可在批次列表中重试。"));
      }
    }, "已生成导出批次。导入外部系统成功后，请确认归档。");
  }

  return (
    <div className="school-report-sections">
      <form className="school-card grid gap-3.5" onSubmit={createBatch}>
        <h2 className="mu-label">导出已批准工时</h2>
        <p className="mu-body text-mu-text-secondary">
          按活动日期（北京时间）汇总，每个学生一行。跨日期的服务日期及未记录的签到、签退时间留空。
        </p>
        <div className="school-columns">
          <Field.Root name="startDate">
            <Field.Label>开始日期</Field.Label>
            <Input type="date" required value={startDate} onChange={(event) => setStartDate(event.target.value)} />
          </Field.Root>
          <Field.Root name="endDate">
            <Field.Label>结束日期（含当天）</Field.Label>
            <Input type="date" min={startDate || undefined} required />
          </Field.Root>
          <Field.Root name="proofBy">
            <Field.Label>证明人</Field.Label>
            <Input defaultValue="李伯威" maxLength={80} />
          </Field.Root>
        </div>
        <Button type="submit" variant="primary" className="justify-self-start">
          导出 Excel
        </Button>
      </form>

      <section className="school-report-sections">
        <h2 className="mu-label">导出与归档记录</h2>
        {error && (
          <p role="alert" className="school-error">
            {getErrorMessage(error)}
          </p>
        )}
        {!data && !error && <p role="status">正在读取导出批次…</p>}
        {data?.exports.length === 0 && <p className="school-empty">暂无导出批次。</p>}
        {data?.exports.map((batch) => (
          <div className="school-card school-form" key={batch.id}>
            <strong>
              {batch.startDate} 至 {batch.endDate}
            </strong>
            <p className="mu-body text-mu-text-secondary">
              {exportStates[batch.state]} · {batch.studentCount} 名学生 · {batch.recordCount} 条 · {formatHourTenths(batch.hourTenths)} ·
              录入人 {batch.enteredBy}
            </p>
            <div className="school-actions">
              <Button variant="neutral" onClick={() => void download(batch).catch((error) => showErrorToast(getErrorMessage(error)))}>
                下载 Excel
              </Button>
              {batch.state === "pending" && (
                <Button variant="primary" onClick={() => setConfirmation({ batch, archive: true })}>
                  确认已导入并归档
                </Button>
              )}
              {batch.state !== "restored" && (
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
          title={confirmation.archive ? "确认归档这批工时？" : "让这批工时重新可导出？"}
          description={
            confirmation.archive
              ? "请在外部系统导入成功后确认。归档后，这些工时将从新导出中排除。"
              : "这批工时将重新进入可导出范围。外部系统中的记录需在外部系统处理。"
          }
          confirmLabel={confirmation.archive ? "确认归档" : "确认恢复"}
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
