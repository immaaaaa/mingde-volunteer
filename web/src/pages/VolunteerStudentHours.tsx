import { Button } from "@usememos/ui";
import { useVolunteerHoursRecords } from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { formatHourTenths } from "@/lib/volunteer-hours";
import type { VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHourRecord } from "@/types/proto/api/volunteer_service_pb";
import VolunteerHourRecordTable from "./VolunteerHourRecordTable";

export default function VolunteerStudentHours({
  student,
  dateFormatter,
  run,
  onBack,
}: {
  student: VolunteerHourRecord;
  dateFormatter: Intl.DateTimeFormat;
  run: VolunteerAction;
  onBack: () => void;
}) {
  const { data, error } = useVolunteerHoursRecords();
  const records = data?.records.filter((record) => record.studentId === student.studentId);
  const approved = records?.filter((record) => record.status === "approved") ?? [];
  return (
    <section className="school-report-sections">
      <Button variant="neutral" className="justify-self-start" onClick={onBack}>
        返回活动总览
      </Button>
      <div className="school-card">
        <h2 className="mu-heading">{student.studentName}</h2>
        <p className="mu-body text-mu-text-secondary">
          学号 {student.studentUsername}
          {student.volunteerNumber && ` · 义工号 ${student.volunteerNumber}`}
        </p>
        {records && (
          <p className="mu-label">
            累计获批 {formatHourTenths(approved.reduce((hours, record) => hours + record.approvedHourTenths, 0))} · {approved.length}{" "}
            项获批活动
          </p>
        )}
      </div>
      <h3 className="mu-label">学生全部义工记录</h3>
      {error && (
        <p className="school-error" role="alert">
          {getErrorMessage(error)}
        </p>
      )}
      {!records && !error && <p role="status">正在读取学生记录…</p>}
      {records && <VolunteerHourRecordTable records={records} dateFormatter={dateFormatter} studentDetails run={run} />}
    </section>
  );
}
