import { Input } from "@usememos/ui";
import { CalendarDays, Clock3, Search, Users } from "lucide-react";
import { useState } from "react";
import { ACTIVITY_CHIP_TINTS, type ActivityLevel, type CalendarData, MonthCalendar } from "@/components/ActivityCalendar";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { SchoolGlassField } from "@/components/SchoolGlassField";
import { MonthNavigator } from "@/components/StatisticsView/MonthNavigator";
import VolunteerMonthPicker from "@/components/VolunteerMonthPicker";
import VolunteerSelect from "@/components/VolunteerSelect";
import VolunteerYearPicker from "@/components/VolunteerYearPicker";
import { useVolunteerActivityDates, useVolunteerApprovedHours, type VolunteerActivityDate } from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { formatHourTenths } from "@/lib/volunteer-hours";
import type { VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHourRecord } from "@/types/proto/api/volunteer_service_pb";
import VolunteerHourRecordTable from "./VolunteerHourRecordTable";
import VolunteerStudentHours from "./VolunteerStudentHours";

const beijingDate = new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Shanghai", dateStyle: "short" });
const dateKey = (value: string) => beijingDate.format(new Date(value));
/** Turns a `2026-03` or `2026-03-05` selection key into the Chinese label the card heading expects. */
const selectionLabel = (value: string) => {
  const [yearPart, monthPart, dayPart] = value.split("-");
  if (!monthPart) return value;
  const monthLabel = `${yearPart}年${Number(monthPart)}月`;
  return dayPart ? `${monthLabel}${Number(dayPart)}日` : monthLabel;
};
const calendarMetrics = { activities: "活动数", students: "获批学生数", hours: "总义工时（小时）" } as const;
const countScale = [0, 1, 3, 7, Infinity];
const hourScale = [0, 10, 30, 70, Infinity];
type CalendarMetric = keyof typeof calendarMetrics;
type CalendarDay = { activities: VolunteerActivityDate[]; students: Set<number>; hours: number };

