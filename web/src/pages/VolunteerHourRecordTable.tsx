import { useState } from "react";
import ConfirmDialog from "@/components/ConfirmDialog";
import { SchoolButton } from "@/components/SchoolButton";
import { useVolunteerDashboard } from "@/hooks/useVolunteerDashboard";
import { formatHourTenths } from "@/lib/volunteer-hours";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHourRecord } from "@/types/proto/api/volunteer_service_pb";
import VolunteerAdjustHoursButton from "./VolunteerAdjustHoursButton";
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
  const [expandedId, setExpandedId] = useState<number>();
  const showActions = run && (!approved || records.some((record) => record.enrollmentId === expandedId));
  const [deleting, setDeleting] = useState<VolunteerHourRecord>();
  const { data: dashboard } = useVolunteerDashboard();
  const editableTasks = new Set(dashboard?.tasks.filter((task) => task.canEdit).map((task) => task.id));
  const compactDate = new Intl.DateTimeFormat("zh-CN", {
    timeZone: "Asia/Shanghai",
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
  if (records.length === 0) return <p className="school-empty">目前没有符合条件的工时记录。</p>;

  return (
    <>
      <div className="school-report-table school-hour-records">
        <table
          className={approved ? "mu-caption school-approved-table" : undefined}
          aria-label={approved ? "已批准义工时明细" : "全部义工时记录"}
        >
          <thead>
            <tr>
              <th scope="col">任务</th>
              <th scope="col">学生</th>
              {studentDetails && <th scope="col">学号</th>}
              <th scope="col">发布老师</th>
              <th scope="col">活动时间</th>
              {!approved && <th scope="col">状态</th>}
              {!approved && <th scope="col">预计工时</th>}
              <th scope="col">批准工时</th>
              {showActions && <th scope="col">操作</th>}
            </tr>
          </thead>
          <tbody>
            {records.map((record) => {
              const locked = record.exportState === "archived" && !record.canRevokeReview && dashboard?.role !== "admin";
              const expandable = approved && run && !locked;
              const expanded = expandedId === record.enrollmentId;
              function toggle() {
                setExpandedId(expanded ? undefined : record.enrollmentId);
              }
              return (
                <tr
                  key={record.enrollmentId}
                  className={expandable ? "school-expandable-record" : undefined}
                  onClick={
                    expandable
                      ? (event) => {
                          if (
                            event.currentTarget.contains(event.target as Node) &&
                            !(event.target as Element).closest("button, .school-record-actions")
                          )
                            toggle();
                        }
                      : undefined
                  }
                >
                  <th scope="row">
                    {approved ? (
                      <div className="school-approved-heading">
                        {expandable ? (
                          <button
                            type="button"
                            className="school-record-toggle"
                            aria-expanded={expanded}
                            aria-label={`${expanded ? "收起" : "展开"}操作 · ${record.taskTitle} · ${record.studentName}`}
                            onClick={toggle}
                          >
                            {record.taskTitle}
                          </button>
                        ) : (
                          record.taskTitle
                        )}
                        <span
                          className="school-approval-time"
                          title={record.approvedAt ? dateFormatter.format(new Date(record.approvedAt)) : undefined}
                        >
                          批准时间 <strong>{record.approvedAt ? compactDate.format(new Date(record.approvedAt)) : "—"}</strong>
                        </span>
                      </div>
                    ) : (
                      record.taskTitle
                    )}
                  </th>
                  <td data-label="学生">
                    {onStudentSelect ? (
                      <button type="button" className="school-student-name" onClick={() => onStudentSelect(record)}>
                        {record.studentName}
                      </button>
                    ) : (
                      record.studentName
                    )}
                  </td>
                  {studentDetails && <td data-label="学号">{record.studentUsername || "—"}</td>}
                  <td data-label="发布老师">{record.teacherName}</td>
                  <td data-label="活动时间" title={dateFormatter.format(new Date(record.startsAt))}>
                    {(approved ? compactDate : dateFormatter).format(new Date(record.startsAt))}
                  </td>
                  {!approved && <td data-label="状态">{reportStatuses[record.status as keyof typeof reportStatuses] ?? record.status}</td>}
                  {!approved && <td data-label="预计工时">{formatHourTenths(record.estimatedHourTenths)}</td>}
                  <td data-label="批准工时">{record.status === "approved" ? formatHourTenths(record.approvedHourTenths) : "—"}</td>
                  {showActions && (
                    <td className={expandable ? "school-record-options" : undefined}>
                      {!locked && (!expandable || expanded) && (
                        <div className="school-record-actions">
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
                          {editableTasks.has(record.taskId) && (
                            <SchoolButton
                              size="sm"
                              variant="ghost"
                              onClick={() => setDeleting(record)}
                              aria-label={`删除记录 · ${record.taskTitle} · ${record.studentName}`}
                            >
                              删除记录
                            </SchoolButton>
                          )}
                        </div>
                      )}
                    </td>
                  )}
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {run && deleting && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setDeleting(undefined);
          }}
          title="删除记录？"
          description={`将删除${deleting.studentName}的「${deleting.taskTitle}」参与记录及其工时、证明和导出关联，并通知学生。此操作不可撤销。`}
          confirmLabel="确认删除"
          cancelLabel="取消"
          confirmVariant="danger"
          onConfirm={() =>
            run(async () => {
              await schoolFetch(`activities/${deleting.taskId}/participants/enrollment/${deleting.enrollmentId}`, { method: "DELETE" });
              setDeleting(undefined);
            }, "参与记录已删除。")
          }
        />
      )}
    </>
  );
}
