import { Button } from "@usememos/ui";
import { formatHourTenths } from "@/lib/volunteer-hours";
import type { VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHourRecord } from "@/types/proto/api/volunteer_service_pb";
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
  if (records.length === 0) return <p className="school-empty">目前没有符合条件的工时记录。</p>;

  return (
    <div className="school-report-table">
      <table aria-label={approved ? "已批准义工时明细" : "全部义工时记录"}>
        <thead>
          <tr>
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
              <th scope="row">{record.taskTitle}</th>
              <td>
                {onStudentSelect ? (
                  <Button variant="ghost" size="sm" onClick={() => onStudentSelect(record)} className="text-[var(--school-blue-text)]">
                    {record.studentName}
                  </Button>
                ) : (
                  record.studentName
                )}
              </td>
              <td>{(studentDetails ? record.studentUsername : record.className) || "—"}</td>
              <td>{record.teacherName}</td>
              <td>{dateFormatter.format(new Date(record.startsAt))}</td>
              {!approved && <td>{reportStatuses[record.status as keyof typeof reportStatuses] ?? record.status}</td>}
              {!approved && <td>{formatHourTenths(record.estimatedHourTenths)}</td>}
              <td>{record.status === "approved" ? formatHourTenths(record.approvedHourTenths) : "—"}</td>
              {approved && <td>{record.approvedAt ? dateFormatter.format(new Date(record.approvedAt)) : "—"}</td>}
              <td>{record.exportState === "archived" ? "已归档" : record.exportState === "pending" ? "待确认导入" : "—"}</td>
              {run && (
                <td>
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
  );
}
