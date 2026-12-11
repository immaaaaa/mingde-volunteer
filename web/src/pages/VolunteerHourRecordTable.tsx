import { type FormEvent, useState } from "react";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { formatHourTenths } from "@/lib/volunteer-hours";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHourRecord } from "@/types/proto/api/volunteer_service_pb";
import VolunteerAdjustHoursButton from "./VolunteerAdjustHoursButton";
import VolunteerAttendanceButton from "./VolunteerAttendanceButton";
import VolunteerRevokeReviewButton from "./VolunteerRevokeReviewButton";

export const reportStatuses = {
  upcoming: "活动未开始",
  claimed: "待提交",
  submitted: "待审批",
  returned: "退回补交",
  approved: "已批准",
  cancelled: "任务已取消",
};

export default function VolunteerHourRecordTable({
  records,
  dateFormatter,
  approved = false,
  studentDetails = false,
  onStudentSelect,
  run,
}: {
  records: VolunteerHourRecord[];
  dateFormatter: Intl.DateTimeFormat;
  approved?: boolean;
  studentDetails?: boolean;
  onStudentSelect?: (record: VolunteerHourRecord) => void;
  run?: VolunteerAction;
}) {
  const [selected, setSelected] = useState<number[]>([]);
  const compactDate = new Intl.DateTimeFormat("zh-CN", {
    timeZone: "Asia/Shanghai",
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
  const selectedRecords = records.filter((record) => selected.includes(record.enrollmentId) && record.status === "approved");
  const taskId = selectedRecords[0]?.taskId;
  function beijingTime(value: string) {
    return new Date(Date.parse(value) + 8 * 3600000).toISOString().slice(0, 16);
  }
  function saveAttendance(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!run || selectedRecords.length === 0) return;
    const values = new FormData(event.currentTarget);
    const checkIn = new Date(`${values.get("checkIn")}+08:00`).toISOString();
    const checkOut = new Date(`${values.get("checkOut")}+08:00`).toISOString();
    void run(async () => {
      await schoolFetch("attendance", {
        method: "PUT",
        body: JSON.stringify({ enrollmentIds: selectedRecords.map((record) => record.enrollmentId), checkIn, checkOut }),
      });
      setSelected([]);
    }, "已统一填写签到时间。");
  }
  if (records.length === 0) return <p className="school-empty">目前没有符合条件的工时记录。</p>;

  return (
    <>
      {run && selectedRecords.length > 0 && (
        <form key={selectedRecords[0].enrollmentId} className="school-card school-form" onSubmit={saveAttendance} data-glass-host>
          <SchoolGlass />
          <h3>统一填写签到时间 · 已选 {selectedRecords.length} 人</h3>
          <label>
            签到时间（北京时间）
            <input name="checkIn" type="datetime-local" step={300} defaultValue={beijingTime(selectedRecords[0].checkIn)} required />
          </label>
          <label>
            签退时间（北京时间）
            <input name="checkOut" type="datetime-local" step={300} defaultValue={beijingTime(selectedRecords[0].checkOut)} required />
          </label>
          <div className="school-actions">
            <SchoolGlassButton type="submit" variant="primary">
              保存已选学生
            </SchoolGlassButton>
            <SchoolGlassButton type="button" variant="ghost" onClick={() => setSelected([])}>
              取消选择
            </SchoolGlassButton>
          </div>
        </form>
      )}
      <div className="school-report-table">
        <table
          className={approved ? "mu-caption school-approved-table" : undefined}
          aria-label={approved ? "已批准义工时明细" : "全部义工时记录"}
        >
          <thead>
            <tr>
              {run && <th scope="col">选择</th>}
              <th scope="col">任务</th>
              <th scope="col">学生</th>
              <th scope="col">{studentDetails ? "学号" : "班级"}</th>
              <th scope="col">发布老师</th>
              <th scope="col">活动时间</th>
              {!approved && <th scope="col">状态</th>}
              {!approved && <th scope="col">预计工时</th>}
              <th scope="col">批准工时</th>
              {approved && <th scope="col">批准时间</th>}
              <th scope="col">归档状态</th>
              {run && <th scope="col">操作</th>}
            </tr>
          </thead>
          <tbody>
            {records.map((record) => (
              <tr key={record.enrollmentId}>
                {run && (
                  <td>
                    {record.status === "approved" && (
                      <input
                        type="checkbox"
                        aria-label={`选择 ${record.studentName} ${record.taskTitle}`}
                        checked={selected.includes(record.enrollmentId)}
                        disabled={taskId !== undefined && taskId !== record.taskId}
                        onChange={(event) =>
                          setSelected((current) =>
                            event.target.checked ? [...current, record.enrollmentId] : current.filter((id) => id !== record.enrollmentId),
                          )
                        }
                      />
                    )}
                  </td>
                )}
                <th scope="row">{record.taskTitle}</th>
                <td>
                  {onStudentSelect ? (
                    <SchoolGlassButton
                      variant="ghost"
                      size="sm"
                      onClick={() => onStudentSelect(record)}
                      className="text-[var(--school-blue-text)]"
                    >
                      {record.studentName}
                    </SchoolGlassButton>
                  ) : (
                    record.studentName
                  )}
                </td>
                <td>{(studentDetails ? record.studentUsername : record.className) || "—"}</td>
                <td>{record.teacherName}</td>
                <td title={dateFormatter.format(new Date(record.startsAt))}>
                  {(approved ? compactDate : dateFormatter).format(new Date(record.startsAt))}
                </td>
                {!approved && <td>{reportStatuses[record.status as keyof typeof reportStatuses] ?? record.status}</td>}
                {!approved && <td>{formatHourTenths(record.estimatedHourTenths)}</td>}
                <td>{record.status === "approved" ? formatHourTenths(record.approvedHourTenths) : "—"}</td>
                {approved && (
                  <td title={record.approvedAt ? dateFormatter.format(new Date(record.approvedAt)) : undefined}>
                    {record.approvedAt ? compactDate.format(new Date(record.approvedAt)) : "—"}
                  </td>
                )}
                <td>{record.exportState === "archived" ? "已归档" : record.exportState === "pending" ? "待确认导入" : "—"}</td>
                {run && (
                  <td>
                    {record.status === "approved" && <VolunteerAttendanceButton record={record} run={run} />}
                    {record.status === "approved" && <VolunteerAdjustHoursButton record={record} run={run} />}
                    {record.canRevokeReview && (
                      <VolunteerRevokeReviewButton
                        enrollmentId={record.enrollmentId}
                        reviewRevision={record.reviewRevision}
                        task={record.taskTitle}
                        student={record.studentName}
                        run={run}
                      />
                    )}
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
