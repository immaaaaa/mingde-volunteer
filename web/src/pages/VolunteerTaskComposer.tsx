import { Button } from "@usememos/ui";
import { PenLine } from "lucide-react";
import { type FormEvent, useId, useRef, useState } from "react";
import { useVolunteerReviewerCandidates } from "@/hooks/useVolunteerDashboard";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import { volunteerCheckout, volunteerDuration, volunteerTimeStep } from "@/lib/volunteer-time";
import type { VolunteerTask } from "@/types/proto/api/volunteer_service_pb";

function localTime(value?: string) {
  return value ? new Date(Date.parse(value) + 8 * 3600000).toISOString().slice(0, 16) : "";
}

export default function VolunteerTaskComposer({
  run,
  task,
  onClose,
}: {
  run: VolunteerAction;
  task?: VolunteerTask;
  onClose?: () => void;
}) {
  const titleId = useId();
  const reviewerInputId = useId();
  const detailsId = useId();
  const titleInput = useRef<HTMLInputElement>(null);
  const publishButton = useRef<HTMLElement>(null);
  const [expanded, setExpanded] = useState(Boolean(task));
  const [location, setLocation] = useState(task?.location ?? "");
  const [coordinates, setCoordinates] = useState<{ latitude: number; longitude: number } | undefined>(task?.coordinates);
  const [reviewerName, setReviewerName] = useState(task?.reviewerName ?? "");
  const [reviewerError, setReviewerError] = useState("");
  const [hours, setHours] = useState(String(task ? task.estimatedMinutes / 60 : 1));
  const [dateErrors, setDateErrors] = useState<{ startsAt?: string; deadline?: string }>({});
  const reviewers = useVolunteerReviewerCandidates(expanded);
  const initialStart = localTime(task?.startsAt);
  const initialDeadline = localTime(task?.deadline);
  const [startsAt, setStartsAt] = useState(initialStart);
  const [deadline, setDeadline] = useState(initialDeadline);
  const [followStart, setFollowStart] = useState(!task);

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const name = reviewerName.trim();
    const matches = reviewers.data?.students.filter((student) => student.name === name);
    if (name && (!matches || matches.length !== 1)) {
      setReviewerError("输入有误：姓名不存在或存在重名，请核对学生姓名。");
      return;
    }
    setReviewerError("");
    const reviewerId = name && matches ? matches[0].studentId : 0;
    const form = e.currentTarget;
    const values = new FormData(form);
    const startValue = values.get("startsAt");
    const deadlineValue = values.get("deadline");
    const unchangedStart = task && startValue === initialStart;
    const unchangedDeadline = task && deadlineValue === initialDeadline;
    const startsAt = new Date(unchangedStart ? task.startsAt : `${startValue}+08:00`);
    const deadline = new Date(unchangedDeadline ? task.deadline : `${deadlineValue}+08:00`);
    const now = Date.now();
    const errors: typeof dateErrors = {};
    if (Number.isNaN(startsAt.getTime())) {
      errors.startsAt = "请输入有效的活动时间。";
    } else if (!unchangedStart && startsAt.getTime() <= now) {
      errors.startsAt = "活动时间必须晚于当前时间。";
    }
    if (Number.isNaN(deadline.getTime())) {
      errors.deadline = "请输入有效的报名截止时间。";
    } else if (!unchangedDeadline && deadline.getTime() <= now) {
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
    const payload = new FormData();
    payload.set(
      "task",
      JSON.stringify({
        title: String(values.get("title")),
        description: String(values.get("description")),
        location,
        startsAt: startsAt.toISOString(),
        deadline: deadline.toISOString(),
        capacity: Number(values.get("capacity")),
        estimatedMinutes: Math.round(Number(hours) * 60),
        reviewerStudentId: reviewerId,
        coordinates: coordinates && { latitude: coordinates.latitude, longitude: coordinates.longitude },
      }),
    );
    for (const file of task?.attachments ?? []) payload.append("keep", file.id);
    void run(
      async () => {
        await schoolFetch(task ? `tasks/${task.id}` : "tasks", { method: task ? "PUT" : "POST", body: payload });
        if (task) {
          onClose?.();
          return;
        }
        form.reset();
        setStartsAt("");
        setDeadline("");
        setFollowStart(true);
        setLocation("");
        setCoordinates(undefined);
        setReviewerName("");
        setHours("1");
        setExpanded(false);
      },
      task ? "任务修改已保存。" : "任务已发布。",
    );
  }

  return (
    <form
      className="school-card school-quick-publish"
      data-expanded={expanded}
      aria-label={task ? "修改任务" : "快捷发布任务"}
      onSubmit={submit}
    >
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
          defaultValue={task?.title}
          placeholder={expanded ? "任务名称" : "写下要发布的任务…"}
          onFocus={() => setExpanded(true)}
          required
          maxLength={80}
        />
      </div>
      <div id={detailsId} className="school-form school-compose-details" hidden={!expanded}>
        <label>
          任务说明
          <textarea name="description" defaultValue={task?.description} required maxLength={3000} />
        </label>
        <label>
          活动地点
          <input name="location" value={location} onChange={(e) => setLocation(e.target.value)} required maxLength={90} />
        </label>
        <div className="school-columns school-task-time-grid">
          <div className="school-date-field">
            <label>
              活动时间（北京时间）
              <input
                name="startsAt"
                type="datetime-local"
                step={300}
                value={startsAt}
                required
                aria-invalid={Boolean(dateErrors.startsAt)}
                aria-describedby={dateErrors.startsAt ? `${detailsId}-starts-error` : undefined}
                onChange={(event) => {
                  setStartsAt(event.target.value);
                  if (followStart) setDeadline(event.target.value);
                  setDateErrors({});
                }}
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
                step={300}
                value={deadline}
                required
                aria-invalid={Boolean(dateErrors.deadline)}
                aria-describedby={dateErrors.deadline ? `${detailsId}-deadline-error` : undefined}
                onChange={(event) => {
                  setDeadline(event.target.value);
                  setFollowStart(false);
                  setDateErrors(({ startsAt }) => ({ startsAt }));
                }}
              />
            </label>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              onClick={() => {
                setDeadline(startsAt);
                setFollowStart(true);
                setDateErrors(({ startsAt: error }) => ({ startsAt: error }));
              }}
            >
              延用活动时间
            </Button>
            {dateErrors.deadline && (
              <span id={`${detailsId}-deadline-error`} className="school-field-error" role="alert">
                {dateErrors.deadline}
              </span>
            )}
          </div>
          <label>
            招募人数
            <input
              name="capacity"
              type="number"
              min={Math.max(1, task?.claimed ?? 0)}
              max={10000}
              defaultValue={task?.capacity ?? 10}
              required
            />
          </label>
          <label>
            预计工时（小时）
            <input
              name="estimatedHours"
              type="number"
              min={1 / 60}
              max={24}
              step="any"
              value={hours}
              onChange={(event) => setHours(event.target.value)}
              required
            />
          </label>
        </div>
        <label>
          签退时间（北京时间）
          <input
            type="datetime-local"
            step={volunteerTimeStep(volunteerCheckout(startsAt, hours))}
            value={volunteerCheckout(startsAt, hours)}
            required
            onChange={(event) => {
              const value = volunteerDuration(startsAt, event.target.value);
              if (value) {
                setHours(value);
                setDateErrors({});
              } else setDateErrors({ startsAt: "签退须晚于签到且总时长不超过 24 小时。" });
            }}
          />
        </label>
        <div className="grid gap-2">
          <label htmlFor={reviewerInputId}>学生负责人（选填）</label>
          <input
            id={reviewerInputId}
            value={reviewerName}
            onChange={(event) => {
              setReviewerName(event.target.value);
              setReviewerError("");
            }}
            placeholder="直接输入学生姓名"
          />
          {reviewerError && (
            <p className="school-field-error" role="alert">
              {reviewerError}
            </p>
          )}
        </div>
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
            onClick={() => {
              if (task) onClose?.();
              else {
                publishButton.current?.focus();
                setExpanded(false);
              }
            }}
          >
            {task ? "取消修改" : "收起"}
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
          {task ? "保存修改" : "发布任务"}
        </Button>
      </div>
    </form>
  );
}
