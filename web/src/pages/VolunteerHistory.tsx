import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { getErrorMessage } from "@/lib/error";
import { schoolFetch } from "@/lib/volunteer-http";

interface Summary {
  Rows: number;
  People: number;
  Minutes: number;
  Skipped: number;
  Activities: string[];
}

export default function VolunteerHistory() {
  const client = useQueryClient();
  const [files, setFiles] = useState<File[]>([]);
  const [summary, setSummary] = useState<Summary>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);
  async function submit(confirm: boolean) {
    setBusy(true);
    setError("");
    try {
      const body = new FormData();
      for (const file of files) body.append("workbook", file);
      const response = await schoolFetch("backups/history" + (confirm ? "?confirm=1" : ""), { method: "POST", body });
      setSummary(await response.json());
      setDone(confirm);
      if (confirm) await client.invalidateQueries();
    } catch (e) {
      setError(getErrorMessage(e));
      setSummary(undefined);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="school-card school-form" aria-busy={busy} data-glass-host>
      <SchoolGlass />
      <h3>历史工时导入</h3>
      <p className="school-muted">
        选择已在外部登记的统计表，可多选。读取首张工作表，按实际服务日期归月。确认前自动备份，导入后不再重复导出。
      </p>
      <input
        aria-label="选择历史工时统计表"
        type="file"
        multiple
        accept=".xlsx"
        disabled={busy}
        onChange={(e) => {
          setFiles(Array.from(e.currentTarget.files ?? []));
          setSummary(undefined);
          setDone(false);
          setError("");
        }}
      />
      {error && (
        <p role="alert" className="school-error">
          {error}
        </p>
      )}
      {summary && (
        <div role="status">
          <strong>
            {done ? "导入完成" : "导入预览"} · {summary.People} 人 · {summary.Rows} 条 · {summary.Minutes / 60} 小时
          </strong>
          <p>跳过重复记录 {summary.Skipped} 条</p>
          {summary.Activities?.map((item) => (
            <div key={item}>{item}</div>
          ))}
        </div>
      )}
      {!done && (
        <SchoolGlassButton
          type="button"
          variant="primary"
          disabled={busy || !files.length || summary?.Rows === 0}
          onClick={() => submit(!!summary)}
        >
          {busy ? "处理中" : summary ? "备份并确认导入" : "预览导入"}
        </SchoolGlassButton>
      )}
    </section>
  );
}
