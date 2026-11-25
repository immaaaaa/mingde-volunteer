import { useQueryClient } from "@tanstack/react-query";
import { Button } from "@usememos/ui";
import { CalendarDays, Clock3, HandHeart, MapPin, PenLine, Users } from "lucide-react";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { volunteerServiceClient as api, getRequestToken } from "@/connect";
import { useAuth } from "@/contexts/AuthContext";
import {
  useVolunteerDashboard,
  useVolunteerReviewerCandidates,
  volunteerDashboardKey,
  volunteerHoursKey,
  volunteerReviewerCandidatesKey,
} from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { formatVolunteerMinutes } from "@/lib/volunteer-hours";
import type { VolunteerEnrollment, VolunteerTask, VolunteerTeacherProfile } from "@/types/proto/api/volunteer_service_pb";
import { AccountFields, accountValues } from "./VolunteerAuth";
import VolunteerHoursReport from "./VolunteerHoursReport";

const images = "image/jpeg,image/png";
const statusLabels: Record<string, string> = { claimed: "已领取", submitted: "待审核", approved: "已批准", returned: "退回补交" };
const roleLabels: Record<string, string> = { student: "学生", teacher: "教师", admin: "管理员" };
const dateFormatter = new Intl.DateTimeFormat("zh-CN", {
  timeZone: "Asia/Shanghai",
  year: "numeric",
  month: "numeric",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});

type Action = (operation: () => Promise<unknown>, message: string) => Promise<void>;
type Tab = "tasks" | "records" | "hours" | "accounts" | "profile";

async function schoolFetch(path: string, init?: RequestInit) {
  const token = await getRequestToken();
  if (!token) throw new Error("登录已过期，请重新登录。");
  const res = await fetch(`/api/volunteer/${path}`, { ...init, headers: { Authorization: `Bearer ${token}` } });
  if (!res.ok) throw new Error((await res.text()).trim());
  return res;
}

function TaskCard({ task, student, run }: { task: VolunteerTask; student: boolean; run: Action }) {
  return (
    <article className="school-card">
      <div className="school-card-title">
        <h3>{task.title}</h3>
        <span className="school-tag">
          {task.claimed} / {task.capacity} 人
        </span>
      </div>
      <p className="school-description">{task.description}</p>
      <dl className="school-meta">
        <div>
          <dt>
            <MapPin className="mu-icon-sm" />
            地点
          </dt>
          <dd>{task.location}</dd>
        </div>
        <div>
          <dt>
            <CalendarDays className="mu-icon-sm" />
            活动时间
          </dt>
          <dd>{dateFormatter.format(new Date(task.startsAt))}</dd>
        </div>
        <div>
          <dt>
            <CalendarDays className="mu-icon-sm" />
            报名截止
          </dt>
          <dd>{dateFormatter.format(new Date(task.deadline))}</dd>
        </div>
        <div>
          <dt>
            <Clock3 className="mu-icon-sm" />
            预计工时
          </dt>
          <dd>{formatVolunteerMinutes(task.estimatedMinutes)}</dd>
        </div>
        <div>
          <dt>
            <Users className="mu-icon-sm" />
            发布老师
          </dt>
          <dd>{task.teacherName}</dd>
        </div>
        {task.reviewerName && (
          <div>
            <dt>学生负责人</dt>
            <dd>{task.reviewerName}</dd>
          </div>
        )}
      </dl>
      {student && (
        <Button
          variant="primary"
          disabled={!task.canClaim}
          onClick={() => void run(() => api.claimTask({ taskId: task.id }), "已领取任务。")}
        >
          {task.canClaim ? "领取任务" : "当前不可领取"}
        </Button>
      )}
    </article>
  );
}

