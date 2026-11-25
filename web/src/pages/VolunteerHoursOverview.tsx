import { Button, Input } from "@usememos/ui";
import { CalendarDays, Clock3, Users } from "lucide-react";
import { type CSSProperties, type KeyboardEvent, useLayoutEffect, useRef, useState } from "react";
import { useVolunteerActivityDates, useVolunteerApprovedHours, type VolunteerActivityDate } from "@/hooks/useVolunteerDashboard";
import { addMonths } from "@/lib/calendar-utils";
import { getErrorMessage } from "@/lib/error";
import { formatHourTenths } from "@/lib/volunteer-hours";
import type { VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHourRecord } from "@/types/proto/api/volunteer_service_pb";
import VolunteerHourRecordTable from "./VolunteerHourRecordTable";
import VolunteerMonthPicker from "./VolunteerMonthPicker";
import VolunteerStudentHours from "./VolunteerStudentHours";

const beijingDate = new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Shanghai", dateStyle: "short" });
const dateKey = (value: string) => beijingDate.format(new Date(value));
const calendarMetrics = { activities: "活动数", students: "获批学生数", hours: "获批工时" } as const;
const countScale = [0, 1, 3, 7, Infinity];
const hourScale = [0, 10, 30, 70, Infinity];
const weekdays = ["一", "二", "三", "四", "五", "六", "日"];
type CalendarMetric = keyof typeof calendarMetrics;
type CalendarDay = { activities: VolunteerActivityDate[]; students: Set<number>; hours: number };

