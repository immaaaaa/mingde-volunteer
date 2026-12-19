import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Dialog, Table } from "@usememos/ui";
import { CalendarDays, Clock3, MapPin, UserRound, Users } from "lucide-react";
import { useEffect, useState } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import ConfirmDialog from "@/components/ConfirmDialog";
import { SchoolButton } from "@/components/SchoolButton";
import { SchoolGlass } from "@/components/SchoolGlass";
import VolunteerBackground from "@/components/VolunteerBackground";
import VolunteerBrand from "@/components/VolunteerBrand";
import VolunteerCheckbox from "@/components/VolunteerCheckbox";
import VolunteerCopyButton from "@/components/VolunteerCopyButton";
import VolunteerDateInput from "@/components/VolunteerDateInput";
import VolunteerGooeyNav from "@/components/VolunteerGooeyNav";
import { useVolunteerDashboard } from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { showErrorToast } from "@/lib/toast";
import { formatVolunteerMinutes } from "@/lib/volunteer-hours";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import { localVolunteerTime, volunteerDuration } from "@/lib/volunteer-time";
import type { ActivityDetail, ActivityInfo, ActivityParticipant, ActivityPosition } from "./VolunteerActivityTypes";
import VolunteerDirectHours from "./VolunteerDirectHours";
import VolunteerParticipationTimes, { participationDefaults } from "./VolunteerParticipationTimes";
import { renderSlots, slotBase } from "./VolunteerSlots";
import VolunteerStudentHours from "./VolunteerStudentHours";
import VolunteerTaskComposer from "./VolunteerTaskComposer";

const statuses: Record<string, string> = {
  pending: "待确认",
  submitted: "待审批",
  approved: "已批准",
  rejected: "已退回",
  claimed: "已领取",
  upcoming: "已领取",
  returned: "已退回",
};
const time = (value: string) => (value ? localVolunteerTime(value).replace("T", " ") : "未填写");

function earliestActivityStart(activity: ActivityInfo) {
  const starts = activity.positionsEnabled ? (activity.positions ?? []).map((position) => position.startsAt) : [];
  if (!starts.length) return activity.startsAt;
  return starts.reduce((earliest, value) => (Date.parse(value) < Date.parse(earliest) ? value : earliest));
}

function activityDuration(activity: ActivityInfo) {
  const minutes = activity.positionsEnabled ? (activity.positions ?? []).map((position) => position.minutes) : [activity.estimatedMinutes];
  if (!minutes.length) return "未填写";
  const shortest = Math.min(...minutes);
  const longest = Math.max(...minutes);
  return shortest === longest ? formatVolunteerMinutes(shortest) : `${formatVolunteerMinutes(shortest)}–${formatVolunteerMinutes(longest)}`;
}

function positionTimeRange(start: string, end: string) {
  const startText = time(start);
  const endText = time(end);
  return startText.slice(0, 10) === endText.slice(0, 10) && endText.length >= 16
    ? `${startText} — ${endText.slice(11)}`
    : `${startText} — ${endText}`;
}

function positionSummaryDates(items: ActivityPosition[]) {
  const starts = items.map((position) => position.startsAt).filter(Boolean);
  const ends = items.map((position) => position.endsAt).filter(Boolean);
  if (!starts.length || !ends.length) return "";
  const earliest = starts.reduce((value, current) => (Date.parse(current) < Date.parse(value) ? current : value));
  const latest = ends.reduce((value, current) => (Date.parse(current) > Date.parse(value) ? current : value));
  const startDate = time(earliest).slice(5, 10);
  const endDate = time(latest).slice(5, 10);
  return startDate === endDate ? startDate : `${startDate} 至 ${endDate}`;
}

function positionSummaryDuration(items: ActivityPosition[]) {
  const minutes = items.map((position) => position.minutes);
  const shortest = Math.min(...minutes);
  const longest = Math.max(...minutes);
  return shortest === longest
    ? formatVolunteerMinutes(shortest)
    : `${formatVolunteerMinutes(shortest).replace(" 小时", "")}–${formatVolunteerMinutes(longest)}`;
}