function QuickPublishForm({ run }: { run: Action }) {
  const titleId = useId();
  const detailsId = useId();
  const titleInput = useRef<HTMLInputElement>(null);
  const publishButton = useRef<HTMLElement>(null);
  const [expanded, setExpanded] = useState(false);
  const reviewers = useVolunteerReviewerCandidates(expanded);
  const [dateErrors, setDateErrors] = useState<{ startsAt?: string; deadline?: string }>({});

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const values = new FormData(form);
    const startsAt = new Date(`${values.get("startsAt")}+08:00`);
    const deadline = new Date(`${values.get("deadline")}+08:00`);
    const now = Date.now();
    const errors: typeof dateErrors = {};
    if (Number.isNaN(startsAt.getTime())) {
      errors.startsAt = "请输入有效的活动时间。";
    } else if (startsAt.getTime() <= now) {
      errors.startsAt = "活动时间必须晚于当前时间。";
    }
    if (Number.isNaN(deadline.getTime())) {
      errors.deadline = "请输入有效的报名截止时间。";
    } else if (deadline.getTime() <= now) {
      errors.deadline = "报名截止时间必须晚于当前时间。";
    } else if (!errors.startsAt && deadline > startsAt) {
      errors.deadline = "报名截止时间不能晚于活动时间。";
    }
    setDateErrors(errors);
    if (errors.startsAt || errors.deadline) {
      const field = form.elements.namedItem(errors.startsAt ? "startsAt" : "deadline");
      if (field instanceof HTMLInputElement) field.focus();
      return;
    }
    void run(async () => {
      await api.publishTask({
        title: String(values.get("title")),
        description: String(values.get("description")),
        location: String(values.get("location")),
        startsAt: startsAt.toISOString(),
        deadline: deadline.toISOString(),
        capacity: Number(values.get("capacity")),
        estimatedMinutes: Math.round(Number(values.get("estimatedHours")) * 60),
        reviewerStudentId: Number(values.get("reviewerStudentId")),
      });
      form.reset();
      setExpanded(false);
    }, "任务已发布。");
  }
  return (
    <form className="school-card school-quick-publish" data-expanded={expanded} aria-label="快捷发布任务" onSubmit={submit}>
      <div className="school-compose-title">
        <PenLine className="mu-icon" aria-hidden="true" />
        <label htmlFor={titleId} className="mu-visually-hidden">
          任务名称
        </label>
        <input
          ref={titleInput}
          id={titleId}
          name="title"
          className="mu-focus"
          placeholder={expanded ? "任务名称" : "写下要发布的任务…"}
          onFocus={() => setExpanded(true)}
          required
          maxLength={80}
        />
      </div>
      <div id={detailsId} className="school-form school-compose-details" hidden={!expanded}>
        <label>
          任务说明
          <textarea name="description" required maxLength={3000} />
        </label>
        <label>
          活动地点
          <input name="location" required maxLength={90} />
        </label>
        <div className="school-columns">
          <div className="school-date-field">
            <label>
              活动时间（北京时间）
              <input
                name="startsAt"
                type="datetime-local"
                required
                aria-invalid={Boolean(dateErrors.startsAt)}
                aria-describedby={dateErrors.startsAt ? `${detailsId}-starts-error` : undefined}
                onChange={() => setDateErrors({})}
              />
            </label>
            {dateErrors.startsAt && (
              <span id={`${detailsId}-starts-error`} className="school-field-error" role="alert">
                {dateErrors.startsAt}
              </span>
            )}
          </div>
          <div className="school-date-field">
            <label>
              报名截止（北京时间）
              <input
                name="deadline"
                type="datetime-local"
                required
                aria-invalid={Boolean(dateErrors.deadline)}
                aria-describedby={dateErrors.deadline ? `${detailsId}-deadline-error` : undefined}
                onChange={() => setDateErrors(({ startsAt }) => ({ startsAt }))}
              />
            </label>
            {dateErrors.deadline && (
              <span id={`${detailsId}-deadline-error`} className="school-field-error" role="alert">
                {dateErrors.deadline}
              </span>
            )}
          </div>
          <label>
            招募人数
            <input name="capacity" type="number" min={1} max={10000} defaultValue={10} required />
          </label>
          <label>
            预计工时（小时）
            <input name="estimatedHours" type="number" min={0.1} max={24} step={0.1} defaultValue="1.0" required />
          </label>
        </div>
        <label>
          学生负责人（选填）
          <select name="reviewerStudentId" disabled={!reviewers.data}>
            <option value="0">{reviewers.isFetching ? "正在读取学生…" : "不指派负责人"}</option>
            {reviewers.data?.students.map((student) => (
              <option key={student.studentId} value={student.studentId}>
                {student.name} · {student.className} · {student.username}
              </option>
            ))}
          </select>
        </label>
        {reviewers.isError && (
          <p className="school-field-error" role="alert">
            无法读取学生名单。
          </p>
        )}
      </div>
      <div className="school-compose-actions">
        {expanded && (
          <Button
            type="button"
            variant="ghost"
            aria-controls={detailsId}
            aria-expanded={true}
            onClick={() => {
              publishButton.current?.focus();
              setExpanded(false);
            }}
          >
            收起
          </Button>
        )}
        <Button
          ref={publishButton}
          type={expanded ? "submit" : "button"}
          variant="primary"
          aria-controls={expanded ? undefined : detailsId}
          aria-expanded={expanded ? undefined : false}
          onClick={expanded ? undefined : () => titleInput.current?.focus()}
        >
          发布任务
        </Button>
      </div>
    </form>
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
      <Button
        variant="neutral"
        onClick={() => {
          setURL("");
          setFailed(false);
          setOpen(!open);
        }}
      >
        {open ? "收起" : "查看"}证明 {number}
      </Button>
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
  const canSubmit = student && (item.status === "claimed" || item.status === "returned");
  const canReview = !student && item.status === "submitted";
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
    void run(
      () =>
        api.reviewCompletion({
          enrollmentId: item.id,
          approve,
          minutes: Math.round(Number(data.get("approvedHours")) * 60),
          reason: String(data.get("reason")),
        }),
      approve ? "已批准并计入工时。" : "已退回补交。",
    );
  }
  return (
    <article className="school-card">
      <div className="school-card-title">
        <h3>{item.title}</h3>
        <span className="school-tag">{statusLabels[item.status] ?? item.status}</span>
      </div>
      {!student && <p className="school-muted">学生 · {item.studentName}</p>}
      {item.description && <p className="school-description">{item.description}</p>}
      {item.awardedMinutes > 0 && <p className="school-credit">已计入 {formatVolunteerMinutes(item.awardedMinutes)}</p>}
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
          <Button type="submit" variant="primary">
            提交审核
          </Button>
        </form>
      )}
      {canReview && (
        <form className="school-form school-card-form" onSubmit={review}>
          <label>
            批准工时（小时）
            <input
              type="number"
              name="approvedHours"
              min={0.1}
              max={24}
              step={0.1}
              defaultValue={(Math.max(1, Math.round(item.estimatedMinutes / 6)) / 10).toFixed(1)}
            />
          </label>
          <label>
            审核说明（调整工时或退回时必填）
            <textarea name="reason" maxLength={600} />
          </label>
          <div className="school-actions">
            <Button type="submit" name="decision" value="approve" variant="primary">
              批准工时
            </Button>
            <Button type="submit" name="decision" value="return" variant="neutral">
              退回补交
            </Button>
          </div>
        </form>
      )}
    </article>
  );
}

