import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Button, Dialog } from "@usememos/ui";
import { CalendarDays, CalendarRange, Clock3, Download, LayoutGrid, MapPin, Settings2, UserRound, Users } from "lucide-react";
import { type FormEvent, useDeferredValue, useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import ConfirmDialog from "@/components/ConfirmDialog";
import { SchoolButton } from "@/components/SchoolButton";
import { SchoolGlass } from "@/components/SchoolGlass";
import VolunteerBackground from "@/components/VolunteerBackground";
import VolunteerBrand from "@/components/VolunteerBrand";
import VolunteerDateInput from "@/components/VolunteerDateInput";
import VolunteerGooeyNav from "@/components/VolunteerGooeyNav";
import VolunteerSelect from "@/components/VolunteerSelect";
import VolunteerThemeSwitch from "@/components/VolunteerThemeSwitch";
import SplitText from "@/components/volunteer-effects/SplitText";
import { volunteerServiceClient as api } from "@/connect";
import { useAuth } from "@/contexts/AuthContext";
import { useStaticGlass } from "@/contexts/StaticGlass";
import { useVolunteerActivityReviews, volunteerActivityReviewsKey } from "@/hooks/useVolunteerActivityReviews";
import {
  useVolunteerDashboard,
  volunteerAccountsKey,
  volunteerDashboardKey,
  volunteerHoursKey,
  volunteerReviewerCandidatesKey,
} from "@/hooks/useVolunteerDashboard";
import { type VolunteerTodo, type VolunteerTodoEntry, volunteerTodosKey } from "@/hooks/useVolunteerTodos";
import { getErrorMessage } from "@/lib/error";
import { formatVolunteerMinutes } from "@/lib/volunteer-hours";
import { type VolunteerAction as Action, schoolFetch } from "@/lib/volunteer-http";
import { monthStart, type TaskPeriod, taskList, taskPeriods } from "@/lib/volunteer-task-period";
import { localVolunteerTime, volunteerCheckout, volunteerDuration, volunteerTimeStep } from "@/lib/volunteer-time";
import type { VolunteerEnrollment, VolunteerTask } from "@/types/proto/api/volunteer_service_pb";
import VolunteerAccounts from "./VolunteerAccounts";
import { AccountFields, accountValues, VolunteerNumberField } from "./VolunteerAuth";
import VolunteerBackups from "./VolunteerBackups";
import VolunteerHoursExports from "./VolunteerHoursExports";
import VolunteerHoursReport from "./VolunteerHoursReport";
import VolunteerInvitationReviews from "./VolunteerInvitationReviews";
import VolunteerParticipationDialog from "./VolunteerParticipationDialog";
import VolunteerPasswordForm from "./VolunteerPasswordForm";
import VolunteerRegistrationWindow from "./VolunteerRegistrationWindow";
import VolunteerRevokeReviewButton from "./VolunteerRevokeReviewButton";
import VolunteerSignatureDialog from "./VolunteerSignatureDialog";
import { renderSlots } from "./VolunteerSlots";
import VolunteerStudentRequest from "./VolunteerStudentRequest";
import VolunteerTaskComposer from "./VolunteerTaskComposer";
import VolunteerTodos from "./VolunteerTodos";
import VolunteerUpdate from "./VolunteerUpdate";

const images = "image/jpeg,image/png";
const statusLabels: Record<string, string> = {
  claimed: "已领取",
  submitted: "待审核",
  approved: "已批准",
  returned: "退回补交",
  cancelled: "任务已取消",
};
const roleLabels: Record<string, string> = { student: "学生", teacher: "教师", admin: "管理员" };
const dateFormatter = new Intl.DateTimeFormat("zh-CN", {
  timeZone: "Asia/Shanghai",
  year: "numeric",
  month: "numeric",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});
const clockFormatter = new Intl.DateTimeFormat("zh-CN", { timeZone: "Asia/Shanghai", hour: "2-digit", minute: "2-digit" });
const dayFormatter = new Intl.DateTimeFormat("zh-CN", { timeZone: "Asia/Shanghai", year: "numeric", month: "numeric", day: "numeric" });

function positionWindow(startsAt: string, endsAt: string) {
  const start = new Date(startsAt);
  const end = new Date(endsAt);
  const nextDay = dayFormatter.format(start) !== dayFormatter.format(end);
  return `${dateFormatter.format(start)} — ${clockFormatter.format(end)}${nextDay ? "（次日）" : ""}`;
}

function claimUntil(task: VolunteerTask) {
  const deadline = Date.parse(task.deadline);
  return task.positionsEnabled ? Math.min(deadline, Math.max(...task.positions.map((position) => Date.parse(position.endsAt)))) : deadline;
}

function taskDurationLabel(task: VolunteerTask) {
  if (!task.positionsEnabled || task.positions.length === 0) return formatVolunteerMinutes(task.estimatedMinutes);
  const minutes = task.positions.map((position) => position.minutes);
  const shortest = Math.min(...minutes);
  const longest = Math.max(...minutes);
  if (shortest === longest) return formatVolunteerMinutes(shortest);
  return `${(Math.round(shortest / 6) / 10).toFixed(1)}–${formatVolunteerMinutes(longest)}`;
}

type Tab = "tasks" | "records" | "hours" | "accounts" | "profile" | "exports";

export async function approveVolunteerBatch(entries: { label: string; operation: () => Promise<unknown> }[]) {
  const failures: string[] = [];
  let approved = 0;
  for (const entry of entries) {
    try {
      await entry.operation();
      approved += 1;
    } catch (error) {
      failures.push(`${entry.label}：${getErrorMessage(error)}`);
    }
  }
  return { approved, failures };
}

function TaskCard({
  task,
  student,
  enrollment,
  canExport,
  run,
}: {
  task: VolunteerTask;
  student: boolean;
  enrollment?: VolunteerEnrollment;
  canExport: boolean;
  run: Action;
}) {
  const [editing, setEditing] = useState(false);
  const [canceling, setCanceling] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [signing, setSigning] = useState(false);
  const [choosingPosition, setChoosingPosition] = useState(false);
  const [positionId, setPositionId] = useState(0);
  const openPositions = task.positions.filter((position) => position.claimed < position.capacity && !position.claimedByMe);
  const earliestPosition =
    task.positionsEnabled && task.positions.length
      ? task.positions.reduce((earliest, position) => (new Date(position.startsAt) < new Date(earliest.startsAt) ? position : earliest))
      : undefined;
  if (editing) return <VolunteerTaskComposer task={task} run={run} onClose={() => setEditing(false)} wide />;
  return (
    <article className="school-card school-activity-card" data-glass-host>
      <SchoolGlass />
      <div className="school-card-title">
        <h3>
          <a className="school-activity-card-link" href={`/activities/${task.id}`}>
            {task.title}
          </a>
        </h3>
        {task.hidden && <span className="school-tag">已隐藏</span>}
        <div className="school-task-badges">
          <a className="school-tag school-participant-link" href={`/activities/${task.id}`} aria-label={`查看${task.title}参与人员`}>
            {task.claimed} / {task.capacity} 人
          </a>
        </div>
      </div>
      <dl className="school-meta">
        {task.location && (
          <div>
            <dt>
              <MapPin className="mu-icon-sm" aria-hidden="true" />
              地点
            </dt>
            <dd>{task.location}</dd>
          </div>
        )}
        {task.allowRepeat && (
          <div>
            <dt>
              <CalendarRange className="mu-icon-sm" aria-hidden="true" />
              参与范围
            </dt>
            <dd>
              {task.participationStart} 至 {task.participationEnd}
            </dd>
          </div>
        )}
        {(!task.allowRepeat || task.positionsEnabled) && (
          <div>
            <dt>
              <CalendarDays className="mu-icon-sm" aria-hidden="true" />
              活动时间
            </dt>
            <dd>{dateFormatter.format(new Date(earliestPosition ? earliestPosition.startsAt : task.startsAt))}</dd>
          </div>
        )}
        <div>
          <dt>
            <CalendarDays className="mu-icon-sm" aria-hidden="true" />
            {task.allowRepeat && !task.positionsEnabled ? "登记截止" : "报名截止"}
          </dt>
          <dd>{dateFormatter.format(new Date(task.deadline))}</dd>
        </div>
        <div>
          <dt>
            <Clock3 className="mu-icon-sm" aria-hidden="true" />
            {task.allowRepeat && !task.positionsEnabled ? "每次参考工时" : "预计工时"}
          </dt>
          <dd>{taskDurationLabel(task)}</dd>
        </div>
        <div>
          <dt>
            <UserRound className="mu-icon-sm" aria-hidden="true" />
            发布老师
          </dt>
          <dd>{task.teacherName}</dd>
        </div>
        {task.reviewerName && (
          <div>
            <dt>
              <Users className="mu-icon-sm" aria-hidden="true" />
              负责学生
            </dt>
            <dd>{task.reviewerName}</dd>
          </div>
        )}
      </dl>
      {canExport && task.canEdit && (
        <div className="school-actions">
          <SchoolButton
            variant="ghost"
            onClick={() =>
              void run(
                () => schoolFetch(`tasks/${task.id}/visibility`, { method: "PUT", body: JSON.stringify({ hidden: !task.hidden }) }),
                task.hidden ? "任务已显示。" : "任务已隐藏。",
              )
            }
          >
            {task.hidden ? "显示到广场" : "在广场隐藏"}
          </SchoolButton>
          <SchoolButton variant="ghost" onClick={() => setEditing(true)}>
            修改任务
          </SchoolButton>
          <SchoolButton variant="ghost" onClick={() => setDeleting(true)}>
            删除任务
          </SchoolButton>
        </div>
      )}
      {task.canEdit && (
        <ConfirmDialog
          open={deleting}
          onOpenChange={setDeleting}
          title="删除任务？"
          description="任务将从广场移除，停止报名和新的完成申请。已提交的申请仍可审批，已批准工时会保留。"
          confirmLabel="确认删除"
          cancelLabel="取消"
          confirmVariant="danger"
          onConfirm={() => run(() => schoolFetch(`tasks/${task.id}`, { method: "DELETE" }), "任务已删除。")}
        />
      )}
      {student && (
        <div className="school-claim-actions">
          {enrollment?.status === "claimed" && (
            <SchoolButton type="button" variant="neutral" onClick={() => setCanceling(true)}>
              取消领取
            </SchoolButton>
          )}
          {(!enrollment || task.allowRepeat) && (
            <SchoolButton
              variant="primary"
              disabled={!task.canClaim || (task.positionsEnabled && openPositions.length === 0)}
              onClick={() => {
                if (task.positionsEnabled) {
                  setPositionId(0);
                  setChoosingPosition(true);
                  return;
                }
                setSigning(true);
              }}
            >
              {task.canClaim ? (task.positionsEnabled ? "选择岗位报名" : task.allowRepeat ? "登记本次参与" : "领取任务") : "当前不可领取"}
            </SchoolButton>
          )}
        </div>
      )}
      {canceling && (
        <ConfirmDialog
          open
          onOpenChange={setCanceling}
          title="取消领取任务"
          description="取消后将释放名额，重新领取时需要再次签名。"
          confirmLabel="确认取消领取"
          cancelLabel="返回"
          onConfirm={() =>
            run(async () => {
              await schoolFetch(`enrollments/${enrollment?.id}`, { method: "DELETE" });
              setCanceling(false);
            }, "已取消领取任务。")
          }
        />
      )}
      {choosingPosition && (
        <Dialog.Root
          open
          onOpenChange={(open) => {
            if (!open) setChoosingPosition(false);
          }}
        >
          <Dialog.Popup sheet={false} className="school-location-dialog school-claim-dialog">
            <Dialog.Title>选择岗位</Dialog.Title>
            <Dialog.Description>每个岗位的时间和名额不同，请选择要报名的岗位。</Dialog.Description>
            <div className="school-position-choices" role="radiogroup" aria-label="岗位">
              {renderSlots(task.positions, task.allowRepeat, (position) => {
                const full = position.claimed >= position.capacity;
                const claimed = position.claimedByMe;
                return (
                  <button
                    type="button"
                    role="radio"
                    aria-checked={positionId === position.id}
                    className="school-position-choice"
                    disabled={full || claimed}
                    key={position.id}
                    onClick={() => setPositionId(position.id)}
                  >
                    <strong>{position.name}</strong>
                    <span className="school-position-time">{positionWindow(position.startsAt, position.endsAt)}</span>
                    <span className="school-position-choice-quota">
                      {position.claimed} / {position.capacity} 人 · {formatVolunteerMinutes(position.minutes)}
                      {claimed ? " · 已报名" : full ? " · 已满" : ""}
                    </span>
                  </button>
                );
              })}
            </div>
            <Dialog.Footer data-school-cancel="">
              <SchoolButton type="button" variant="ghost" onClick={() => setChoosingPosition(false)}>
                取消
              </SchoolButton>
              <SchoolButton
                type="button"
                disabled={!positionId}
                onClick={() => {
                  setChoosingPosition(false);
                  setSigning(true);
                }}
              >
                下一步
              </SchoolButton>
            </Dialog.Footer>
          </Dialog.Popup>
        </Dialog.Root>
      )}
      {signing && task.allowRepeat && !task.positionsEnabled && (
        <VolunteerParticipationDialog task={task} run={run} onClose={() => setSigning(false)} />
      )}
      {signing && (!task.allowRepeat || task.positionsEnabled) && (
        <VolunteerSignatureDialog
          title={task.positionsEnabled ? "签名报名岗位" : undefined}
          confirmLabel={task.positionsEnabled ? "确认报名" : undefined}
          onClose={() => setSigning(false)}
          onConfirm={(signaturePng) =>
            void run(
              async () => {
                await api.claimTask({ taskId: task.id, signaturePng, positionId });
                setSigning(false);
                setPositionId(0);
              },
              task.positionsEnabled ? "已报名岗位。" : "已领取任务。",
            )
          }
        />
      )}
    </article>
  );
}

function ProofPreview({ id, number }: { id: string; number: number }) {
  const [open, setOpen] = useState(false);
  const [url, setURL] = useState("");
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    let objectURL = "";
    void schoolFetch(`proofs/${id}`, { signal: controller.signal })
      .then((res) => res.blob())
      .then((blob) => {
        if (controller.signal.aborted) return;
        objectURL = URL.createObjectURL(blob);
        setURL(objectURL);
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => {
      controller.abort();
      if (objectURL) URL.revokeObjectURL(objectURL);
    };
  }, [open, id]);
  return (
    <div>
      <SchoolButton
        variant="neutral"
        onClick={() => {
          setURL("");
          setFailed(false);
          setOpen(!open);
        }}
      >
        {open ? "收起" : "查看"}证明 {number}
      </SchoolButton>
      {open &&
        (failed ? (
          <p role="alert">无法读取照片。</p>
        ) : url ? (
          <img className="school-proof" src={url} alt={`活动证明 ${number}`} />
        ) : (
          <p>正在读取照片…</p>
        ))}
    </div>
  );
}

function EnrollmentCard({ item, student, run }: { item: VolunteerEnrollment; student: boolean; run: Action }) {
  const [signing, setSigning] = useState(false);
  const { data: activityDashboard } = useVolunteerDashboard();
  const activity = activityDashboard?.tasks.find((task) => task.id === item.taskId);
  const [reviewHours, setReviewHours] = useState(String(item.estimatedMinutes / 60));
  const [reviewStart, setReviewStart] = useState(
    item.checkIn ? localVolunteerTime(item.checkIn) : activity ? localVolunteerTime(activity.startsAt) : "",
  );
  const [reviewEnd, setReviewEnd] = useState(
    item.checkOut
      ? localVolunteerTime(item.checkOut)
      : activity
        ? volunteerCheckout(localVolunteerTime(activity.startsAt), String(item.estimatedMinutes / 60))
        : "",
  );
  const canSubmit = student && (item.status === "claimed" || item.status === "returned");
  const canReview = !student && item.status === "submitted";
  const reviewTimes = useQuery({
    queryKey: ["volunteer-review-times", item.id, item.reviewRevision, activity?.startsAt, item.estimatedMinutes],
    enabled: canReview,
    queryFn: async () => (await schoolFetch(`enrollments/${item.id}/attendance`)).json() as Promise<{ checkIn: string; checkOut: string }>,
  });
  useEffect(() => {
    if (!reviewTimes.data) return;
    const start = localVolunteerTime(reviewTimes.data.checkIn);
    const end = localVolunteerTime(reviewTimes.data.checkOut);
    setReviewStart(start);
    setReviewEnd(end);
    setReviewHours(volunteerDuration(start, end));
  }, [reviewTimes.data]);

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const data = new FormData(form);
    if ((data.get("proof") as File | null)?.size === 0) data.delete("proof");
    void run(() => schoolFetch(`enrollments/${item.id}/submission`, { method: "POST", body: data }), "完成申请已提交。");
  }
  function review(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const button = (e.nativeEvent as SubmitEvent).submitter;
    const data = new FormData(e.currentTarget);
    const approve = (button as HTMLButtonElement | null)?.value !== "return";
    if (approve && !volunteerDuration(reviewStart, reviewEnd)) return;

    void run(
      () =>
        schoolFetch(`enrollments/${item.id}/review`, {
          method: "POST",
          body: JSON.stringify({
            approve,
            minutes: Math.round(Number(data.get("approvedHours")) * 60),
            reason: String(data.get("reason")),
            checkIn: approve ? new Date(`${reviewStart}+08:00`).toISOString() : "",
            checkOut: approve ? new Date(`${reviewEnd}+08:00`).toISOString() : "",
          }),
        }),
      approve ? "已批准并计入工时。" : "已退回补交。",
    );
  }
  return (
    <article className="school-card mu-focus" id={`school-enrollment-${item.id}`} tabIndex={-1} data-glass-host>
      <SchoolGlass />
      <div className="school-card-title">
        <h3>{item.title}</h3>
        <span className="school-tag">{statusLabels[item.status] ?? item.status}</span>
      </div>
      {!student && <p className="school-muted">学生 · {item.studentName}</p>}
      {item.checkIn && (
        <p className="school-muted">
          本次参与 · {dateFormatter.format(new Date(item.checkIn))} — {dateFormatter.format(new Date(item.checkOut))}
        </p>
      )}
      {item.description && <p className="school-description">{item.description}</p>}
      {item.awardedMinutes > 0 && <p className="school-credit">已计入 {formatVolunteerMinutes(item.awardedMinutes)}</p>}
      {student && item.needsSignature && (
        <SchoolButton type="button" variant="neutral" onClick={() => setSigning(true)}>
          补签签到表
        </SchoolButton>
      )}
      {signing && (
        <VolunteerSignatureDialog
          supplemental
          onClose={() => setSigning(false)}
          onConfirm={(signature) =>
            void run(async () => {
              await schoolFetch(`enrollments/${item.id}/signature`, {
                method: "POST",
                body: new Blob([signature.slice().buffer as ArrayBuffer], { type: "image/png" }),
              });
              setSigning(false);
            }, "签名已保存。")
          }
        />
      )}
      {item.reason && <p className="school-muted">审核说明 · {item.reason}</p>}
      {item.proofIds.length > 0 && (
        <div className="school-proofs">
          {item.proofIds.map((id, index) => (
            <ProofPreview key={id} id={id} number={index + 1} />
          ))}
        </div>
      )}
      {canSubmit && (
        <form className="school-form school-card-form" onSubmit={submit}>
          <label>
            完成说明
            <textarea name="description" required maxLength={3000} defaultValue={item.description} />
          </label>
          <label>
            活动照片（可选，最多 3 张，每张不超过 10 MB）
            <input type="file" name="proof" multiple accept={images} />
          </label>
          <SchoolButton type="submit" variant="primary">
            提交审核
          </SchoolButton>
        </form>
      )}
      {canReview && (
        <form className="school-form school-card-form" onSubmit={review}>
          <div className="school-review-time-grid">
            <label>
              批准工时（小时）
              <input
                type="number"
                name="approvedHours"
                min={1 / 60}
                max={24}
                step="any"
                value={reviewHours}
                onChange={(event) => {
                  setReviewHours(event.target.value);
                  setReviewEnd(volunteerCheckout(reviewStart, event.target.value));
                }}
              />
            </label>
            <label>
              签到时间
              <VolunteerDateInput
                type="datetime-local"
                step={volunteerTimeStep(reviewStart)}
                value={reviewStart}
                onValueChange={(nextValue) => {
                  setReviewStart(nextValue);
                  setReviewEnd(volunteerCheckout(nextValue, reviewHours));
                }}
              />
            </label>
            <label>
              签退时间
              <VolunteerDateInput
                type="datetime-local"
                step={volunteerTimeStep(reviewEnd)}
                value={reviewEnd}
                onValueChange={(nextValue) => {
                  setReviewEnd(nextValue);
                  const value = volunteerDuration(reviewStart, nextValue);
                  if (value) setReviewHours(value);
                }}
              />
            </label>
          </div>
          <label>
            审核说明（调整工时或退回时必填）
            <textarea name="reason" maxLength={600} />
          </label>
          <div className="school-actions">
            <SchoolButton
              type="submit"
              name="decision"
              value="approve"
              variant="primary"
              disabled={!reviewTimes.data || !volunteerDuration(reviewStart, reviewEnd)}
            >
              批准工时
            </SchoolButton>
            <SchoolButton type="submit" name="decision" value="return" variant="neutral">
              退回补交
            </SchoolButton>
          </div>
        </form>
      )}
      {!student && item.canRevokeReview && (
        <div className="school-actions">
          <VolunteerRevokeReviewButton
            enrollmentId={item.id}
            reviewRevision={item.reviewRevision}
            task={item.title}
            student={item.studentName}
            run={run}
          />
        </div>
      )}
    </article>
  );
}