export function VolunteerActivityReview({
  record,
  activityId,
  run,
  onClose,
}: {
  record: ActivityParticipant;
  activityId: number;
  run: VolunteerAction;
  onClose: () => void;
}) {
  const [times, setTimes] = useState(() => participationDefaults(record.checkIn, record.minutes));
  const [confirmed, setConfirmed] = useState(false);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  function review(approve: boolean) {
    if (approve && !volunteerDuration(times.checkIn, times.checkOut)) return;
    setBusy(true);
    void run(
      async () => {
        const path =
          record.kind === "invitation" ? `activities/${activityId}/submissions/${record.id}/review` : `enrollments/${record.id}/review`;
        await schoolFetch(path, {
          method: "POST",
          body: JSON.stringify({
            approve,
            studentId: confirmed ? record.match?.id : 0,
            minutes: Math.round(Number(times.hours) * 60),
            checkIn: approve ? new Date(`${times.checkIn}+08:00`).toISOString() : "",
            checkOut: approve ? new Date(`${times.checkOut}+08:00`).toISOString() : "",
            ...(record.kind === "enrollment" ? { reason } : {}),
          }),
        });
        onClose();
      },
      approve ? "已批准，本次记录已计入工时。" : "已退回本次记录。",
    ).finally(() => setBusy(false));
  }
  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open && !busy) onClose();
      }}
    >
      <Dialog.Popup className="school-activity-dialog">
        <Dialog.Title>审核参与记录 · {record.name}</Dialog.Title>
        <Dialog.Description>
          学号 {record.studentNumber} · 义工号 {record.volunteerNumber}
        </Dialog.Description>
        <form
          className="school-form"
          onSubmit={(event) => {
            event.preventDefault();
            review(true);
          }}
        >
          <VolunteerParticipationTimes value={times} onChange={setTimes} hoursLabel="批准时长（小时）" disabled={!!record.position} />
          {record.position && <p className="school-muted">岗位「{record.position}」的时间与工时以岗位设置为准，审核时不可修改。</p>}
          {record.identityConflict && (
            <p role="alert" className="school-field-error">
              学号或义工号与现有档案不一致，请核对并退回重填。
            </p>
          )}
          {record.match && !record.identityConflict && (
            <label className="school-checkbox">
              <VolunteerCheckbox checked={confirmed} onChange={(event) => setConfirmed(event.target.checked)} />
              确认关联已有档案：{record.match.name} · {record.match.studentNumber} · {record.match.volunteerNumber}
            </label>
          )}
          {record.kind === "enrollment" && (
            <label>
              审核原因（退回或调整申请时长时填写）
              <input value={reason} onChange={(event) => setReason(event.target.value)} />
            </label>
          )}
          <Dialog.Footer data-school-cancel="">
            <SchoolButton type="button" variant="ghost" disabled={busy} onClick={onClose}>
              取消
            </SchoolButton>
            <SchoolButton type="button" variant="neutral" disabled={busy} onClick={() => review(false)}>
              退回
            </SchoolButton>
            <SchoolButton type="submit" disabled={busy || record.identityConflict || (!!record.match && !confirmed)}>
              批准
            </SchoolButton>
          </Dialog.Footer>
        </form>
      </Dialog.Popup>
    </Dialog.Root>
  );
}