function EnrollmentList({ items, student, run }: { items: VolunteerEnrollment[]; student: boolean; run: Action }) {
  if (!items.length) return <p className="school-empty">{student ? "目前没有任务记录。" : "目前没有审核记录。"}</p>;
  return (
    <div className="school-grid">
      {items.map((item) => (
        <EnrollmentCard key={item.id} item={item} student={student} run={run} />
      ))}
    </div>
  );
}

function ImageForm({ kind, title, run }: { kind: "avatar" | "icon"; title: string; run: Action }) {
  const [url, setURL] = useState("");
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    let objectURL = "";
    void schoolFetch(`images/${kind}`, { signal: controller.signal })
      .then((res) => res.blob())
      .then((blob) => {
        if (controller.signal.aborted) return;
        objectURL = URL.createObjectURL(blob);
        setURL(objectURL);
      })
      .catch(() => {
        if (!controller.signal.aborted) setURL("");
      });
    return () => {
      controller.abort();
      if (objectURL) URL.revokeObjectURL(objectURL);
    };
  }, [kind, revision]);
  return (
    <form
      className="school-card school-form"
      onSubmit={(e) => {
        e.preventDefault();
        const form = e.currentTarget;
        const file = new FormData(form).get("image");
        if (file instanceof File && file.size > 0) {
          void run(async () => {
            await schoolFetch(`images/${kind}`, { method: "PUT", body: file });
            setRevision((v) => v + 1);
            form.reset();
          }, "图片已保存。");
        }
      }}
    >
      <h3>{title}</h3>
      {url && <img className="school-avatar" src={url} alt={title} />}
      <label>
        选择图片（JPEG 或 PNG，最多 512 KB）
        <input type="file" name="image" required accept={images} />
      </label>
      <Button type="submit" variant="primary">
        保存图片
      </Button>
    </form>
  );
}