function Heatmap({
  year,
  month,
  days,
  metric,
  selectedDate,
  initialDate,
  onSelect,
}: {
  year: number;
  month: number;
  days: Map<string, CalendarDay>;
  metric: CalendarMetric;
  selectedDate: string;
  initialDate: string;
  onSelect: (date: string) => void;
}) {
  const scroll = useRef<HTMLDivElement>(null);
  const [focusedDate, setFocusedDate] = useState("");
  useLayoutEffect(() => {
    const region = scroll.current;
    const day = region?.querySelector(`[data-date="${initialDate}"]`);
    if (region && day && region.scrollWidth > region.clientWidth) {
      region.scrollLeft += day.getBoundingClientRect().left - region.getBoundingClientRect().left - region.clientWidth / 2;
    }
  }, [initialDate]);
  const first = new Date(Date.UTC(year, month ? month - 1 : 0, 1));
  const end = new Date(Date.UTC(year, month || 12, 1));
  const leadingDays = (first.getUTCDay() + 6) % 7;
  const dates = [];
  for (const day = new Date(first); day < end; day.setUTCDate(day.getUTCDate() + 1)) {
    const key = day.toISOString().slice(0, 10);
    const count = days.get(key);
    const value = metric === "activities" ? count?.activities.length : metric === "students" ? count?.students.size : count?.hours;
    dates.push({ key, number: day.getUTCDate(), month: day.getUTCMonth() + 1, value: value ?? 0 });
  }
  const scale = metric === "hours" ? hourScale : countScale;
  const weekCount = Math.ceil((dates.length + leadingDays) / 7);
  const tabStop = focusedDate || selectedDate || dates.find((day) => day.value > 0)?.key || dates[0].key;

  function moveDay(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    const steps: Record<string, number> = month
      ? { ArrowUp: -7, ArrowDown: 7, ArrowLeft: -1, ArrowRight: 1 }
      : { ArrowUp: -1, ArrowDown: 1, ArrowLeft: -7, ArrowRight: 7 };
    const step = steps[event.key];
    if (step === undefined) return;
    event.preventDefault();
    const next = Math.min(dates.length - 1, Math.max(0, index + step));
    event.currentTarget.closest(".school-heatmap-weeks")?.querySelector<HTMLButtonElement>(`[data-day-index="${next}"]`)?.focus();
  }

  return (
    <div ref={scroll} className="school-heatmap-scroll" role="region" aria-label={`${year} 年${month ? ` ${month} 月` : ""}活动热力图`}>
      <div className={month ? "school-heatmap-monthly" : "school-heatmap"}>
        {!month && (
          <div className="school-heatmap-weekdays" aria-hidden="true">
            <span>一</span>
            <span>三</span>
            <span>五</span>
            <span>日</span>
          </div>
        )}
        <div className="school-heatmap-weeks" style={{ "--weeks": weekCount } as CSSProperties}>
          {month > 0 &&
            weekdays.map((day) => (
              <span key={day} className="mu-caption text-mu-text-secondary" aria-hidden="true">
                {day}
              </span>
            ))}
          {dates.map((day, index) => {
            const week = Math.floor((index + leadingDays) / 7);
            const weekday = (index + leadingDays) % 7;
            const count = metric === "hours" ? formatHourTenths(day.value) : `${day.value} ${metric === "activities" ? "项" : "人"}`;
            const label = `${day.key} · ${calendarMetrics[metric]} ${count}`;
            const level = scale.findIndex((limit) => day.value <= limit);
            return (
              <div key={day.key} className="contents">
                {!month && day.number === 1 && (
                  <span className="school-heatmap-month mu-caption" style={{ gridColumn: week + 1 }} aria-hidden="true">
                    {day.month}月
                  </span>
                )}
                <button
                  type="button"
                  className="school-heatmap-day mu-focus"
                  data-level={level}
                  data-date={day.key}
                  data-day-index={index}
                  style={{ gridColumn: (month ? weekday : week) + 1, gridRow: (month ? week : weekday) + 2 }}
                  title={label}
                  aria-label={label}
                  aria-pressed={selectedDate === day.key}
                  tabIndex={tabStop === day.key ? 0 : -1}
                  onFocus={() => setFocusedDate(day.key)}
                  onKeyDown={(event) => moveDay(event, index)}
                  onClick={() => onSelect(day.key)}
                >
                  {month ? day.number : null}
                </button>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

export default function VolunteerHoursOverview({ dateFormatter, run }: { dateFormatter: Intl.DateTimeFormat; run: VolunteerAction }) {
  const activities = useVolunteerActivityDates();
  const approved = useVolunteerApprovedHours();
  const [year, setYear] = useState(0);
  const [month, setMonth] = useState(0);
  const [activityId, setActivityId] = useState("");
  const [search, setSearch] = useState("");
  const [studentId, setStudentId] = useState("");
  const [selectedDate, setSelectedDate] = useState("");
  const [metric, setMetric] = useState<CalendarMetric>("activities");
  const [showAll, setShowAll] = useState(false);
  const [studentView, setStudentView] = useState<VolunteerHourRecord>();
  if (studentView) {
    return <VolunteerStudentHours student={studentView} dateFormatter={dateFormatter} run={run} onBack={() => setStudentView(undefined)} />;
  }
  const error = activities.error ?? approved.error;
  if (error) {
    return (
      <p className="school-error" role="alert">
        {getErrorMessage(error)}
      </p>
    );
  }
  if (!activities.data || !approved.data) return <p role="status">正在读取活动总览…</p>;

  const today = beijingDate.format(new Date());
  const todayYear = Number(today.slice(0, 4));
  const datedActivities = activities.data.map((activity) => ({ activity, day: dateKey(activity.startsAt) }));
  const yearsWithActivities = new Set(datedActivities.map(({ day }) => Number(day.slice(0, 4))));
  const years = [...new Set([todayYear, ...yearsWithActivities, ...(year ? [year] : [])])].sort((a, b) => b - a);
  const currentYear =
    year || (yearsWithActivities.has(todayYear) ? todayYear : (years.find((option) => yearsWithActivities.has(option)) ?? todayYear));
  const yearActivities = datedActivities.filter(({ day }) => day.startsWith(String(currentYear)));
  const visibleActivities = month ? yearActivities.filter(({ day }) => Number(day.slice(5, 7)) === month) : yearActivities;
  const activityOptions = visibleActivities.map(({ activity }) => activity);
  const activeActivityId = activityOptions.some((activity) => activity.id === Number(activityId)) ? activityId : "";
  const projectIds = new Set(activityOptions.filter(({ id }) => !activeActivityId || id === Number(activeActivityId)).map(({ id }) => id));
  const terms = search.toLowerCase().trim().split(/\s+/).filter(Boolean);
  const studentFilter = terms.length > 0 || studentId !== "";
  const activityRecords = approved.data.records.filter((record) => projectIds.has(record.taskId));
  const matchingRecords = activityRecords.filter((record) =>
    terms.every((term) => [record.studentName, record.studentUsername].some((value) => value.toLowerCase().includes(term))),
  );
  const students = new Map(matchingRecords.map((record) => [record.studentId, record]));
  const studentOptions = [...students.values()].sort(
    (a, b) => a.studentName.localeCompare(b.studentName, "zh-CN") || a.studentUsername.localeCompare(b.studentUsername),
  );
  const records = matchingRecords.filter((record) => !studentId || record.studentId === Number(studentId));
  const matchingProjectIds = studentFilter ? new Set(records.map((record) => record.taskId)) : projectIds;
  const days = new Map<string, CalendarDay>();
  let activityCount = 0;
  for (const { activity, day } of visibleActivities) {
    if (!matchingProjectIds.has(activity.id)) continue;
    let bucket = days.get(day);
    if (!bucket) {
      bucket = { activities: [], students: new Set(), hours: 0 };
      days.set(day, bucket);
    }
    bucket.activities.push(activity);
    activityCount++;
  }
  let hours = 0;
  const studentTotals = new Map<number, { record: VolunteerHourRecord; hours: number; tasks: number }>();
  for (const record of records) {
    const day = days.get(dateKey(record.startsAt));
    day?.students.add(record.studentId);
    if (day) day.hours += record.approvedHourTenths;
    hours += record.approvedHourTenths;
    if (!studentFilter) continue;
    const total = studentTotals.get(record.studentId);
    if (total) {
      total.hours += record.approvedHourTenths;
      total.tasks++;
    } else {
      studentTotals.set(record.studentId, { record, hours: record.approvedHourTenths, tasks: 1 });
    }
  }
  const details = (selectedDate ? records.filter((record) => dateKey(record.startsAt) === selectedDate) : [...records]).sort((a, b) =>
    b.startsAt.localeCompare(a.startsAt),
  );
  const dateActivities = days.get(selectedDate)?.activities ?? [];
  const summary = [
    { label: "志愿活动", value: `${activityCount} 项`, icon: CalendarDays },
    { label: "获批学生", value: `${new Set(records.map((record) => record.studentId)).size} 人`, icon: Users },
    { label: "获批工时", value: formatHourTenths(hours), icon: Clock3 },
  ];
  const scale = metric === "hours" ? hourScale : countScale;
  const formatBoundary = (value: number) => (metric === "hours" && value !== 0 ? (value / 10).toFixed(1) : String(value));

  function selectPeriod(nextYear: number, nextMonth: number) {
    setYear(nextYear);
    setMonth(nextMonth);
    setActivityId("");
    setStudentId("");
    setSelectedDate("");
    setShowAll(false);
  }
  return (
    <div className="school-report-sections">
      <div className="school-overview-filters">
        <div>
          <label htmlFor="volunteer-overview-year">年度</label>
          <select id="volunteer-overview-year" value={currentYear} onChange={(event) => selectPeriod(Number(event.target.value), month)}>
            {years.map((option) => (
              <option key={option} value={option}>
                {option} 年
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor="volunteer-overview-activity">志愿活动</label>
          <select
            id="volunteer-overview-activity"
            value={activeActivityId}
            onChange={(event) => {
              setActivityId(event.target.value);
              setStudentId("");
              setSelectedDate("");
              setShowAll(false);
            }}
          >
            <option value="">全部活动</option>
            {activityOptions.map((activity) => (
              <option key={activity.id} value={activity.id}>
                {activity.title} · {dateKey(activity.startsAt)}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor="volunteer-overview-search">搜索学生</label>
          <Input
            id="volunteer-overview-search"
            type="search"
            placeholder="输入姓名或学号"
            value={search}
            onChange={(event) => {
              setSearch(event.target.value);
              setStudentId("");
              setSelectedDate("");
              setShowAll(false);
            }}
          />
        </div>
        <div>
          <label htmlFor="volunteer-overview-student">学生档案</label>
          <select
            id="volunteer-overview-student"
            value={studentId}
            onChange={(event) => {
              setStudentId(event.target.value);
              setSelectedDate("");
              setShowAll(false);
            }}
          >
            <option value="">{studentOptions.length === 0 ? "没有匹配学生" : "全部匹配学生"}</option>
            {studentOptions.map((student) => (
              <option key={student.studentId} value={student.studentId}>
                {student.studentName} · {student.studentUsername}
              </option>
            ))}
          </select>
        </div>
      </div>
      <dl className="school-overview-summary">
        {summary.map(({ label, value, icon: Icon }) => (
          <div className="school-card" key={label}>
            <dt className="mu-label">
              <span className="school-overview-icon">
                <Icon className="mu-icon" aria-hidden="true" />
              </span>
              {label}
            </dt>
            <dd className="mu-heading">{value}</dd>
          </div>
        ))}
      </dl>
      <section className="school-card school-calendar">
        <div className="school-overview-heading">
          <div>
            <h2 className="mu-label">明德书院活动分布</h2>
            <p className="mu-body text-mu-text-secondary">按北京时间的活动日期统计，选择日期查看活动及获批记录。</p>
          </div>
          <div className="school-calendar-metric">
            <label className="mu-label" htmlFor="volunteer-overview-metric">
              热力指标
            </label>
            <select id="volunteer-overview-metric" value={metric} onChange={(event) => setMetric(event.target.value as CalendarMetric)}>
              {Object.entries(calendarMetrics).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
          </div>
        </div>
        <VolunteerMonthPicker
          year={currentYear}
          month={month}
          activeMonths={new Set(yearActivities.map(({ day }) => Number(day.slice(5, 7))))}
          onSelect={(value) => selectPeriod(currentYear, value)}
          onMove={(step) => {
            const next = addMonths(`${currentYear}-${String(month).padStart(2, "0")}`, step);
            selectPeriod(Number(next.slice(0, 4)), Number(next.slice(5, 7)));
          }}
          onCurrentMonth={() => selectPeriod(todayYear, Number(today.slice(5, 7)))}
        />
        <Heatmap
          key={`${currentYear}-${month}`}
          year={currentYear}
          month={month}
          days={days}
          metric={metric}
          selectedDate={selectedDate}
          initialDate={visibleActivities[0]?.day ?? (currentYear === todayYear ? today : "")}
          onSelect={(day) => {
            setSelectedDate(day === selectedDate ? "" : day);
            setShowAll(false);
          }}
        />
        <div className="school-heatmap-legend mu-caption" role="group" aria-label={`${calendarMetrics[metric]}色阶`}>
          {scale.map((limit, level) => {
            const minimum = level === 0 ? 0 : scale[level - 1] + 1;
            const label =
              limit === Infinity
                ? `${formatBoundary(minimum)}+`
                : minimum === limit
                  ? formatBoundary(limit)
                  : `${formatBoundary(minimum)}–${formatBoundary(limit)}`;
            return (
              <span className="school-heatmap-legend-band" key={limit}>
                <span className="school-heatmap-day" data-level={level} aria-hidden="true" />
                {label}
              </span>
            );
          })}
        </div>
      </section>
      {studentFilter && (
        <section className="school-report-sections">
          <h2 className="mu-label">学生服务档案</h2>
          {studentTotals.size ? (
            <div className="school-overview-profiles">
              {[...studentTotals.values()].map(({ record, hours, tasks }) => (
                <div key={record.studentId} className="school-card">
                  <h3>{record.studentName}</h3>
                  <p className="mu-body text-mu-text-secondary">学号 {record.studentUsername}</p>
                  <p className="mu-body">
                    {tasks} 项获批活动 · {formatHourTenths(hours)}
                  </p>
                  <Button variant="neutral" size="sm" className="justify-self-start" onClick={() => setStudentView(record)}>
                    查看学生档案
                  </Button>
                </div>
              ))}
            </div>
          ) : (
            <p className="school-empty">当前年度和活动范围内没有匹配的获批学生。</p>
          )}
        </section>
      )}
      <section className="school-report-sections">
        <div className="school-overview-heading">
          <h2 className="mu-label">{selectedDate ? `${selectedDate} 活动记录` : "获批工时明细"}</h2>
          {selectedDate && (
            <Button variant="ghost" type="button" onClick={() => setSelectedDate("")}>
              清除日期
            </Button>
          )}
        </div>
        {dateActivities.length > 0 && (
          <ul className="school-activity-list">
            {dateActivities.map((activity) => (
              <li key={activity.id}>
                <CalendarDays className="mu-icon" aria-hidden="true" />
                <strong>{activity.title}</strong>
                <span className="text-mu-text-secondary">{dateFormatter.format(new Date(activity.startsAt))}</span>
              </li>
            ))}
          </ul>
        )}
        <VolunteerHourRecordTable
          records={showAll ? details : details.slice(0, 12)}
          dateFormatter={dateFormatter}
          approved
          studentDetails
          onStudentSelect={setStudentView}
        />
        {details.length > 12 && !showAll && (
          <Button variant="neutral" type="button" className="justify-self-start" onClick={() => setShowAll(true)}>
            查看全部 {details.length} 条
          </Button>
        )}
      </section>
    </div>
  );
}