function EnrollmentList({
  items,
  student,
  run,
  approveBatch,
  busy,
}: {
  items: VolunteerEnrollment[];
  student: boolean;
  run: Action;
  approveBatch?: (items: VolunteerEnrollment[]) => void;
  busy?: boolean;
}) {
  if (!items.length) return <p className="school-empty">{student ? "目前没有任务记录。" : "目前没有审核记录。"}</p>;
  if (approveBatch) {
    const groups = Map.groupBy(items, (item) => item.taskId);
    return (
      <div className="school-grid">
        {Array.from(groups, ([taskId, group]) => (
          <section className="school-card" key={taskId} data-glass-host>
            <SchoolGlass />
            <div className="school-card-title">
              <h3>{group[0].title}</h3>
              <span className="school-tag">待审核 {group.length} 条</span>
            </div>
            <div className="school-actions">
              <SchoolButton type="button" variant="primary" disabled={busy} onClick={() => approveBatch(group)}>
                按预计工时一键批准
              </SchoolButton>
            </div>
            <div className="school-grid">
              {group.map((item) => (
                <EnrollmentCard key={item.id} item={item} student={false} run={run} />
              ))}
            </div>
          </section>
        ))}
      </div>
    );
  }
  return (
    <div className="school-grid">
      {items.map((item) => (
        <EnrollmentCard key={item.id} item={item} student={student} run={run} />
      ))}
    </div>
  );
}

