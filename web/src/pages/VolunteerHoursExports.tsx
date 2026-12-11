import { Field } from "@usememos/ui";
import { useEffect, useState } from "react";
import ConfirmDialog from "@/components/ConfirmDialog";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import VolunteerGooeyNav from "@/components/VolunteerGooeyNav";
import VolunteerMonthPicker from "@/components/VolunteerMonthPicker";
import { volunteerServiceClient as api } from "@/connect";
import { useVolunteerHoursExports } from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { showErrorToast } from "@/lib/toast";
import { formatHourTenths } from "@/lib/volunteer-hours";
import { downloadSchoolFile, schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHoursExport } from "@/types/proto/api/volunteer_service_pb";

const exportStates: Record<string, string> = { pending: "待确认导入", archived: "已归档", restored: "已恢复" };

export function beijingMonth(date: Date) {
  const parts = new Intl.DateTimeFormat("en-US", { timeZone: "Asia/Shanghai", year: "numeric", month: "2-digit" }).formatToParts(date);
  const year = parts.find((part) => part.type === "year")?.value;
  const month = parts.find((part) => part.type === "month")?.value;
  if (!year || !month) throw new Error("无法确定当前月份");
  return `${year}-${month}`;
}

function download(batch: VolunteerHoursExport) {
  return downloadSchoolFile(`hours-exports/${batch.id}`, `义工时_${batch.startDate}_${batch.endDate}_${batch.id}.xlsx`);
}

function downloadMaterial(batch: VolunteerHoursExport, kind: string) {
  const names: Record<string, string> = {
    hours: "义工时统计表.xlsx",
    attendance: "月度签到表.xlsx",
    application: "活动申请表.docx",
    package: "三份资料.zip",
  };
  return downloadSchoolFile(`hours-exports/${batch.id}/package?file=${kind}`, `${batch.month}_${names[kind]}`);
}

