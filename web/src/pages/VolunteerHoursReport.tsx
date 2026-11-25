import { Input } from "@usememos/ui";
import { type ReactNode, useState } from "react";
import { useVolunteerApprovedHours, useVolunteerHoursRecords } from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { formatHourTenths } from "@/lib/volunteer-hours";
import type { VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHourRecord } from "@/types/proto/api/volunteer_service_pb";
import VolunteerHoursExports from "./VolunteerHoursExports";

const reportStatuses = {
  upcoming: "活动未开始",
  claimed: "待提交",
  submitted: "待审批",
  returned: "退回补交",
  approved: "已批准",
  cancelled: "任务已取消",
};

function RecordTable({
  records,
  dateFormatter,
  approved = false,
}: {
  records: VolunteerHourRecord[];
  dateFormatter: Intl.DateTimeFormat;
  approved?: boolean;
}) {
  if (records.length === 0) return <p className="school-empty">目前没有符合条件的工时记录。</p>;

  return (
    <div className="school-report-table">
      <table aria-label={approved ? "已批准义工时明细" : "全部义工时记录"}>
        <thead>
          <tr>
            <th scope="col">任务</th>
            <th scope="col">学生</th>
            <th scope="col">班级</th>
            <th scope="col">发布老师</th>
            <th scope="col">活动时间</th>
            {!approved && <th scope="col">状态</th>}
            {!approved && <th scope="col">预计工时</th>}
            <th scope="col">批准工时</th>
            {approved && <th scope="col">批准时间</th>}
            <th scope="col">归档状态</th>
          </tr>
        </thead>
        <tbody>
          {records.map((record) => (
            <tr key={record.enrollmentId}>
              <th scope="row">{record.taskTitle}</th>
              <td>{record.studentName}</td>
              <td>{record.className || "—"}</td>
              <td>{record.teacherName}</td>
              <td>{dateFormatter.format(new Date(record.startsAt))}</td>
              {!approved && <td>{reportStatuses[record.status as keyof typeof reportStatuses] ?? record.status}</td>}
              {!approved && <td>{formatHourTenths(record.estimatedHourTenths)}</td>}
              <td>{record.status === "approved" ? formatHourTenths(record.approvedHourTenths) : "—"}</td>
              {approved && <td>{record.approvedAt ? dateFormatter.format(new Date(record.approvedAt)) : "—"}</td>}
              <td>{record.exportState === "archived" ? "已归档" : record.exportState === "pending" ? "待确认导入" : "—"}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function AllRecords({ dateFormatter }: { dateFormatter: Intl.DateTimeFormat }) {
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
      <RecordTable records={records} dateFormatter={dateFormatter} />
    </>
  );
}

function ApprovedRecords({ dateFormatter }: { dateFormatter: Intl.DateTimeFormat }) {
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
        <RecordTable records={data.records} dateFormatter={dateFormatter} approved />
      </section>
    </div>
  );
}

export default function VolunteerHoursReport({
  dateFormatter,
  review,
  run,
}: {
  dateFormatter: Intl.DateTimeFormat;
  review: ReactNode;
  run: VolunteerAction;
}) {
  const [view, setView] = useState<"all" | "approved" | "review" | "exports">("all");
  return (
    <>
      <nav className="school-nav school-report-nav" aria-label="义工时子栏">
        <button type="button" aria-current={view === "all" ? "page" : undefined} onClick={() => setView("all")}>
          全部记录
        </button>
        <button type="button" aria-current={view === "review" ? "page" : undefined} onClick={() => setView("review")}>
          待审批
        </button>
        <button type="button" aria-current={view === "approved" ? "page" : undefined} onClick={() => setView("approved")}>
          已批准统计
        </button>
        <button type="button" aria-current={view === "exports" ? "page" : undefined} onClick={() => setView("exports")}>
          导出与归档
        </button>
      </nav>
      {view === "all" && <AllRecords dateFormatter={dateFormatter} />}
      {view === "approved" && <ApprovedRecords dateFormatter={dateFormatter} />}
      {view === "review" && review}
      {view === "exports" && <VolunteerHoursExports run={run} dateFormatter={dateFormatter} />}
    </>
  );
}