export default function VolunteerHoursOverview({ dateFormatter, run }: { dateFormatter: Intl.DateTimeFormat; run: VolunteerAction }) {
  const activities = useVolunteerActivityDates();
  const approved = useVolunteerApprovedHours();
  const today = dateKey(new Date().toISOString());
  const [month, setMonth] = useState(today.slice(0, 7));
  const [year, setYear] = useState(today.slice(0, 4));
  const [scope, setScope] = useState<"month" | "year">("month");
  const [activityId, setActivityId] = useState("");
  const [search, setSearch] = useState("");
  const [selectedDate, setSelectedDate] = useState("");
  const [metric, setMetric] = useState<CalendarMetric>("hours");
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

  const period = scope === "year" ? year : month;
  const visibleActivities = activities.data.flatMap((activity) => {
    const day = dateKey(activity.startsAt);
    return day.startsWith(period) ? [{ activity, day }] : [];
  });
  const activityOptions = [...new Map(visibleActivities.map(({ activity }) => [activity.id, activity])).values()];
  const activeActivityId = activityOptions.some((activity) => activity.id === Number(activityId)) ? activityId : "";
  const projectIds = new Set(activityOptions.filter(({ id }) => !activeActivityId || id === Number(activeActivityId)).map(({ id }) => id));
  const terms = search.toLowerCase().trim().split(/\s+/).filter(Boolean);
  const studentFilter = terms.length > 0;
  const activityRecords = approved.data.records.filter(
    (record) => projectIds.has(record.taskId) && dateKey(record.startsAt).startsWith(period),
  );
  const matchingRecords = activityRecords.filter((record) =>
    terms.every((term) =>
      [record.studentName, record.studentUsername, record.taskTitle].some((value) => value.toLowerCase().includes(term)),
    ),
  );
  const records = matchingRecords;
  const matchingProjectIds = studentFilter ? new Set(records.map((record) => record.taskId)) : projectIds;
  const days = new Map<string, CalendarDay>();
  const countedActivities = new Set<number>();
  for (const { activity, day } of visibleActivities) {
    if (!matchingProjectIds.has(activity.id)) continue;
    let bucket = days.get(day);
    if (!bucket) {
      bucket = { activities: [], students: new Set(), hours: 0 };
      days.set(day, bucket);
    }
    bucket.activities.push(activity);
    countedActivities.add(activity.id);
  }
  let hours = 0;
  const studentTotals = new Map<number, { record: VolunteerHourRecord; hours: number; tasks: number }>();
  for (const record of records) {
    const day = days.get(dateKey(record.startsAt));
    day?.students.add(record.studentId);
    if (day) day.hours += record.approvedMinutes / 6;
    hours += record.approvedMinutes / 6;
    if (!studentFilter) continue;
    const total = studentTotals.get(record.studentId);
    if (total) {
      total.hours += record.approvedMinutes / 6;
      total.tasks++;
    } else {
      studentTotals.set(record.studentId, { record, hours: record.approvedMinutes / 6, tasks: 1 });
    }
  }
  const details = (selectedDate ? records.filter((record) => dateKey(record.startsAt).startsWith(selectedDate)) : [...records]).sort(
    (a, b) => b.startsAt.localeCompare(a.startsAt),
  );
  const dateActivities = selectedDate
    ? [...days].filter(([date]) => date.startsWith(selectedDate)).flatMap(([, day]) => day.activities)
    : [];
  const summary = [
    { label: "志愿活动", value: `${countedActivities.size} 项`, icon: CalendarDays },
    { label: "获批学生", value: `${new Set(records.map((record) => record.studentId)).size} 人`, icon: Users },
    { label: "获批工时", value: formatHourTenths(hours), icon: Clock3 },
  ];
  const calendarData: CalendarData = Object.fromEntries(
    [...days].map(([date, day]) => [
      date,
      metric === "activities" ? day.activities.length : metric === "students" ? day.students.size : day.hours,
    ]),
  );
  const scale = metric === "hours" ? hourScale : countScale;
  const formatBoundary = (value: number) => (metric === "hours" && value !== 0 ? (value / 10).toFixed(1) : String(value));

  function resetSelection() {
    setActivityId("");

    setSelectedDate("");
    setShowAll(false);
  }

  function changeMonth(value: string) {
    if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(value) || value === month) return;
    setMonth(value);
    resetSelection();
  }

  return (
    <div className="school-report-sections">
      <div className="school-overview-filters">
        <div>
          <label htmlFor="volunteer-overview-scope">统计范围</label>
          <VolunteerSelect
            id="volunteer-overview-scope"
            value={scope}
            onValueChange={(selectedValue) => {
              setScope(selectedValue === "year" ? "year" : "month");
              setMonth(today.slice(0, 7));
              resetSelection();
            }}
          >
            <option value="month">当月</option>
            <option value="year">当年</option>
          </VolunteerSelect>
        </div>
        {scope === "month" && (
          <div>
            <label htmlFor="volunteer-overview-month">月份</label>
            <VolunteerMonthPicker id="volunteer-overview-month" value={month} onValueChange={changeMonth} />
          </div>
        )}
        {scope === "year" && (
          <div>
            <label htmlFor="volunteer-overview-year">年份</label>
            <VolunteerYearPicker
              id="volunteer-overview-year"
              value={year}
              onValueChange={(value) => {
                setYear(value);
                resetSelection();
              }}
            />
          </div>
        )}
        <div>
          <label htmlFor="volunteer-overview-activity">志愿活动</label>
          <VolunteerSelect
            id="volunteer-overview-activity"
            value={activeActivityId}
            onValueChange={(selectedValue) => {
              setActivityId(selectedValue);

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
          </VolunteerSelect>
        </div>
        <div>
          <label htmlFor="volunteer-overview-search">搜索记录</label>
          <SchoolGlassField>
            <Input
              id="volunteer-overview-search"
              type="search"
              prefix={<Search className="mu-icon" aria-hidden="true" />}
              placeholder="输入学号、姓名或活动名称"
              value={search}
              onChange={(event) => {
                setSearch(event.target.value);

                setSelectedDate("");
                setShowAll(false);
              }}
            />
          </SchoolGlassField>
        </div>
      </div>
      <dl className="school-overview-summary">
        {summary.map(({ label, value, icon: Icon }) => (
          <div className="school-card" key={label} data-glass-host>
            <SchoolGlass />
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
      <div className="school-overview-body">
        <section className="school-card school-calendar" data-glass-host>
          <SchoolGlass />
          <div className="school-overview-heading">
            <div>
              <h2 className="mu-label">明德书院活动分布</h2>
            </div>
            <div className="school-calendar-metric">
              <label className="mu-label" htmlFor="volunteer-overview-metric">
                热力指标
              </label>
              <VolunteerSelect
                id="volunteer-overview-metric"
                value={metric}
                onValueChange={(selectedValue) => setMetric(selectedValue as CalendarMetric)}
              >
                {Object.entries(calendarMetrics).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </VolunteerSelect>
            </div>
          </div>
          {scope === "year" ? (
            <div id="volunteer-overview-year-grid" className="school-year-heatmap" role="group" aria-label={`${year}年月度活动分布`}>
              {Array.from({ length: 12 }, (_, index) => {
                const key = `${year}-${String(index + 1).padStart(2, "0")}`;
                const monthDays = [...days].filter(([date]) => date.startsWith(key)).map(([, day]) => day);
                const count =
                  metric === "activities"
                    ? monthDays.reduce((total, day) => total + day.activities.length, 0)
                    : metric === "hours"
                      ? monthDays.reduce((total, day) => total + day.hours, 0)
                      : new Set(monthDays.flatMap((day) => [...day.students])).size;
                const level = scale.findIndex((limit) => count <= limit) as ActivityLevel;
                const value = metric === "hours" ? formatHourTenths(count) : `${count} ${metric === "activities" ? "项" : "人"}`;
                return (
                  <button
                    key={key}
                    type="button"
                    aria-pressed={selectedDate === key}
                    aria-label={`${index + 1}月 · ${calendarMetrics[metric]} ${value}`}
                    className="school-year-month"
                    data-level={level}
                    onClick={() => {
                      setSelectedDate(selectedDate === key ? "" : key);
                      setShowAll(false);
                    }}
                  >
                    <span className="school-year-month-content">
                      <span>{index + 1}月</span>
                      <span className="mu-caption" title={value}>
                        {metric === "hours" ? (Math.round(count) / 10).toFixed(1) : value}
                      </span>
                    </span>
                  </button>
                );
              })}
            </div>
          ) : (
            <div className="school-month-calendar">
              <MonthNavigator visibleMonth={month} onMonthChange={changeMonth} />
              <MonthCalendar
                month={month}
                data={calendarData}
                today={today}
                selectedDate={selectedDate}
                getLevel={(count) => scale.findIndex((limit) => count <= limit) as ActivityLevel}
                formatDay={(count, date) =>
                  `${date} · ${calendarMetrics[metric]} ${metric === "hours" ? formatHourTenths(count) : `${count} ${metric === "activities" ? "项" : "人"}`}`
                }
                onClick={(date) => {
                  setSelectedDate(date === selectedDate ? "" : date);
                  setShowAll(false);
                }}
              />
            </div>
          )}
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
                  <span
                    className={`school-heatmap-swatch ${level === 0 ? "" : ACTIVITY_CHIP_TINTS[level as Exclude<ActivityLevel, 0>]}`}
                    aria-hidden="true"
                  />
                  {label}
                </span>
              );
            })}
          </div>
        </section>
        <div className="school-report-sections">
          {studentFilter && (
            <section className="school-report-sections">
              <h2 className="mu-label">学生服务档案</h2>
              {studentTotals.size ? (
                <div className="school-overview-profiles">
                  {[...studentTotals.values()].map(({ record, hours, tasks }) => (
                    <div key={record.studentId} className="school-card" data-glass-host>
                      <SchoolGlass />
                      <h3>{record.studentName}</h3>
                      <p className="mu-body text-mu-text-secondary">学号 {record.studentUsername}</p>
                      <p className="mu-body">
                        {tasks} 项获批活动 · {formatHourTenths(hours)}
                      </p>
                      <SchoolGlassButton variant="neutral" size="sm" className="justify-self-start" onClick={() => setStudentView(record)}>
                        查看学生档案
                      </SchoolGlassButton>
                    </div>
                  ))}
                </div>
              ) : (
                <p className="school-empty">当前筛选范围内没有匹配的获批学生。</p>
              )}
            </section>
          )}
          <section className="school-report-sections">
            <div className="school-overview-heading">
              <h2 className="mu-label">{selectedDate ? `${selectionLabel(selectedDate)} 活动记录` : "获批工时明细"}</h2>
              {selectedDate && (
                <SchoolGlassButton variant="ghost" type="button" onClick={() => setSelectedDate("")}>
                  清除日期
                </SchoolGlassButton>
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
              <SchoolGlassButton variant="neutral" type="button" className="justify-self-start" onClick={() => setShowAll(true)}>
                查看全部 {details.length} 条
              </SchoolGlassButton>
            )}
          </section>
        </div>
      </div>
    </div>
  );
}