function Signature({ activityId, record, onClose }: { activityId: number; record: ActivityParticipant; onClose: () => void }) {
  const [url, setUrl] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    let disposed = false;
    let objectUrl = "";
    void schoolFetch(`activities/${activityId}/signatures/${record.kind}/${record.id}`)
      .then((response) => response.blob())
      .then((blob) => {
        if (disposed) return;
        objectUrl = URL.createObjectURL(blob);
        setUrl(objectUrl);
      })
      .catch((cause) => {
        if (!disposed) setError(getErrorMessage(cause));
      });
    return () => {
      disposed = true;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [activityId, record.id, record.kind]);
  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <Dialog.Popup className="school-activity-dialog">
        <Dialog.Title>{record.name}的签名</Dialog.Title>
        <Dialog.Description>仅供本次活动核对及签到表使用。</Dialog.Description>
        {url && <img className="school-signature-preview" src={url} alt={`${record.name}的手写签名`} />}
        {error && <p role="alert">{error}</p>}
        <Dialog.Footer>
          <SchoolButton onClick={onClose}>关闭</SchoolButton>
        </Dialog.Footer>
      </Dialog.Popup>
    </Dialog.Root>
  );
}

function EditTimes({
  activityId,
  record,
  run,
  onClose,
}: {
  activityId: number;
  record: ActivityParticipant;
  run: VolunteerAction;
  onClose: () => void;
}) {
  const [times, setTimes] = useState(() => ({
    ...participationDefaults(record.checkIn, record.minutes),
    checkOut: localVolunteerTime(record.checkOut),
  }));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open && !busy) onClose();
      }}
    >
      <Dialog.Popup className="school-activity-dialog">
        <Dialog.Title>编辑时间 · {record.name}</Dialog.Title>
        <Dialog.Description>
          {record.status === "approved"
            ? "保存后同步调整已批准工时，保留原签名。已有导出材料请重新核对。"
            : "只修改本次时间与工时，保存后仍保留原审核状态。"}
        </Dialog.Description>
        <form
          className="school-form"
          onSubmit={(event) => {
            event.preventDefault();
            const duration = volunteerDuration(times.checkIn, times.checkOut);
            if (!duration || Math.round(Number(duration) * 60) !== Math.round(Number(times.hours) * 60)) {
              setError("请填写一致的签到、签退时间和工时，总时长不超过 24 小时。");
              return;
            }
            setError("");
            setBusy(true);
            void run(async () => {
              await schoolFetch(`activities/${activityId}/participants/${record.kind}/${record.id}/times`, {
                method: "PUT",
                body: JSON.stringify({
                  checkIn: new Date(`${times.checkIn}+08:00`).toISOString(),
                  checkOut: new Date(`${times.checkOut}+08:00`).toISOString(),
                  minutes: Math.round(Number(times.hours) * 60),
                  expectedCheckIn: record.checkIn,
                  expectedCheckOut: record.checkOut,
                  expectedMinutes: record.minutes,
                  expectedStatus: record.status,
                }),
              });
              onClose();
            }, "时间与工时已保存。").finally(() => setBusy(false));
          }}
        >
          <VolunteerParticipationTimes value={times} onChange={setTimes} hoursLabel="工时（小时）" />
          {error && (
            <p role="alert" className="school-field-error">
              {error}
            </p>
          )}
          <Dialog.Footer data-school-cancel="">
            <SchoolButton type="button" variant="ghost" onClick={onClose} disabled={busy}>
              取消
            </SchoolButton>
            <SchoolButton type="submit" disabled={busy}>
              保存修改
            </SchoolButton>
          </Dialog.Footer>
        </form>
      </Dialog.Popup>
    </Dialog.Root>
  );
}