export default function VolunteerHoursExports({ run, dateFormatter }: { run: VolunteerAction; dateFormatter: Intl.DateTimeFormat }) {
  const { data, error } = useVolunteerHoursExports();
  const [month, setMonth] = useState(() => beijingMonth(new Date()));
  const [selectedBatch, setSelectedBatch] = useState<VolunteerHoursExport>();
  const [confirmation, setConfirmation] = useState<{ batch: VolunteerHoursExport; archive: boolean }>();
  const [showRecycle, setShowRecycle] = useState(false);
  const [packageWarning, setPackageWarning] = useState<{ batch: VolunteerHoursExport; missing: number; kind: string }>();
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 30_000);
    return () => window.clearInterval(timer);
  }, []);
  const batches = data?.exports ?? [];
  const canRestore = (batch: VolunteerHoursExport) => batch.state === "archived" && Date.parse(batch.restoreUntil) > now;
  const visibleBatches = showRecycle ? batches.filter(canRestore) : batches;

  async function preparePackage(batch: VolunteerHoursExport, kind = "package") {
    const response = await schoolFetch(`hours-exports/${batch.id}/package?preview=1`);
    const preview = (await response.json()) as { missing: number };
    if (preview.missing > 0 && kind !== "hours") setPackageWarning({ batch, missing: preview.missing, kind });
    else await downloadMaterial(batch, kind);
  }
  function exportMaterial(form: HTMLFormElement, kind: string) {
    if (!form.reportValidity()) return;
    void run(async () => {
      const reusable =
        selectedBatch && batches.find((item) => item.id === selectedBatch.id && item.state === "pending" && !item.invalidatedAt);
      const batch = reusable || (await api.createHoursExport({ month }));
      setSelectedBatch(batch);
      await preparePackage(batch, kind);
    }, "材料已准备，请在导入外部系统后确认归档。");
  }

  return (
    <div className="school-report-sections">
      <VolunteerGooeyNav aria-label="归档视图" selectionMode="toggle">
        <SchoolGlassButton variant={showRecycle ? "neutral" : "primary"} aria-pressed={!showRecycle} onClick={() => setShowRecycle(false)}>
          导出批次
        </SchoolGlassButton>
        <SchoolGlassButton
          variant={showRecycle ? "primary" : "neutral"}
          aria-pressed={showRecycle}
          onClick={() => {
            setNow(Date.now());
            setShowRecycle(true);
          }}
        >
          回收站
        </SchoolGlassButton>
      </VolunteerGooeyNav>
      {!showRecycle && (
        <form className="school-card school-form" onSubmit={(event) => event.preventDefault()} data-glass-host>
          <SchoolGlass />
          <h2 className="mu-label">月度义工时材料</h2>
          <p>按活动排列，三份材料使用同一批记录。统计表录入人留空。</p>
          <Field.Root name="month">
            <Field.Label htmlFor="volunteer-export-month">活动月份</Field.Label>
            <VolunteerMonthPicker
              id="volunteer-export-month"
              name="month"
              value={month}
              onValueChange={(value) => {
                setMonth(value);
                setSelectedBatch(undefined);
              }}
            />
          </Field.Root>
          <div className="school-actions">
            {[
              ["attendance", "导出月度签到表"],
              ["hours", "导出已批准工时"],
              ["application", "导出活动申请表"],
              ["package", "一键导出三份资料"],
            ].map(([kind, label]) => (
              <SchoolGlassButton
                key={kind}
                type="button"
                variant={kind === "package" ? "primary" : "neutral"}
                onClick={(event) => {
                  const form = event.currentTarget.form;
                  if (form) exportMaterial(form, kind);
                }}
              >
                {label}
              </SchoolGlassButton>
            ))}
          </div>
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
        {Array.from(
          Map.groupBy(visibleBatches, (batch) =>
            batch.state === "archived" ? batch.month || batch.startDate.slice(0, 7) : `batch-${batch.id}`,
          ),
          ([group, items]) => (
            <section className="school-report-sections" key={group}>
              {items[0].state === "archived" && (
                <h3 className="mu-label">
                  {group} · 已归档 {items.length} 批
                </h3>
              )}
              {items.map((batch) => (
                <div className="school-card school-form" key={batch.id} data-glass-host>
                  <SchoolGlass />
                  <strong>{batch.taskId ? batch.taskTitle : batch.month || `${batch.startDate} 至 ${batch.endDate}`}</strong>
                  <p className="mu-body text-mu-text-secondary">
                    {batch.state === "restored" && batch.invalidatedAt ? "已作废" : exportStates[batch.state]} · {batch.studentCount} 名学生
                    · {batch.recordCount} 条 · {formatHourTenths(batch.hourTenths)} · 录入人 {batch.enteredBy}
                  </p>
                  {batch.state === "archived" && (
                    <p className="mu-body text-mu-text-secondary">
                      归档时间 {dateFormatter.format(new Date(batch.changedAt))} ·{" "}
                      {canRestore(batch) ? `可恢复至 ${dateFormatter.format(new Date(batch.restoreUntil))}（北京时间）` : "已超过恢复期限"}
                    </p>
                  )}
                  {batch.invalidatedAt && (
                    <p className="mu-body text-mu-text-secondary">
                      {batch.state === "archived"
                        ? "此批次的工时已变更，请核对外部系统。下载内容为原始归档文件。"
                        : "此批次的工时或签名已变更，请按最新信息重新导出。"}
                    </p>
                  )}
                  <div className="school-actions">
                    {!(batch.state === "restored" && batch.invalidatedAt) && (
                      <SchoolGlassButton
                        variant="neutral"
                        onClick={() => void download(batch).catch((error) => showErrorToast(getErrorMessage(error)))}
                      >
                        {batch.invalidatedAt ? "下载原始 Excel" : "下载 Excel"}
                      </SchoolGlassButton>
                    )}
                    {batch.month && !(batch.state === "restored" && batch.invalidatedAt) && (
                      <SchoolGlassButton
                        variant="neutral"
                        onClick={() => void preparePackage(batch).catch((error) => showErrorToast(getErrorMessage(error)))}
                      >
                        下载三份材料
                      </SchoolGlassButton>
                    )}
                    {batch.state === "pending" && (
                      <SchoolGlassButton variant="primary" onClick={() => setConfirmation({ batch, archive: true })}>
                        确认已导入并归档
                      </SchoolGlassButton>
                    )}
                    {(batch.state === "pending" || (showRecycle && canRestore(batch))) && (
                      <SchoolGlassButton variant="ghost" onClick={() => setConfirmation({ batch, archive: false })}>
                        {batch.state === "pending" ? "取消批次" : "恢复工时"}
                      </SchoolGlassButton>
                    )}
                  </div>
                </div>
              ))}
            </section>
          ),
        )}
      </section>

      {packageWarning && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setPackageWarning(undefined);
          }}
          title="部分记录尚未补齐"
          description={`${packageWarning.missing} 条记录缺少签名、签到时间或学生资料，导出后对应内容将留空。补齐后请重新导出；若原批次仍待归档，请先取消原批次。`}
          confirmLabel="继续导出"
          cancelLabel="稍后处理"
          onConfirm={async () => {
            try {
              await downloadMaterial(packageWarning.batch, packageWarning.kind);
              setPackageWarning(undefined);
            } catch (error) {
              showErrorToast(getErrorMessage(error, "下载失败，可在批次列表中重试。"));
            }
          }}
        />
      )}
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
            setSelectedBatch(undefined);
            return confirmation.archive
              ? run(() => api.archiveHoursExport({ exportId }), "工时批次已归档。")
              : run(() => api.restoreHoursExport({ exportId }), "工时已恢复，可以重新导出。");
          }}
        />
      )}
    </div>
  );
}
