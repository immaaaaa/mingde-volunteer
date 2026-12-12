import { useState } from "react";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import VolunteerSelect from "@/components/VolunteerSelect";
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
  backLabel = "返回活动总览",
}: {
  student: Pick<VolunteerHourRecord, "studentId" | "studentName" | "studentUsername" | "volunteerNumber">;
  backLabel?: string;
  dateFormatter: Intl.DateTimeFormat;
  run: VolunteerAction;
  onBack: () => void;
}) {
  const { data, error } = useVolunteerHoursRecords();
  const records = data?.records.filter((record) => record.studentId === student.studentId);
  const approved = records?.filter((record) => record.status === "approved") ?? [];
  const currentYear = new Intl.DateTimeFormat("en", { timeZone: "Asia/Shanghai", year: "numeric" }).format(new Date());
  const [year, setYear] = useState(currentYear);
  const years = [
    ...new Set([currentYear, ...approved.map((record) => new Date(Date.parse(record.startsAt) + 8 * 3600000).toISOString().slice(0, 4))]),
  ]
    .sort()
    .reverse();
  const monthly = Array.from({ length: 12 }, (_, index) =>
    approved
      .filter((record) =>
        new Date(Date.parse(record.startsAt) + 8 * 3600000).toISOString().startsWith(`${year}-${String(index + 1).padStart(2, "0")}`),
      )
      .reduce((total, record) => total + record.approvedMinutes, 0),
  ).map((minutes) => Math.round(minutes / 6) / 10);
  const maximum = Math.max(1, ...monthly);
  return (
    <section className="school-report-sections">
      <SchoolGlassButton variant="neutral" className="justify-self-start" onClick={onBack}>
        {backLabel}
      </SchoolGlassButton>
      <div className="school-card" data-glass-host>
        <SchoolGlass />
        <h2 className="mu-heading">{student.studentName}</h2>
        <p className="mu-body text-mu-text-secondary">
          学号 {student.studentUsername}
          {student.volunteerNumber && ` · 义工号 ${student.volunteerNumber}`}
        </p>
        {records && (
          <p className="mu-label">
            累计获批 {formatHourTenths(approved.reduce((hours, record) => hours + record.approvedMinutes / 6, 0))} · {approved.length}{" "}
            项获批活动
          </p>
        )}
      </div>
      <h3 className="mu-label">学生全部义工记录</h3>
      {records && (
        <section className="school-card" data-glass-host>
          <SchoolGlass />
          <div className="school-card-title">
            <h3>每月获批义工时</h3>
            <label>
              年份{" "}
              <VolunteerSelect value={year} onValueChange={(selectedValue) => setYear(selectedValue)}>
                {years.map((value) => (
                  <option key={value}>{value}</option>
                ))}
              </VolunteerSelect>
            </label>
          </div>
          <svg viewBox="0 0 720 230" role="img" aria-label={`${year}年每月获批工时折线图`} className="school-hours-chart">
            <title>{year}年每月获批工时</title>
            <path d="M40 20V190H690" fill="none" stroke="currentColor" opacity="0.2" />
            <polyline
              points={monthly.map((hours, index) => `${45 + index * 57},${185 - (hours / maximum) * 145}`).join(" ")}
              fill="none"
              stroke="currentColor"
            />
            {monthly.map((hours, index) => (
              <g key={index + 1}>
                <circle cx={45 + index * 57} cy={185 - (hours / maximum) * 145} r="4" fill="currentColor">
                  <title>
                    {index + 1}月 {hours.toFixed(1)} 小时
                  </title>
                </circle>
                <text x={45 + index * 57} y={175 - (hours / maximum) * 145} textAnchor="middle" fill="currentColor" fontSize="12">
                  {hours.toFixed(1)}
                </text>
                <text x={45 + index * 57} y="215" textAnchor="middle" fill="currentColor" fontSize="12">
                  {index + 1}月
                </text>
              </g>
            ))}
          </svg>
          <p className="school-muted">单位：小时 · 按活动日期归入月份</p>
        </section>
      )}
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