export default function VolunteerActivityDetail() {
  const { id } = useParams();
  const activityId = Number(id);
  const [search] = useSearchParams();
  const client = useQueryClient();
  const dashboard = useVolunteerDashboard();
  const task = dashboard.data?.tasks.find((item) => item.id === activityId);
  const canManageVisibility = dashboard.data?.role === "admin" || dashboard.data?.role === "teacher";
  const [editingActivity, setEditingActivity] = useState(false);
  const [student, setStudent] = useState<ActivityParticipant>();
  const [deletingActivity, setDeletingActivity] = useState(false);
  const { data, error, isPending } = useQuery({
    queryKey: ["volunteer-activity", activityId],
    queryFn: async (): Promise<ActivityDetail> => (await schoolFetch(`activities/${activityId}`)).json(),
    refetchInterval: 30_000,
  });
  const [adding, setAdding] = useState(search.get("add") === "invite");
  const [mode, setMode] = useState<"" | "direct" | "invite">(search.get("add") === "invite" ? "invite" : "");
  useEffect(() => {
    if (adding) document.getElementById("school-activity-entry")?.scrollIntoView({ block: "start", behavior: "instant" });
  }, [adding, mode]);
  const [reviewing, setReviewing] = useState<ActivityParticipant>();
  const [editing, setEditing] = useState<ActivityParticipant>();
  const [deletingRecord, setDeletingRecord] = useState<ActivityParticipant>();
  const [signature, setSignature] = useState<ActivityParticipant>();
  const [deadline, setDeadline] = useState(() => localVolunteerTime(new Date(Date.now() + 7 * 86400_000).toISOString()));
  const [link, setLink] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const run: VolunteerAction = async (operation, message) => {
    setBusy(true);
    try {
      await operation();
      await Promise.all([
        client.invalidateQueries({ queryKey: ["volunteer-activity", activityId] }),
        client.invalidateQueries({ queryKey: ["volunteer-dashboard"] }),
        client.invalidateQueries({ queryKey: ["volunteer-todos"] }),
        client.invalidateQueries({ queryKey: ["volunteer-hours"] }),
        client.invalidateQueries({ queryKey: ["volunteer-activity-reviews"] }),
      ]);
      setNotice(message);
    } catch (cause) {
      showErrorToast(getErrorMessage(cause));
    } finally {
      setBusy(false);
    }
  };
  const records = data?.records ?? [];
  const pending = records.filter((row) => row.canReview);
  const batchEligible = pending.filter((row) => !row.match && !row.identityConflict);
  async function approvePending() {
    if (busy || !batchEligible.length) return;
    setBusy(true);
    let approved = 0;
    const failures: string[] = [];
    try {
      for (const row of batchEligible) {
        try {
          await schoolFetch(
            row.kind === "invitation" ? `activities/${activityId}/submissions/${row.id}/review` : `enrollments/${row.id}/review`,
            {
              method: "POST",
              body: JSON.stringify({
                approve: true,
                minutes: row.minutes,
                checkIn: row.checkIn,
                checkOut: row.checkOut,
                ...(row.kind === "invitation" ? { studentId: 0 } : { reason: "" }),
              }),
            },
          );
          approved++;
        } catch (cause) {
          failures.push(`${row.name}：${getErrorMessage(cause)}`);
        }
      }
      await Promise.all([
        client.invalidateQueries({ queryKey: ["volunteer-activity", activityId] }),
        client.invalidateQueries({ queryKey: ["volunteer-dashboard"] }),
        client.invalidateQueries({ queryKey: ["volunteer-todos"] }),
        client.invalidateQueries({ queryKey: ["volunteer-hours"] }),
        client.invalidateQueries({ queryKey: ["volunteer-activity-reviews"] }),
      ]);
      setNotice(
        `已批准 ${approved} 条。${pending.length > batchEligible.length ? "有关联确认或身份冲突的记录，请单独审核。" : ""}${failures.length ? `未批准：${failures.join("；")}` : ""}`,
      );
    } catch (cause) {
      showErrorToast(`已批准 ${approved} 条，刷新失败：${getErrorMessage(cause)}`);
    } finally {
      setBusy(false);
    }
  }
  if (student && canManageVisibility && data?.canViewRoster) {
    return (
      <main className="school-shell school-activity-page">
        <VolunteerBackground />
        <VolunteerStudentHours
          student={{
            studentId: student.studentId,
            studentName: student.name,
            studentUsername: student.studentNumber,
            volunteerNumber: student.volunteerNumber,
          }}
          dateFormatter={new Intl.DateTimeFormat("zh-CN", { timeZone: "Asia/Shanghai", dateStyle: "short", timeStyle: "short" })}
          run={run}
          backLabel="返回活动详情"
          onBack={() => setStudent(undefined)}
        />
      </main>
    );
  }
  const participants = new Set(records.map((row) => (row.studentId ? `student:${row.studentId}` : `external:${row.studentNumber}`))).size;
  return (
    <main className="school-shell school-activity-page">
      <VolunteerBackground />
      <header className="school-activity-top">
        <VolunteerBrand />
        <a className="school-text-link" href="/">
          返回任务广场
        </a>
      </header>
      <section className="school-page-title">
        <h1>{data?.activity.title ?? "活动详情"}</h1>
      </section>
      {isPending && <p role="status">正在加载活动…</p>}
      {error && (
        <p role="alert" className="school-field-error">
          {getErrorMessage(error)}
        </p>
      )}
      {notice && (
        <p role="status" className="school-notice">
          {notice}
        </p>
      )}
      {data && (
        <>
          {editingActivity && task ? (
            <VolunteerTaskComposer task={task} run={run} onClose={() => setEditingActivity(false)} />
          ) : (
            <section className="school-card school-activity-summary" data-glass-host>
              <SchoolGlass />
              <div className="school-activity-info-heading">
                <h2>活动信息</h2>
                {task && canManageVisibility && (
                  <div className="school-activity-management">
                    <SchoolButton
                      variant="ghost"
                      disabled={busy}
                      onClick={() =>
                        void run(
                          () =>
                            schoolFetch(`tasks/${task.id}/visibility`, { method: "PUT", body: JSON.stringify({ hidden: !task.hidden }) }),
                          task.hidden ? "任务已显示。" : "任务已隐藏。",
                        )
                      }
                    >
                      {task.hidden ? "显示" : "隐藏"}
                    </SchoolButton>
                    {task.canEdit && (
                      <>
                        <SchoolButton variant="ghost" disabled={busy} onClick={() => setEditingActivity(true)}>
                          修改
                        </SchoolButton>
                        <SchoolButton variant="ghost" disabled={busy} onClick={() => setDeletingActivity(true)}>
                          删除
                        </SchoolButton>
                      </>
                    )}
                  </div>
                )}
              </div>
              {data.activity.description && <p className="school-activity-description">{data.activity.description}</p>}
              <div className="school-activity-meta-columns">
                <dl className="school-meta school-activity-meta">
                  {(!data.activity.allowRepeat || data.activity.positionsEnabled) && (
                    <div>
                      <dt>
                        <CalendarDays className="mu-icon-sm" aria-hidden="true" />
                        {data.activity.positionsEnabled ? "最早岗位" : "活动时间"}
                      </dt>
                      <dd>{time(earliestActivityStart(data.activity))}</dd>
                    </div>
                  )}
                  <div>
                    <dt>
                      <CalendarDays className="mu-icon-sm" aria-hidden="true" />
                      {data.activity.allowRepeat && !data.activity.positionsEnabled ? "登记截止" : "报名截止"}
                    </dt>
                    <dd>{data.activity.deadline ? time(data.activity.deadline) : "未填写"}</dd>
                  </div>
                  {data.activity.allowRepeat && (
                    <div>
                      <dt>
                        <CalendarDays className="mu-icon-sm" aria-hidden="true" />
                        参与日期
                      </dt>
                      <dd>
                        {data.activity.participationStart} 至 {data.activity.participationEnd}
                      </dd>
                    </div>
                  )}
                </dl>
                <dl className="school-meta school-activity-meta">
                  <div>
                    <dt>
                      <MapPin className="mu-icon-sm" aria-hidden="true" />
                      地点
                    </dt>
                    <dd>{data.activity.location || "未填写"}</dd>
                  </div>
                  <div>
                    <dt>
                      <Clock3 className="mu-icon-sm" aria-hidden="true" />
                      {data.activity.allowRepeat && !data.activity.positionsEnabled ? "每次参考工时" : "预计工时"}
                    </dt>
                    <dd>{activityDuration(data.activity)}</dd>
                  </div>
                  <div>
                    <dt>
                      <UserRound className="mu-icon-sm" aria-hidden="true" />
                      发布老师
                    </dt>
                    <dd>{data.activity.teacherName || "未填写"}</dd>
                  </div>
                </dl>
                <dl className="school-meta school-activity-meta school-activity-meta-stats">
                  <div>
                    <dt>
                      <Users className="mu-icon-sm" aria-hidden="true" />
                      参与情况
                    </dt>
                    <dd>
                      {participants} 人参与 · {records.length} 条记录 · 已批准总工时{" "}
                      {formatVolunteerMinutes(
                        records.filter((row) => row.status === "approved").reduce((total, row) => total + row.minutes, 0),
                      )}
                    </dd>
                  </div>
                </dl>
              </div>
              {data.activity.positionsEnabled && (
                <div className="school-activity-positions">
                  <p className="school-muted">活动时间以所选岗位为准，岗位时长即默认工时。</p>
                  <div className="school-positions">
                    {renderSlots(
                      data.activity.positions ?? [],
                      data.activity.allowRepeat,
                      (position) => (
                        <div className="school-position-row" key={position.id}>
                          <strong>{slotBase(position.name)}</strong>
                          <span className="school-position-time school-position-window">
                            {positionTimeRange(position.startsAt, position.endsAt)}
                          </span>
                          <span className="school-position-time school-position-duration">{formatVolunteerMinutes(position.minutes)}</span>
                          <span className="school-position-quota">
                            {position.claimed} / {position.capacity} 人{position.claimedByMe ? " · 已报名" : ""}
                          </span>
                        </div>
                      ),
                      (name, items) => {
                        const dates = positionSummaryDates(items);
                        return (
                          <>
                            <strong>{name}</strong>
                            <span className="school-position-time school-position-window">
                              {items.length} 个时段{dates ? `（${dates}）` : ""}
                            </span>
                            <span className="school-position-time school-position-duration">{positionSummaryDuration(items)}</span>
                            <span className="school-position-quota">
                              {items.reduce((total, item) => total + item.claimed, 0)} /{" "}
                              {items.reduce((total, item) => total + item.capacity, 0)} 人
                            </span>
                          </>
                        );
                      },
                    )}
                  </div>
                </div>
              )}
            </section>
          )}
          <section className="school-card school-form" data-glass-host>
            <SchoolGlass />
            <div className="school-activity-heading">
              <div>
                <h2>{data.canViewRoster ? "参与记录" : "我的参与记录"}</h2>
              </div>
              <div className="school-actions">
                {pending.length > 0 && (
                  <SchoolButton disabled={busy || batchEligible.length === 0} onClick={() => void approvePending()}>
                    一键批准
                  </SchoolButton>
                )}
                {data.canAdd && (
                  <SchoolButton
                    variant={adding ? "ghost" : "neutral"}
                    aria-expanded={adding}
                    onClick={() => {
                      setAdding(!adding);
                      setMode("direct");
                    }}
                  >
                    {adding ? "收起" : "直接录入"}
                  </SchoolButton>
                )}
              </div>
            </div>
            {!data.canViewRoster && <p className="school-muted">此处仅显示你自己的记录。</p>}
            {pending.some((row) => row.match || row.identityConflict) && (
              <p className="school-muted">需关联已有档案或身份信息有冲突的记录，请单独审核确认。</p>
            )}
            {!records.length && !adding && <p className="school-empty">暂无参与记录。</p>}
            {records.length > 0 && (
              <div className="school-participant-table-scroll" role="region" aria-label="参与记录表格" tabIndex={0}>
                <Table.Root className="school-participant-table">
                  <Table.Header>
                    <Table.Row>
                      {[
                        "姓名",
                        ...(data.activity.positionsEnabled ? ["岗位"] : []),
                        "义工号",
                        "服务日期",
                        "签到—签退",
                        "工时",
                        "手机号",
                        "状态",
                        "操作",
                      ].map((label) => (
                        <Table.Head key={label} scope="col">
                          {label}
                        </Table.Head>
                      ))}
                    </Table.Row>
                  </Table.Header>
                  <Table.Body>
                    {records.map((row) => {
                      const start = localVolunteerTime(row.checkIn);
                      const end = localVolunteerTime(row.checkOut);
                      return (
                        <Table.Row key={`${row.kind}-${row.id}`}>
                          <Table.Cell>
                            {canManageVisibility && data.canViewRoster && row.studentId > 0 ? (
                              <button type="button" className="school-student-name" onClick={() => setStudent(row)}>
                                {row.name}
                              </button>
                            ) : (
                              <strong>{row.name}</strong>
                            )}
                            <small className="school-participant-number">学号 {row.studentNumber || "未填写"}</small>
                          </Table.Cell>
                          {data.activity.positionsEnabled && <Table.Cell>{row.position || "未填写"}</Table.Cell>}
                          <Table.Cell>{row.volunteerNumber || "未填写"}</Table.Cell>
                          <Table.Cell>{start.slice(0, 10)}</Table.Cell>
                          <Table.Cell>
                            {start.slice(11, 16)}—{end.slice(11, 16)}
                            {start.slice(0, 10) !== end.slice(0, 10) && "（次日）"}
                          </Table.Cell>
                          <Table.Cell>{(row.minutes / 60).toFixed(1)}</Table.Cell>
                          <Table.Cell>{row.phone || "未填写"}</Table.Cell>
                          <Table.Cell>
                            <span className="school-participant-status">{statuses[row.status] ?? row.status}</span>
                          </Table.Cell>
                          <Table.Cell>
                            <div className="school-inline-actions">
                              {row.canEdit && (
                                <>
                                  <SchoolButton variant="neutral" onClick={() => setEditing(row)}>
                                    编辑
                                  </SchoolButton>
                                  <SchoolButton
                                    variant="ghost"
                                    aria-label="删除参与记录"
                                    disabled={busy}
                                    onClick={() => setDeletingRecord(row)}
                                  >
                                    删除
                                  </SchoolButton>
                                </>
                              )}
                              {row.hasSignature ? (
                                <SchoolButton variant="ghost" onClick={() => setSignature(row)}>
                                  查看签名
                                </SchoolButton>
                              ) : row.signatureRequired ? (
                                <span className="school-muted">待补签</span>
                              ) : null}
                              {row.canReview && <SchoolButton onClick={() => setReviewing(row)}>审核记录</SchoolButton>}
                            </div>
                          </Table.Cell>
                        </Table.Row>
                      );
                    })}
                  </Table.Body>
                </Table.Root>
              </div>
            )}
            <div id="school-activity-entry">
              {adding && data.canAdd && (
                <section className="school-activity-add">
                  <VolunteerGooeyNav aria-label="录入方式" selectionMode="toggle">
                    <SchoolButton
                      aria-pressed={mode === "direct"}
                      variant={mode === "direct" ? "primary" : "ghost"}
                      onClick={() => setMode("direct")}
                    >
                      直接录入系统内学生
                    </SchoolButton>
                    {data.canInvite && (
                      <SchoolButton
                        aria-pressed={mode === "invite"}
                        variant={mode === "invite" ? "primary" : "ghost"}
                        onClick={() => setMode("invite")}
                      >
                        其他人员 · 邀请填写
                      </SchoolButton>
                    )}
                  </VolunteerGooeyNav>
                  {mode === "invite" && data.activity.positionsEnabled && (
                    <p className="school-entry-note school-muted">该活动已开启岗位分配，邀请填写时需选择岗位；岗位名额满后不能提交。</p>
                  )}
                  {mode === "direct" && (
                    <VolunteerDirectHours fixedTaskId={activityId} delegated={dashboard.data?.role === "student"} run={run} />
                  )}
                  {mode === "invite" && data.canInvite && (
                    <form
                      className="school-form school-entry-form school-entry-invite"
                      onSubmit={(event) => {
                        event.preventDefault();
                        void run(async () => {
                          const result: { path: string } = await (
                            await schoolFetch(`activities/${activityId}/invitation`, {
                              method: "POST",
                              body: JSON.stringify({ expiresAt: new Date(`${deadline}+08:00`).toISOString() }),
                            })
                          ).json();
                          setLink(`${window.location.origin}${result.path}`);
                        }, "邀请链接已生成。");
                      }}
                    >
                      <p>填写者无需注册，提交后在本页等待确认，批准后计入工时。请仅向本次活动参与者分享链接。</p>
                      <label>
                        链接截止时间（北京时间）
                        <VolunteerDateInput
                          required
                          type="datetime-local"
                          value={deadline}
                          onValueChange={(nextValue) => setDeadline(nextValue)}
                        />
                      </label>
                      {data.invitation && (
                        <p>当前链接有效至 {time(data.invitation.expiresAt)}。重新生成会使旧链接失效，已提交的记录保留。</p>
                      )}
                      <div className="school-entry-actions">
                        <SchoolButton type="submit" disabled={busy}>
                          {data.invitation ? "重新生成链接" : "生成邀请链接"}
                        </SchoolButton>
                        {data.invitation && (
                          <SchoolButton
                            type="button"
                            variant="neutral"
                            disabled={busy}
                            onClick={() =>
                              void run(async () => {
                                await schoolFetch(`activities/${activityId}/invitation`, { method: "DELETE" });
                                setLink("");
                              }, "邀请已关闭，已提交记录仍可审核。")
                            }
                          >
                            关闭邀请
                          </SchoolButton>
                        )}
                      </div>
                      {link && (
                        <label>
                          邀请链接
                          <input readOnly value={link} onFocus={(event) => event.target.select()} />
                          <VolunteerCopyButton label="复制链接" text={link} />
                        </label>
                      )}
                    </form>
                  )}
                </section>
              )}
            </div>
          </section>
        </>
      )}
      {reviewing && (
        <VolunteerActivityReview record={reviewing} activityId={activityId} run={run} onClose={() => setReviewing(undefined)} />
      )}
      {signature && <Signature activityId={activityId} record={signature} onClose={() => setSignature(undefined)} />}
      {editing && <EditTimes activityId={activityId} record={editing} run={run} onClose={() => setEditing(undefined)} />}
      {deletingRecord && (
        <ConfirmDialog
          open
          onOpenChange={(open) => {
            if (!open) setDeletingRecord(undefined);
          }}
          title="删除参与记录？"
          description={
            deletingRecord.kind === "enrollment"
              ? "删除后，这条记录及其工时、证明和导出关联将一并移除，并在该学生的待办中通知。此操作不可撤销。"
              : "删除后，这条邀请报名记录将一并移除。此操作不可撤销。"
          }
          confirmLabel="确认删除"
          cancelLabel="取消"
          confirmVariant="danger"
          onConfirm={() =>
            run(async () => {
              await schoolFetch(`activities/${activityId}/participants/${deletingRecord.kind}/${deletingRecord.id}`, { method: "DELETE" });
              setDeletingRecord(undefined);
            }, "参与记录已删除。")
          }
        />
      )}
      {task?.canEdit && (
        <ConfirmDialog
          open={deletingActivity}
          onOpenChange={setDeletingActivity}
          title="删除任务？"
          description="任务将从广场移除，停止报名和新的完成申请。已提交的申请仍可审批，已批准工时会保留。"
          confirmLabel="确认删除"
          cancelLabel="取消"
          confirmVariant="danger"
          onConfirm={() =>
            run(async () => {
              await schoolFetch(`tasks/${task.id}`, { method: "DELETE" });
              setDeletingActivity(false);
            }, "任务已删除。")
          }
        />
      )}
    </main>
  );
}
