import { ImagePlus, PenLine } from "lucide-react";
import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import VolunteerCheckbox from "@/components/VolunteerCheckbox";
import VolunteerDateInput from "@/components/VolunteerDateInput";
import { useVolunteerReviewerCandidates } from "@/hooks/useVolunteerDashboard";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import { volunteerCheckout, volunteerDuration, volunteerTimeStep } from "@/lib/volunteer-time";
import type { VolunteerTask } from "@/types/proto/api/volunteer_service_pb";
import { slotBase, timedName } from "./VolunteerSlots";
import { TaskFilePreview } from "./VolunteerTaskMedia";

function localTime(value?: string) {
  return value ? new Date(Date.parse(value) + 8 * 3600000).toISOString().slice(0, 16) : "";
}

type PositionDraft = {
  key: string;
  id: number;
  name: string;
  startsAt: string;
  endsAt: string;
  capacity: string;
  claimed: number;
};

function positionMinutes(position: PositionDraft) {
  return Math.round((Date.parse(`${position.endsAt}+08:00`) - Date.parse(`${position.startsAt}+08:00`)) / 60000);
}

export default function VolunteerTaskComposer({
  run,
  task,
  onClose,
  wide = false,
}: {
  run: VolunteerAction;
  task?: VolunteerTask;
  onClose?: () => void;
  wide?: boolean;
}) {
  const titleId = useId();
  const reviewerInputId = useId();
  const detailsId = useId();
  const titleInput = useRef<HTMLInputElement>(null);
  const publishButton = useRef<HTMLElement>(null);
  const imageInput = useRef<HTMLInputElement>(null);
  const [images, setImages] = useState<File[]>([]);
  const [savedFiles, setSavedFiles] = useState(task?.attachments ?? []);
  const [imageError, setImageError] = useState("");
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
  const [allowRepeat, setAllowRepeat] = useState(task?.allowRepeat ?? false);
  const [participationStart, setParticipationStart] = useState(task?.participationStart ?? "");
  const [participationEnd, setParticipationEnd] = useState(task?.participationEnd ?? "");
  const [positionsEnabled, setPositionsEnabled] = useState(task?.positionsEnabled ?? false);
  const [positions, setPositions] = useState<PositionDraft[]>(() =>
    (task?.positions ?? []).map((position) => ({
      key: String(position.id),
      id: position.id,
      name: task?.allowRepeat ? slotBase(position.name) : position.name,
      startsAt: localTime(position.startsAt),
      endsAt: localTime(position.endsAt),
      capacity: String(position.capacity),
      claimed: position.claimed,
    })),
  );
  const [positionsError, setPositionsError] = useState("");

  function newPosition(index: number): PositionDraft {
    const seed = startsAt || new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 16);
    return {
      key: `draft-${Date.now()}-${index}`,
      id: 0,
      name: `岗位${positions.length + 1}`,
      startsAt: seed,
      endsAt: volunteerCheckout(seed, "1") || seed,
      capacity: "10",
      claimed: 0,
    };
  }

  const earliestPosition = positions
    .map((position) => position.startsAt)
    .filter(Boolean)
    .sort()[0];

  useEffect(() => {
    const form = titleInput.current?.form;
    if (wide && form && form.getBoundingClientRect().top < 0) form.scrollIntoView({ block: "start" });
  }, [wide]);

  useEffect(() => {
    if (positionsEnabled && followStart && earliestPosition) setDeadline(earliestPosition);
  }, [positionsEnabled, followStart, earliestPosition]);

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
    const readyPositions: { id: number; name: string; startsAt: string; endsAt: string; minutes: number; capacity: number }[] = [];
    if (positionsEnabled) {
      let positionError = "";
      const names = new Set<string>();
      for (const position of positions) {
        const grouped = allowRepeat && positions.some((item) => item !== position && item.name.trim() === position.name.trim());
        const name = grouped ? timedName(position) : position.name.trim();
        const minutes = positionMinutes(position);
        const capacity = Number(position.capacity);
        if (!position.name.trim()) positionError ||= "请填写岗位名称。";
        else if (names.has(name)) positionError ||= "岗位名称不能重复。";
        else if (!Number.isFinite(minutes) || minutes < 1 || minutes > 1440)
          positionError ||= "岗位结束时间须晚于开始时间且不超过 24 小时。";
        else if (!Number.isInteger(capacity) || capacity < 1 || capacity > 10000) positionError ||= "请填写 1 至 10000 的岗位名额。";
        if (positionError) break;
        names.add(name);
        readyPositions.push({
          id: position.id,
          name,
          startsAt: new Date(`${position.startsAt}+08:00`).toISOString(),
          endsAt: new Date(`${position.endsAt}+08:00`).toISOString(),
          minutes,
          capacity,
        });
      }
      if (!positions.length) positionError = "请至少添加一个岗位。";
      setPositionsError(positionError);
      if (positionError) return;
    }
    setPositionsError("");
    const startValue = values.get("startsAt");
    const deadlineValue = values.get("deadline");
    const unchangedStart = task && startValue === initialStart;
    const unchangedDeadline = task && deadlineValue === initialDeadline;
    const startsAt = positionsEnabled
      ? new Date(readyPositions.map((position) => position.startsAt).sort()[0])
      : new Date(unchangedStart ? task.startsAt : `${startValue}+08:00`);
    const deadline = new Date(unchangedDeadline ? task.deadline : `${deadlineValue}+08:00`);
    const errors: typeof dateErrors = {};
    if (!positionsEnabled && !allowRepeat && Number.isNaN(startsAt.getTime())) {
      errors.startsAt = "请输入有效的活动时间。";
    }
    if (Number.isNaN(deadline.getTime())) {
      errors.deadline = "请输入有效的报名截止时间。";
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
        startsAt: allowRepeat && !positionsEnabled ? "" : startsAt.toISOString(),
        deadline: deadline.toISOString(),
        capacity: positionsEnabled ? readyPositions.reduce((sum, position) => sum + position.capacity, 0) : Number(values.get("capacity")),
        estimatedMinutes: positionsEnabled
          ? Math.max(...readyPositions.map((position) => position.minutes))
          : Math.round(Number(hours) * 60),
        reviewerStudentId: reviewerId,
        allowRepeat,
        positionsEnabled,
        positions: readyPositions,
        participationStart,
        participationEnd,
        coordinates: coordinates && { latitude: coordinates.latitude, longitude: coordinates.longitude },
      }),
    );
    for (const file of savedFiles) payload.append("keep", file.id);
    for (const file of images) payload.append("attachment", file);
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
        setImages([]);
        setSavedFiles([]);
        setImageError("");
        setReviewerName("");
        setHours("1");
        setAllowRepeat(false);
        setParticipationStart("");
        setParticipationEnd("");
        setPositionsEnabled(false);
        setPositions([]);
        setPositionsError("");
        setExpanded(false);
      },
      task ? "任务修改已保存。" : "任务已发布。",
    );
  }

  const locationField = (
    <label>
      活动地点
      <input name="location" value={location} onChange={(e) => setLocation(e.target.value)} required maxLength={90} />
    </label>
  );

  const participationDates = allowRepeat && (
    <>
      <label>
        <span className="school-task-field-heading">可参与开始日期</span>
        <VolunteerDateInput
          type="date"
          required
          value={participationStart}
          onValueChange={(nextValue) => setParticipationStart(nextValue)}
        />
      </label>
      <label>
        <span className="school-task-field-heading">可参与结束日期</span>
        <VolunteerDateInput
          type="date"
          required
          min={participationStart}
          value={participationEnd}
          onValueChange={(nextValue) => {
            setParticipationEnd(nextValue);
            if (followStart && nextValue) setDeadline(`${nextValue}T23:59`);
          }}
        />
      </label>
    </>
  );

  return (
    <form
      className={`school-card school-quick-publish${wide ? " school-card-wide" : ""}`}
      data-expanded={expanded}
      aria-label={task ? "修改任务" : "快捷发布任务"}
      onSubmit={submit}
      data-glass-host
    >
      <SchoolGlass />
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
        <div className="school-actions">
          <SchoolGlassButton type="button" variant="neutral" icon={<ImagePlus />} onClick={() => imageInput.current?.click()}>
            添加图片
          </SchoolGlassButton>
          <input
            ref={imageInput}
            type="file"
            className="mu-visually-hidden"
            aria-label="上传活动图片"
            accept="image/jpeg,image/png,image/gif,image/webp"
            multiple
            onChange={(event) => {
              const added = Array.from(event.target.files ?? []);
              if (
                added.some(
                  (file) =>
                    !["image/jpeg", "image/png", "image/gif", "image/webp"].includes(file.type) ||
                    file.size < 1 ||
                    file.size > 20 * 1024 * 1024,
                )
              ) {
                setImageError("请选择不超过 20 MB 的 JPEG、PNG、GIF 或 WebP 图片。");
                return;
              }
              if (images.length + savedFiles.length + added.length > 5) {
                setImageError("每项活动最多保留 5 个附件。");
                return;
              }
              setImages([...images, ...added]);
              setImageError("");
              event.target.value = "";
            }}
          />
        </div>
        {imageError && (
          <p role="alert" className="school-field-error">
            {imageError}
          </p>
        )}
        {(savedFiles.length > 0 || images.length > 0) && (
          <ul className="school-draft-files">
            {savedFiles.map((file) => (
              <li key={file.id}>
                <TaskFilePreview file={file} />
                <SchoolGlassButton
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setSavedFiles(savedFiles.filter((item) => item.id !== file.id))}
                >
                  移除 {file.name}
                </SchoolGlassButton>
              </li>
            ))}
            {images.map((file, index) => (
              <li key={`${file.name}-${index}`}>
                <TaskFilePreview file={{ id: String(index), name: file.name, mime: file.type }} draft={file} />
                <SchoolGlassButton
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setImages(images.filter((_, item) => item !== index))}
                >
                  移除 {file.name}
                </SchoolGlassButton>
              </li>
            ))}
          </ul>
        )}
        <div className="school-choice-row">
          <label className="school-choice">
            <VolunteerCheckbox
              checked={allowRepeat}
              onChange={(event) => {
                if (!event.target.checked && positionsEnabled) {
                  setPositions(
                    positions.map((p) =>
                      positions.some((other) => other !== p && other.name.trim() === p.name.trim()) ? { ...p, name: timedName(p) } : p,
                    ),
                  );
                }
                setAllowRepeat(event.target.checked);
                const today = new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 10);
                const monthStart = `${today.slice(0, 7)}-01`;
                const monthEnd = new Date(Date.UTC(Number(today.slice(0, 4)), Number(today.slice(5, 7)), 0)).toISOString().slice(0, 10);
                if (!participationStart) setParticipationStart(monthStart);
                if (!participationEnd) setParticipationEnd(monthEnd);
                if (followStart && event.target.checked) setDeadline(`${participationEnd || monthEnd}T23:59`);
                if (followStart && !event.target.checked) setDeadline(startsAt);
              }}
            />
            允许重复参与（长期活动）
          </label>
          <label className="school-choice">
            <VolunteerCheckbox
              checked={positionsEnabled}
              onChange={(event) => {
                const enabled = event.target.checked;
                setPositionsEnabled(enabled);
                setPositionsError("");
                if (!enabled) return;
                if (!positions.length) setPositions([newPosition(0)]);
                if (followStart && startsAt) setDeadline(startsAt);
              }}
            />
            开启岗位分配（学生报名时选择岗位）
          </label>
        </div>
        {allowRepeat && (
          <>
            <p className="school-muted">
              同一学生可登记多次，每次独立签名和审批，参与时段不能重叠。招募人数按学生人数计算。
              {positionsEnabled ? "开启岗位分配后，同一岗位限报一次，岗位时间须落在可参与日期内。" : ""}
            </p>
            {positionsEnabled && <div className="school-task-capacity-grid">{participationDates}</div>}
          </>
        )}
        {positionsEnabled && (
          <p className="school-muted">每个岗位独立名额，岗位时长即默认工时。活动时间以各岗位为准。岗位可跨天，同一岗位限报一次。</p>
        )}
        <div className={`school-columns school-task-time-grid${positionsEnabled ? " school-position-details" : ""}`}>
          {positionsEnabled && locationField}
          {!positionsEnabled && participationDates}
          {!positionsEnabled && !allowRepeat && (
            <div className="school-date-field">
              <label>
                活动时间（北京时间）
                <VolunteerDateInput
                  name="startsAt"
                  type="datetime-local"
                  step={300}
                  value={startsAt}
                  required
                  aria-invalid={Boolean(dateErrors.startsAt)}
                  aria-describedby={dateErrors.startsAt ? `${detailsId}-starts-error` : undefined}
                  onValueChange={(nextValue) => {
                    setStartsAt(nextValue);
                    if (followStart) setDeadline(allowRepeat && participationEnd ? `${participationEnd}T23:59` : nextValue);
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
          )}
          {!positionsEnabled && !allowRepeat && (
            <label>
              签退时间（北京时间）
              <VolunteerDateInput
                type="datetime-local"
                step={volunteerTimeStep(volunteerCheckout(startsAt, hours))}
                value={volunteerCheckout(startsAt, hours)}
                required
                onValueChange={(nextValue) => {
                  const value = volunteerDuration(startsAt, nextValue);
                  if (value) {
                    setHours(value);
                    setDateErrors({});
                  } else setDateErrors({ startsAt: "签退须晚于签到且总时长不超过 24 小时。" });
                }}
              />
            </label>
          )}
          <div className="school-date-field">
            <div className="school-task-field-heading">
              <label htmlFor={`${detailsId}-deadline`}>
                {allowRepeat && !positionsEnabled ? "登记截止（北京时间）" : "报名截止（北京时间）"}
              </label>
            </div>
            <VolunteerDateInput
              id={`${detailsId}-deadline`}
              name="deadline"
              type="datetime-local"
              step={allowRepeat && !positionsEnabled ? 60 : 300}
              value={deadline}
              required
              aria-invalid={Boolean(dateErrors.deadline)}
              aria-describedby={dateErrors.deadline ? `${detailsId}-deadline-error` : undefined}
              onValueChange={(nextValue) => {
                setDeadline(nextValue);
                setFollowStart(false);
                setDateErrors(({ startsAt }) => ({ startsAt }));
              }}
            />
            {dateErrors.deadline && (
              <span id={`${detailsId}-deadline-error`} className="school-field-error" role="alert">
                {dateErrors.deadline}
              </span>
            )}
          </div>
        </div>
        {positionsEnabled && (
          <div className="school-position-editor">
            <div className="school-actions">
              <SchoolGlassButton
                type="button"
                variant="neutral"
                disabled={positions.length >= 20}
                onClick={() => setPositions([...positions, newPosition(positions.length)])}
              >
                添加岗位
              </SchoolGlassButton>
              <span className="school-muted">共 {positions.length} 个岗位</span>
            </div>
            <div className="school-position-editor-head" aria-hidden="true">
              <span>岗位名称</span>
              <span>开始时间</span>
              <span>结束时间</span>
              <span>时长</span>
              <span>名额</span>
              <span />
            </div>
            {positions.map((position, index) => {
              const duration = volunteerDuration(position.startsAt, position.endsAt);
              return (
                <div className="school-position-editor-row" key={position.key}>
                  <label className="school-position-name">
                    <span className="school-position-label">岗位名称</span>
                    <input
                      value={position.name}
                      maxLength={50}
                      required
                      placeholder="如：上午引导"
                      onChange={(event) =>
                        setPositions(positions.map((item, i) => (i === index ? { ...item, name: event.target.value } : item)))
                      }
                    />
                    {allowRepeat && (
                      <SchoolGlassButton
                        type="button"
                        variant="ghost"
                        disabled={!position.name.trim() || !position.endsAt}
                        onClick={() => {
                          const slot = {
                            ...newPosition(positions.length),
                            name: position.name,
                            capacity: position.capacity,
                            startsAt: position.endsAt,
                            endsAt: volunteerCheckout(position.endsAt, "1"),
                          };
                          setPositions([...positions.slice(0, index + 1), slot, ...positions.slice(index + 1)]);
                        }}
                      >
                        添加时段
                      </SchoolGlassButton>
                    )}
                  </label>
                  <label className="school-position-start">
                    <span className="school-position-label">开始时间</span>
                    <VolunteerDateInput
                      type="datetime-local"
                      step={300}
                      value={position.startsAt}
                      required
                      onValueChange={(nextValue) =>
                        setPositions(positions.map((item, i) => (i === index ? { ...item, startsAt: nextValue } : item)))
                      }
                    />
                  </label>
                  <label className="school-position-end">
                    <span className="school-position-label">结束时间</span>
                    <VolunteerDateInput
                      type="datetime-local"
                      step={300}
                      value={position.endsAt}
                      required
                      onValueChange={(nextValue) =>
                        setPositions(positions.map((item, i) => (i === index ? { ...item, endsAt: nextValue } : item)))
                      }
                    />
                  </label>
                  <span className="school-position-duration">
                    <span className="school-position-label">时长</span>
                    {duration ? `${Number(duration).toFixed(1)} 小时` : "—"}
                  </span>
                  <label className="school-position-capacity">
                    <span className="school-position-label">名额</span>
                    <input
                      type="number"
                      min={1}
                      max={10000}
                      value={position.capacity}
                      required
                      onChange={(event) =>
                        setPositions(positions.map((item, i) => (i === index ? { ...item, capacity: event.target.value } : item)))
                      }
                    />
                  </label>
                  <SchoolGlassButton
                    type="button"
                    variant="ghost"
                    aria-label={`删除岗位 ${index + 1}`}
                    disabled={positions.length <= 1}
                    title={positions.length <= 1 ? "至少保留一个岗位" : "删除岗位"}
                    onClick={() => setPositions(positions.filter((_, i) => i !== index))}
                  >
                    <svg
                      className="school-position-trash"
                      aria-hidden="true"
                      viewBox="0 -2 32 40"
                      width="28"
                      height="35"
                      fill="none"
                      stroke="currentColor"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    >
                      <path d="M7 11.5h18M12 11.5v-2a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
                      <path d="M23 12.5v14a2 2 0 0 1-2 2H11a2 2 0 0 1-2-2v-14M14 17.5v6m4-6v6" />
                    </svg>
                  </SchoolGlassButton>
                </div>
              );
            })}
            {positionsError && (
              <p role="alert" className="school-field-error">
                {positionsError}
              </p>
            )}
          </div>
        )}
        {!positionsEnabled && (
          <div className="school-task-capacity-grid school-task-details-grid">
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
              {allowRepeat ? "每次参考工时（小时）" : "预计工时（小时）"}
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
            {locationField}
          </div>
        )}
        <div className="grid gap-2">
          <label htmlFor={reviewerInputId}>负责学生（选填）</label>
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
          <SchoolGlassButton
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
          </SchoolGlassButton>
        )}
        <SchoolGlassButton
          ref={publishButton}
          type={expanded ? "submit" : "button"}
          variant="primary"
          aria-controls={expanded ? undefined : detailsId}
          aria-expanded={expanded ? undefined : false}
          onClick={expanded ? undefined : () => titleInput.current?.focus()}
        >
          {task ? "保存修改" : "发布任务"}
        </SchoolGlassButton>
      </div>
    </form>
  );
}