function StudentVolunteerNumber({ number, run }: { number: string; run: Action }) {
  return (
    <form
      className="school-card school-form"
      onSubmit={(event) => {
        event.preventDefault();
        const volunteerNumber = String(new FormData(event.currentTarget).get("volunteerNumber") ?? "");
        void run(() => api.bindVolunteerNumber({ volunteerNumber }), "义工号已保存。");
      }}
      data-glass-host
    >
      <SchoolGlass />
      <h3>义工号</h3>
      <VolunteerNumberField defaultValue={number} />
      <SchoolButton className="school-settings-save" type="submit" variant="primary">
        保存义工号
      </SchoolButton>
    </form>
  );
}

export default function VolunteerDashboard() {
  const { logout } = useAuth();
  const queryClient = useQueryClient();
  const dashboard = useVolunteerDashboard();
  const [period, setPeriod] = useState<TaskPeriod>("current");
  const listStart = useRef<HTMLDivElement>(null);
  const [claimTime, setClaimTime] = useState(Date.now);
  useEffect(() => {
    let next = monthStart(claimTime, 1);
    if (dashboard.data?.role === "student")
      for (const task of dashboard.data.tasks) {
        if (task.hidden) continue;
        const end = claimUntil(task);
        if (end > claimTime) next = Math.min(next, end);
      }
    const timer = window.setTimeout(() => setClaimTime(Date.now()), Math.min(next - Date.now(), 2_147_483_647));
    return () => window.clearTimeout(timer);
  }, [dashboard.data, claimTime]);
  const activityReviews = useVolunteerActivityReviews(dashboard.data?.role === "admin" || dashboard.data?.role === "teacher");
  const identity = useQuery({
    queryKey: ["volunteer-identity"],
    queryFn: async () => (await schoolFetch("identity")).json() as Promise<{ id: number; roles: string[]; owner: boolean }>,
  });
  const lightweight = useStaticGlass();
  const [selectedTab, setTab] = useState<Tab>("tasks");
  const deferredTab = useDeferredValue(selectedTab);
  const tab = lightweight ? deferredTab : selectedTab;
  const todoSequence = useRef(0);
  const [todoTarget, setTodoTarget] = useState<{
    kind: VolunteerTodo["kind"];
    enrollmentId?: number;
    registrationId?: number;
    request: number;
  }>();
  useEffect(() => {
    if (!todoTarget || tab !== selectedTab) return;
    const frame = requestAnimationFrame(() => {
      let element: HTMLElement | null = null;
      if (todoTarget.enrollmentId) element = document.getElementById(`school-enrollment-${todoTarget.enrollmentId}`);
      else if (todoTarget.registrationId) element = document.getElementById(`school-registration-${todoTarget.registrationId}`);
      else if (todoTarget.kind === "backup") element = document.getElementById("school-backup-panel");
      else if (todoTarget.kind === "profile") element = document.querySelector('.school-main input[name="volunteerNumber"]');
      if (element) {
        element.scrollIntoView({
          block: "center",
          behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth",
        });
        element.focus({ preventScroll: true });
      }
    });
    return () => cancelAnimationFrame(frame);
  }, [todoTarget, tab, selectedTab, dashboard.data]);
  const [studentHoursView, setStudentHoursView] = useState<"mine" | "review" | "history" | "request">("mine");
  const [notice, setNotice] = useState<{ message: string; error: boolean }>();
  const [busy, setBusy] = useState(false);
  const batchBusy = useRef(false);
  const runBatch = async (entries: { label: string; operation: () => Promise<unknown> }[]) => {
    if (busy || batchBusy.current) return;
    batchBusy.current = true;
    setBusy(true);
    setNotice(undefined);
    const result = await approveVolunteerBatch(entries);
    try {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: volunteerDashboardKey }),
        queryClient.invalidateQueries({ queryKey: volunteerTodosKey }),
        queryClient.invalidateQueries({ queryKey: volunteerAccountsKey }),
        queryClient.invalidateQueries({ queryKey: volunteerHoursKey }),
        queryClient.invalidateQueries({ queryKey: volunteerReviewerCandidatesKey }),
        queryClient.invalidateQueries({ queryKey: volunteerActivityReviewsKey }),
      ]);
      setNotice({
        message: `已批准 ${result.approved} 条${result.failures.length ? `；${result.failures.length} 条未批准：${result.failures.join("；")}` : "。"}`,
        error: result.failures.length > 0,
      });
    } catch (error) {
      setNotice({
        message: `已批准 ${result.approved} 条，刷新失败：${getErrorMessage(error)}${result.failures.length ? `；未批准：${result.failures.join("；")}` : ""}`,
        error: true,
      });
    } finally {
      batchBusy.current = false;
      setBusy(false);
    }
  };
  const approveEnrollments = (items: VolunteerEnrollment[]) =>
    void runBatch(
      items.map((item) => ({
        label: item.studentName,
        operation: () => api.reviewCompletion({ enrollmentId: item.id, approve: true, minutes: 0, reason: "" }),
      })),
    );
  const run: Action = async (operation, message) => {
    if (busy) return;
    setBusy(true);
    setNotice(undefined);
    try {
      await operation();
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: volunteerDashboardKey }),
        queryClient.invalidateQueries({ queryKey: volunteerTodosKey }),
        queryClient.invalidateQueries({ queryKey: volunteerAccountsKey }),
        queryClient.invalidateQueries({ queryKey: volunteerHoursKey }),
        queryClient.invalidateQueries({ queryKey: volunteerReviewerCandidatesKey }),
        queryClient.invalidateQueries({ queryKey: ["volunteer-activity"] }),
        queryClient.invalidateQueries({ queryKey: volunteerActivityReviewsKey }),
      ]);
      setNotice({ message, error: false });
    } catch (error) {
      setNotice({ message: getErrorMessage(error), error: true });
    } finally {
      setBusy(false);
    }
  };
  const data = dashboard.data;
  if (!data)
    return (
      <main className="school-auth">
        <section className="school-panel" data-glass-host>
          <SchoolGlass />
          {dashboard.isError ? <p role="alert">{getErrorMessage(dashboard.error)}</p> : <p>正在读取任务…</p>}
          {dashboard.isError && (
            <SchoolButton variant="neutral" onClick={() => void logout()}>
              退出登录
            </SchoolButton>
          )}
        </section>
      </main>
    );
  const student = data.role === "student";
  const teacher = data.role === "teacher";
  const admin = data.role === "admin";
  if (student && !data.phone) {
    return (
      <main className="school-auth">
        <section className="school-panel" data-glass-host>
          <SchoolGlass />
          <h1>完善个人资料</h1>
          <p>请填写手机号，用于生成活动签到表。</p>
          <form
            className="school-form"
            onSubmit={(event) => {
              event.preventDefault();
              const phone = String(new FormData(event.currentTarget).get("phone"));
              void run(() => api.setStudentPhone({ phone }), "手机号已保存。");
            }}
          >
            <label>
              手机号
              <input name="phone" type="tel" inputMode="numeric" autoComplete="tel" pattern="1[0-9]{10}" required />
            </label>
            {notice && <p role={notice.error ? "alert" : "status"}>{notice.message}</p>}
            <SchoolButton type="submit" variant="primary" disabled={busy}>
              保存并继续
            </SchoolButton>
            {identity.data?.roles.includes("admin") && (
              <SchoolButton
                type="button"
                variant="neutral"
                onClick={() =>
                  void run(async () => {
                    await schoolFetch("identity", { method: "PUT", body: JSON.stringify({ role: "admin" }) });
                    await queryClient.resetQueries();
                  }, "已切回管理员身份。")
                }
              >
                切回管理员
              </SchoolButton>
            )}
            <SchoolButton type="button" variant="ghost" onClick={() => void logout()}>
              退出登录
            </SchoolButton>
          </form>
        </section>
      </main>
    );
  }
  function openTodo(item: VolunteerTodo, entry?: VolunteerTodoEntry) {
    if (item.kind === "activity" || item.kind === "notice") {
      const taskId = entry?.taskId ?? item.entries?.[0]?.taskId;
      if (taskId !== undefined) window.location.assign(`/activities/${taskId}`);
      return;
    }
    void queryClient
      .invalidateQueries({ queryKey: volunteerDashboardKey })
      .then(() => {
        if (item.kind === "approval") {
          setTab(student ? "records" : "hours");
          setStudentHoursView("review");
        } else if (item.kind === "registrations") setTab("accounts");
        else if (item.kind === "profile" || item.kind === "backup") setTab("profile");
        else {
          setTab("records");
          setStudentHoursView("mine");
        }
        todoSequence.current += 1;
        setTodoTarget({
          kind: item.kind,
          enrollmentId: entry?.enrollmentId,
          registrationId: entry?.registrationId,
          request: todoSequence.current,
        });
      })
      .catch((error) => setNotice({ message: getErrorMessage(error), error: true }));
  }
  const { visibleTasks, hasFuture } = taskList(
    data.tasks.filter((task) => !student || (!task.hidden && claimUntil(task) > claimTime)),
    claimTime,
    period,
  );
  const tabs: [Tab, string][] = [["tasks", "任务广场"], student ? ["records", "我的工时"] : ["hours", "义工时"]];
  if (admin || teacher) tabs.push(["accounts", admin ? "账号管理" : "学生注册"]);
  if (admin || teacher) tabs.push(["exports", "数据导出"]);
  tabs.push(["profile", "设置"]);
  // The label of the tab being read, now that every tab is on the list.
  const pageTitle = tabs.find(([key]) => key === tab)?.[1] ?? "";
  const pageDescriptions: Record<Tab, string> = {
    tasks: student ? "发现书院里的服务机会，从一次参与开始。" : "发布服务机会，让每一份热心找到去处。",
    records: "每一次参与，都在这里留下记录。",
    hours: "查看服务记录，完成审核与工时管理。",
    accounts: admin ? "管理书院成员与注册申请。" : "审核学生申请，让新的参与从这里开始。",
    exports: "按需整理服务数据，留存每一份付出。",
    profile: "管理个人信息与账号偏好。",
  };
  const tabIcons = {
    tasks: LayoutGrid,
    records: Clock3,
    hours: Clock3,
    accounts: Users,
    profile: Settings2,
    exports: Download,
  };

  // The account's own roles, in one dropdown: pick one and the identity is switched.
  const roles = identity.data?.roles ?? [data.role];

  return (
    <div className="school-shell">
      <VolunteerBackground />
      <header className="school-header">
        <VolunteerBrand />
        <div className="school-actions">
          {roles.length > 1 && (
            <div className="school-identity-switch" title={data.name}>
              <VolunteerSelect
                className="school-identity-select"
                aria-label="切换身份"
                value={data.role}
                onValueChange={(selectedRole) => {
                  if (selectedRole === data.role) return;
                  void run(async () => {
                    await schoolFetch("identity", { method: "PUT", body: JSON.stringify({ role: selectedRole }) });
                    setTab("tasks");
                    await queryClient.resetQueries();
                  }, "身份已切换。");
                }}
              >
                {roles.map((role) => (
                  <option key={role} value={role}>
                    {roleLabels[role]}
                  </option>
                ))}
              </VolunteerSelect>
            </div>
          )}
          <VolunteerTodos onOpen={openTodo} />
          <VolunteerThemeSwitch />
          <SchoolButton
            className="school-header-logout"
            variant="neutral"
            aria-label="退出登录"
            title="退出登录"
            onClick={() => void logout()}
          >
            <svg aria-hidden="true" viewBox="0 0 32 32" fill="none" stroke="currentColor" strokeLinecap="round" strokeLinejoin="round">
              <path d="M13 25H9a2 2 0 0 1-2-2V9a2 2 0 0 1 2-2h4" />
              <path className="school-logout-arrow" d="M20 21l5-5-5-5m5 5H13" />
            </svg>
          </SchoolButton>
        </div>
      </header>
      <div className="school-workspace">
        <VolunteerGooeyNav variant="sidebar" aria-label="校务功能">
          {tabs.map(([key, label]) => {
            const Icon = tabIcons[key];
            return (
              <Button
                key={key}
                variant="ghost"
                icon={<Icon className="mu-icon" aria-hidden="true" />}
                type="button"
                aria-current={key === selectedTab ? "page" : undefined}
                onClick={() => {
                  const changePage = () => {
                    setTab(key);
                    setTodoTarget(undefined);
                    setNotice(undefined);
                  };
                  if (key === selectedTab) return;
                  if (!lightweight && document.startViewTransition && !window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
                    document.startViewTransition(() => flushSync(changePage));
                  } else {
                    changePage();
                  }
                }}
              >
                {label}
                {(key === "hours" || key === "records"
                  ? (student ? data.delegatedReviews : data.enrollments).filter((item) => item.status === "submitted").length
                  : key === "accounts"
                    ? data.registrations.length
                    : 0) > 0 && (
                  <span className="school-pending-badge">
                    {key === "accounts"
                      ? data.registrations.length
                      : (student ? data.delegatedReviews : data.enrollments).filter((item) => item.status === "submitted").length}
                  </span>
                )}
              </Button>
            );
          })}
        </VolunteerGooeyNav>
        <main className="school-main">
          <div className="school-page-title">
            <div>
              <p className="school-eyebrow mu-label">明德书院 · {roleLabels[data.role]}</p>
              <h1>
                <SplitText
                  // Re-splitting on the label keeps the entrance tied to the page the reader just opened.
                  key={pageTitle}
                  text={pageTitle}
                  tag="span"
                  effect="rise"
                  splitType="chars"
                  staggerFrom="start"
                  trigger="view"
                  hoverEffect="lift"
                  delay={180}
                  duration={1.25}
                  loop={false}
                  mask={false}
                />
              </h1>
              <p className="school-page-description mu-body">{pageDescriptions[tab]}</p>
            </div>
            {student && tab === "records" && studentHoursView === "mine" && (
              <div>
                <span className="school-muted">已获义工时</span>
                <strong>{formatVolunteerMinutes(data.totalMinutes)}</strong>
              </div>
            )}
            {tab === "tasks" && (
              <div className="school-period-nav">
                <VolunteerGooeyNav aria-label="活动时间范围">
                  {(Object.keys(taskPeriods) as TaskPeriod[]).map((key) =>
                    key === "future" && !hasFuture && period !== "future" ? null : (
                      <button
                        key={key}
                        type="button"
                        aria-current={period === key ? "page" : undefined}
                        onClick={() => {
                          setPeriod(key);
                          listStart.current?.scrollIntoView({ block: "start" });
                        }}
                      >
                        {taskPeriods[key]}
                      </button>
                    ),
                  )}
                </VolunteerGooeyNav>
              </div>
            )}
          </div>
          {notice && (
            <p className={notice.error ? "school-error" : "school-success"} role={notice.error ? "alert" : "status"}>
              {notice.message}
            </p>
          )}
          <fieldset className="school-content" disabled={busy} aria-busy={busy}>
            {tab === "tasks" && (
              <>
                {(teacher || admin) && (
                  <>
                    <VolunteerTaskComposer run={run} />
                    <h2 className="school-task-list-title mu-label">我发布的任务</h2>
                  </>
                )}
                <div ref={listStart} className="scroll-mt-20">
                  {visibleTasks.length ? (
                    <div className="school-grid">
                      {visibleTasks.map((task) => (
                        <TaskCard
                          key={task.id}
                          task={task}
                          student={student}
                          enrollment={data.enrollments.find((item) => item.taskId === task.id)}
                          canExport={teacher || admin}
                          run={run}
                        />
                      ))}
                    </div>
                  ) : (
                    <p className="school-empty">暂无{taskPeriods[period]}</p>
                  )}
                </div>
              </>
            )}
            {tab === "records" && student && (
              <>
                {
                  <VolunteerGooeyNav aria-label="义工时子栏">
                    <button
                      type="button"
                      aria-current={studentHoursView === "mine" ? "page" : undefined}
                      onClick={() => setStudentHoursView("mine")}
                    >
                      我的记录
                    </button>
                    <button
                      type="button"
                      aria-current={studentHoursView === "request" ? "page" : undefined}
                      onClick={() => setStudentHoursView("request")}
                    >
                      申请录入
                    </button>
                    {data.canReviewDelegatedTasks && (
                      <>
                        <button
                          type="button"
                          aria-current={studentHoursView === "review" ? "page" : undefined}
                          onClick={() => setStudentHoursView("review")}
                        >
                          待审批
                        </button>
                        <button
                          type="button"
                          aria-current={studentHoursView === "history" ? "page" : undefined}
                          onClick={() => setStudentHoursView("history")}
                        >
                          审批记录
                        </button>
                      </>
                    )}
                  </VolunteerGooeyNav>
                }
                {studentHoursView === "request" ? (
                  <VolunteerStudentRequest run={run} />
                ) : data.canReviewDelegatedTasks && studentHoursView !== "mine" ? (
                  <EnrollmentList
                    items={data.delegatedReviews.filter((item) =>
                      studentHoursView === "review" ? item.status === "submitted" : item.canRevokeReview,
                    )}
                    student={false}
                    run={run}
                    approveBatch={studentHoursView === "review" ? approveEnrollments : undefined}
                    busy={busy}
                  />
                ) : (
                  <EnrollmentList items={data.enrollments} student run={run} />
                )}
              </>
            )}
            {tab === "hours" && (teacher || admin) && (
              <VolunteerHoursReport
                key={todoTarget?.request ?? "default"}
                initialView={todoTarget?.kind === "approval" ? "review" : "overview"}
                pendingCount={
                  data.enrollments.filter((item) => item.status === "submitted").length +
                  (activityReviews.data?.reduce((total, activity) => total + activity.records.length, 0) ?? 0)
                }
                dateFormatter={dateFormatter}
                review={
                  <>
                    <VolunteerInvitationReviews activities={activityReviews.data ?? []} error={activityReviews.error} run={run} />
                    {(data.enrollments.some((item) => item.status === "submitted") || !activityReviews.data?.length) && (
                      <EnrollmentList
                        items={data.enrollments.filter((item) => item.status === "submitted")}
                        student={false}
                        run={run}
                        approveBatch={approveEnrollments}
                        busy={busy}
                      />
                    )}
                  </>
                }
                run={run}
              />
            )}
            {tab === "exports" && (admin || teacher) && <VolunteerHoursExports admin={admin} run={run} dateFormatter={dateFormatter} />}
            {tab === "accounts" && (admin || teacher) && (
              <>
                <div className="school-grid">
                  {admin && (
                    <form
                      className="school-card school-form"
                      onSubmit={(e) => {
                        e.preventDefault();
                        const form = e.currentTarget;
                        void run(async () => {
                          await api.createTeacher(accountValues(form));
                          form.reset();
                        }, "教师账号已创建。");
                      }}
                      data-glass-host
                    >
                      <SchoolGlass />
                      <h3>创建教师账号</h3>
                      <AccountFields />
                      <SchoolButton type="submit" variant="primary">
                        创建账号
                      </SchoolButton>
                    </form>
                  )}
                  <section className="school-card" data-glass-host>
                    <SchoolGlass />
                    <div className="school-registration-heading">
                      <h3>待审核的学生注册</h3>
                      {(admin || teacher) && <VolunteerRegistrationWindow />}
                    </div>
                    {data.registrations.length > 0 && (
                      <div className="school-actions">
                        <SchoolButton
                          type="button"
                          variant="primary"
                          disabled={busy}
                          onClick={() =>
                            void runBatch(
                              data.registrations.map((r) => ({
                                label: r.name,
                                operation: () => api.reviewRegistration({ registrationId: r.id, approve: true }),
                              })),
                            )
                          }
                        >
                          一键批准全部注册
                        </SchoolButton>
                      </div>
                    )}
                    {data.registrations.length === 0 && <p className="school-muted">没有待审核申请。</p>}
                    {data.registrations.map((r) => (
                      <div className="school-request mu-focus" id={`school-registration-${r.id}`} tabIndex={-1} key={r.id}>
                        <strong>{r.name}</strong>
                        <p>
                          {r.username}
                          {r.className ? ` · ${r.className}` : ""}
                          {r.volunteerNumber && ` · 义工号 ${r.volunteerNumber}`}
                        </p>
                        <form
                          className="school-form"
                          onSubmit={(event) => {
                            event.preventDefault();
                            const legacyVolunteerNumber = String(new FormData(event.currentTarget).get("volunteerNumber") ?? "");
                            void run(
                              () => api.reviewRegistration({ registrationId: r.id, approve: true, legacyVolunteerNumber }),
                              "已批准学生注册。",
                            );
                          }}
                        >
                          {!r.volunteerNumber && <VolunteerNumberField />}
                          <div className="school-actions">
                            <SchoolButton type="submit" variant="primary">
                              批准
                            </SchoolButton>
                            {admin && (
                              <SchoolButton
                                variant="neutral"
                                onClick={() =>
                                  void run(() => api.reviewRegistration({ registrationId: r.id, approve: false }), "已驳回学生注册。")
                                }
                              >
                                驳回
                              </SchoolButton>
                            )}
                          </div>
                        </form>
                      </div>
                    ))}
                  </section>
                </div>
                {admin && <VolunteerAccounts run={run} />}
              </>
            )}
            {tab === "profile" && (
              <div className="school-grid">
                <StudentVolunteerNumber number={data.volunteerNumber} run={run} />
                {student && (
                  <form
                    className="school-card school-form"
                    onSubmit={(event) => {
                      event.preventDefault();
                      const phone = String(new FormData(event.currentTarget).get("phone"));
                      void run(() => api.setStudentPhone({ phone }), "手机号已保存。");
                    }}
                    data-glass-host
                  >
                    <SchoolGlass />
                    <h3>手机号</h3>
                    <label>
                      手机号
                      <input
                        name="phone"
                        type="tel"
                        inputMode="numeric"
                        autoComplete="tel"
                        pattern="1[0-9]{10}"
                        defaultValue={data.phone}
                        required
                      />
                    </label>
                    <SchoolButton className="school-settings-save" type="submit" variant="primary">
                      保存手机号
                    </SchoolButton>
                  </form>
                )}
                <VolunteerPasswordForm />
                {admin && <VolunteerBackups />}
                {admin && <VolunteerUpdate />}
                {admin && identity.data && (
                  <section className="school-card school-form" data-glass-host>
                    <SchoolGlass />
                    <h3>调整角色</h3>
                    <label>
                      本账号的业务身份
                      <VolunteerSelect
                        aria-label="本账号业务身份"
                        defaultValue=""
                        onValueChange={(selectedValue) => {
                          const role = selectedValue;
                          if (role && identity.data)
                            void run(async () => {
                              await schoolFetch(`accounts/${identity.data.id}/role`, { method: "PUT", body: JSON.stringify({ role }) });
                              await identity.refetch();
                            }, "业务身份已添加，可在顶部姓名菜单切换。");
                        }}
                      >
                        <option value="">请选择</option>
                        <option value="teacher">教师</option>
                        <option value="student">学生</option>
                      </VolunteerSelect>
                    </label>
                  </section>
                )}
              </div>
            )}
          </fieldset>
        </main>
      </div>
    </div>
  );
}
