import { Input } from "@usememos/ui";
import { type ReactNode, useState } from "react";
import { useVolunteerApprovedHours, useVolunteerHoursRecords } from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { formatHourTenths } from "@/lib/volunteer-hours";
import type { VolunteerAction } from "@/lib/volunteer-http";
import VolunteerDirectHours from "./VolunteerDirectHours";
import VolunteerHourRecordTable, { reportStatuses } from "./VolunteerHourRecordTable";
import VolunteerHoursExports from "./VolunteerHoursExports";
import VolunteerHoursOverview from "./VolunteerHoursOverview";

function AllRecords({ dateFormatter, run }: { dateFormatter: Intl.DateTimeFormat; run: VolunteerAction }) {
  const [status, setStatus] = useState("all");
  const [search, setSearch] = useState("");
  const { data, error } = useVolunteerHoursRecords();
  if (error)
    return (
      <p className="school-error" role="alert">
        {getErrorMessage(error)}
      </p>
    );
  if (!data) return <p role="status">正在读取工时记录…</p>;

  const terms = search.trim().toLowerCase().split(/\s+/).filter(Boolean);
  const records = data.records.filter((record) => {
    if (status !== "all" && record.status !== status) return false;
    const fields = [
      record.taskTitle,
      record.studentName,
      record.studentUsername,
      record.volunteerNumber,
      record.className,
      record.teacherName,
    ];
    return terms.every((term) => fields.some((field) => field.toLowerCase().includes(term)));
  });
  return (
    <>
      <label className="school-report-filter">
        搜索记录
        <Input
          type="search"
          placeholder="任务、学生、学号、义工号、班级或教师"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
      </label>
      <div className="school-report-filter">
        <label htmlFor="volunteer-record-status">状态</label>
        <select id="volunteer-record-status" value={status} onChange={(e) => setStatus(e.target.value)}>
          <option value="all">全部状态</option>
          {Object.entries(reportStatuses).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
      </div>
      <VolunteerHourRecordTable records={records} dateFormatter={dateFormatter} run={run} />
    </>
  );
}

function ApprovedRecords({ dateFormatter, run }: { dateFormatter: Intl.DateTimeFormat; run: VolunteerAction }) {
  const { data, error } = useVolunteerApprovedHours();
  if (error)
    return (
      <p className="school-error" role="alert">
        {getErrorMessage(error)}
      </p>
    );
  if (!data) return <p role="status">正在读取已批准工时…</p>;

  return (
    <div className="school-report-sections">
      <dl className="school-card school-report-summary">
        <div>
          <dt>累计批准工时</dt>
          <dd>{formatHourTenths(data.totalApprovedHourTenths)}</dd>
        </div>
        <div>
          <dt>已批准条目</dt>
          <dd>{data.records.length} 条</dd>
        </div>
        <div>
          <dt>获批学生</dt>
          <dd>{data.students.length} 人</dd>
        </div>
      </dl>
      {data.students.length > 0 && (
        <section className="school-report-sections">
          <h2 className="mu-label">按学生汇总</h2>
          <div className="school-report-table">
            <table aria-label="按学生汇总">
              <thead>
                <tr>
                  <th scope="col">学生</th>
                  <th scope="col">班级</th>
                  <th scope="col">已批准条目</th>
                  <th scope="col">累计批准工时</th>
                </tr>
              </thead>
              <tbody>
                {data.students.map((student) => (
                  <tr key={student.studentId}>
                    <th scope="row">{student.studentName}</th>
                    <td>{student.className || "—"}</td>
                    <td>{student.approvedCount}</td>
                    <td>{formatHourTenths(student.approvedHourTenths)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
      <section className="school-report-sections">
        <h2 className="mu-label">已批准明细</h2>
        <VolunteerHourRecordTable records={data.records} dateFormatter={dateFormatter} approved run={run} />
      </section>
    </div>
  );
}

export default function VolunteerHoursReport({
  dateFormatter,
  review,
  pendingCount,
  run,
}: {
  dateFormatter: Intl.DateTimeFormat;
  review: ReactNode;
  pendingCount: number;
  run: VolunteerAction;
}) {
  const [view, setView] = useState<"overview" | "all" | "approved" | "review" | "exports" | "direct">("overview");
  return (
    <>
      <nav className="school-nav school-report-nav" aria-label="义工时子栏">
        <button type="button" aria-current={view === "overview" ? "page" : undefined} onClick={() => setView("overview")}>
          活动总览
        </button>
        <button type="button" aria-current={view === "all" ? "page" : undefined} onClick={() => setView("all")}>
          全部记录
        </button>
        <button type="button" aria-current={view === "review" ? "page" : undefined} onClick={() => setView("review")}>
          待审批 {pendingCount > 0 && <span className="school-pending-badge">{pendingCount}</span>}
        </button>
        <button type="button" aria-current={view === "approved" ? "page" : undefined} onClick={() => setView("approved")}>
          已批准统计
        </button>
        <button type="button" aria-current={view === "direct" ? "page" : undefined} onClick={() => setView("direct")}>
          直接录入
        </button>
        <button type="button" aria-current={view === "exports" ? "page" : undefined} onClick={() => setView("exports")}>
          导出与归档
        </button>
      </nav>
      {view === "overview" && <VolunteerHoursOverview dateFormatter={dateFormatter} run={run} />}
      {view === "all" && <AllRecords dateFormatter={dateFormatter} run={run} />}
      {view === "approved" && <ApprovedRecords dateFormatter={dateFormatter} run={run} />}
      {view === "review" && review}
      {view === "exports" && <VolunteerHoursExports run={run} dateFormatter={dateFormatter} />}
      {view === "direct" && <VolunteerDirectHours run={run} />}
    </>
  );
}