function TeacherProfileForm({ profile, run }: { profile: VolunteerTeacherProfile; run: Action }) {
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    void run(
      () =>
        api.updateTeacherProfile({
          faculty: String(data.get("faculty")),
          department: String(data.get("department")),
          position: String(data.get("position")),
        }),
      "教师资料已保存。",
    );
  }
  return (
    <form className="school-card school-form" onSubmit={submit}>
      <h3>教师资料</h3>
      <label>
        学院（选填）
        <input name="faculty" maxLength={80} defaultValue={profile.faculty} />
      </label>
      <label>
        部门（选填）
        <input name="department" maxLength={80} defaultValue={profile.department} />
      </label>
      <label>
        职位（选填）
        <input name="position" maxLength={80} defaultValue={profile.position} />
      </label>
      <Button type="submit" variant="primary">
        保存资料
      </Button>
    </form>
  );
}

export default function VolunteerDashboard() {
  const { logout } = useAuth();
  const queryClient = useQueryClient();
  const dashboard = useVolunteerDashboard();
  const [tab, setTab] = useState<Tab>("tasks");
  const [studentHoursView, setStudentHoursView] = useState<"mine" | "review">("mine");
  const [notice, setNotice] = useState<{ message: string; error: boolean }>();
  const [busy, setBusy] = useState(false);
  const run: Action = async (operation, message) => {
    if (busy) return;
    setBusy(true);
    setNotice(undefined);
    try {
      await operation();
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: volunteerDashboardKey }),
        queryClient.invalidateQueries({ queryKey: volunteerHoursKey }),
        queryClient.invalidateQueries({ queryKey: volunteerReviewerCandidatesKey }),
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
        <section className="school-panel">
          {dashboard.isError ? <p role="alert">{getErrorMessage(dashboard.error)}</p> : <p>正在读取任务…</p>}
          {dashboard.isError && (
            <Button variant="neutral" onClick={() => void logout()}>
              退出登录
            </Button>
          )}
        </section>
      </main>
    );
  const student = data.role === "student";
  const teacher = data.role === "teacher";
  const admin = data.role === "admin";
  const tabs: [Tab, string][] = [["tasks", "任务广场"], student ? ["records", "我的工时"] : ["hours", "义工时"]];
  if (admin || teacher) tabs.push(["accounts", admin ? "账号管理" : "学生注册"]);
  tabs.push(["profile", "个人资料"]);

  return (
    <div className="school-shell">
      <header className="school-header">
        <div className="school-heading">
          <HandHeart aria-hidden="true" />
          <strong>校园志愿服务</strong>
        </div>
        <div className="school-actions">
          <span>
            {data.name} · {roleLabels[data.role]}
          </span>
          <Button variant="neutral" onClick={() => void logout()}>
            退出
          </Button>
        </div>
      </header>
      <main className="school-main">
        <nav className="school-nav" aria-label="校务功能">
          {tabs.map(([key, label]) => (
            <button
              key={key}
              type="button"
              aria-current={key === tab ? "page" : undefined}
              onClick={() => {
                setTab(key);
                setNotice(undefined);
              }}
            >
              {label}
            </button>
          ))}
        </nav>
        <div className="school-page-title">
          <h1>{tabs.find(([key]) => key === tab)?.[1]}</h1>
          {student && tab === "records" && studentHoursView === "mine" && (
            <div>
              <span className="school-muted">已获义工时</span>
              <strong>{formatVolunteerMinutes(data.totalMinutes)}</strong>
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
              {teacher && (
                <>
                  <QuickPublishForm run={run} />
                  <h2 className="school-task-list-title mu-label">我发布的任务</h2>
                </>
              )}
              {data.tasks.length ? (
                <div className="school-grid">
                  {data.tasks.map((task) => (
                    <TaskCard key={task.id} task={task} student={student} run={run} />
                  ))}
                </div>
              ) : (
                <p className="school-empty">目前没有已发布任务。</p>
              )}
            </>
          )}
          {tab === "records" && student && (
            <>
              {data.canReviewDelegatedTasks && (
                <nav className="school-nav school-report-nav" aria-label="义工时子栏">
                  <button
                    type="button"
                    aria-current={studentHoursView === "mine" ? "page" : undefined}
                    onClick={() => setStudentHoursView("mine")}
                  >
                    我的记录
                  </button>
                  <button
                    type="button"
                    aria-current={studentHoursView === "review" ? "page" : undefined}
                    onClick={() => setStudentHoursView("review")}
                  >
                    完成审核
                  </button>
                </nav>
              )}
              {data.canReviewDelegatedTasks && studentHoursView === "review" ? (
                <EnrollmentList items={data.delegatedReviews} student={false} run={run} />
              ) : (
                <EnrollmentList items={data.enrollments} student run={run} />
              )}
            </>
          )}
          {tab === "hours" && (teacher || admin) && (
            <VolunteerHoursReport
              dateFormatter={dateFormatter}
              review={<EnrollmentList items={data.enrollments} student={false} run={run} />}
            />
          )}
          {tab === "accounts" && (admin || teacher) && (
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
                >
                  <h3>创建教师账号</h3>
                  <AccountFields />
                  <Button type="submit" variant="primary">
                    创建账号
                  </Button>
                </form>
              )}
              <section className="school-card">
                <h3>待审核的学生注册</h3>
                {data.registrations.length === 0 && <p className="school-muted">没有待审核申请。</p>}
                {data.registrations.map((r) => (
                  <div className="school-request" key={r.id}>
                    <strong>{r.name}</strong>
                    <p>
                      {r.username} · {r.className}
                    </p>
                    <div className="school-actions">
                      <Button
                        variant="primary"
                        onClick={() => void run(() => api.reviewRegistration({ registrationId: r.id, approve: true }), "已批准学生注册。")}
                      >
                        批准
                      </Button>
                      {admin && (
                        <Button
                          variant="neutral"
                          onClick={() =>
                            void run(() => api.reviewRegistration({ registrationId: r.id, approve: false }), "已驳回学生注册。")
                          }
                        >
                          驳回
                        </Button>
                      )}
                    </div>
                  </div>
                ))}
              </section>
            </div>
          )}
          {tab === "profile" && (
            <div className="school-grid">
              {teacher && data.teacherProfile && <TeacherProfileForm profile={data.teacherProfile} run={run} />}
              <ImageForm kind="avatar" title="个人头像" run={run} />
              {admin && <ImageForm kind="icon" title="校园图标" run={run} />}
            </div>
          )}
        </fieldset>
      </main>
    </div>
  );
}
