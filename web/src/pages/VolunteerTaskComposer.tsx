import { Button, Combobox } from "@usememos/ui";
import { AudioLines, Image, MapPin, Mic, PenLine } from "lucide-react";
import { type FormEvent, useId, useRef, useState } from "react";
import { AudioRecorderPanel } from "@/components/MemoEditor/edit/components/AudioRecorderPanel";
import { useAudioRecorder } from "@/components/MemoEditor/edit/hooks/useAudioRecorder";
import { useVolunteerReviewerCandidates } from "@/hooks/useVolunteerDashboard";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerReviewerCandidate, VolunteerTask } from "@/types/proto/api/volunteer_service_pb";
import { TaskFilePreview, TaskLocationPicker } from "./VolunteerTaskMedia";

const imageTypes = "image/jpeg,image/png,image/gif,image/webp";
const audioTypes = ".mp3,.wav,.ogg,.webm,.m4a";
const fileLimit = 20 * 1024 * 1024;

type ReviewerOption = Pick<VolunteerReviewerCandidate, "studentId" | "username" | "name" | "className">;

function reviewerMatches(student: ReviewerOption, query: string) {
  const term = query.trim().toLowerCase();
  return student.username.toLowerCase().includes(term) || student.name.toLowerCase().includes(term);
}

function reviewerLabel(student: ReviewerOption) {
  return student.username ? `${student.name} · ${student.username}` : student.name;
}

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
  const imageInput = useRef<HTMLInputElement>(null);
  const audioInput = useRef<HTMLInputElement>(null);
  const fileId = useRef(0);
  const [expanded, setExpanded] = useState(Boolean(task));
  const [location, setLocation] = useState(task?.location ?? "");
  const [coordinates, setCoordinates] = useState<{ latitude: number; longitude: number } | undefined>(task?.coordinates);
  const [selectingLocation, setSelectingLocation] = useState(false);
  const [reviewerId, setReviewerId] = useState(task?.reviewerStudentId ?? 0);
  const [files, setFiles] = useState<{ id: number; file: File }[]>([]);
  const [savedFiles, setSavedFiles] = useState(task?.attachments ?? []);
  const [fileError, setFileError] = useState("");
  const [dateErrors, setDateErrors] = useState<{ startsAt?: string; deadline?: string }>({});
  const reviewers = useVolunteerReviewerCandidates(expanded);
  const reviewerOptions: ReviewerOption[] = reviewers.data?.students ?? [];
  const selectedReviewer =
    reviewerOptions.find((student) => student.studentId === reviewerId) ??
    (task && reviewerId !== 0 && task.reviewerStudentId === reviewerId
      ? { studentId: reviewerId, name: task.reviewerName, username: "", className: "" }
      : null);
  const initialStart = localTime(task?.startsAt);
  const initialDeadline = localTime(task?.deadline);
  const [startsAt, setStartsAt] = useState(initialStart);
  const [deadline, setDeadline] = useState(initialDeadline);
  const [followStart, setFollowStart] = useState(!task);

  function addFiles(added: File[]) {
    if (!added.length) return;
    if (added.some((file) => file.size < 1 || file.size > fileLimit)) {
      setFileError("每个附件须小于或等于 20 MB，且不能为空。");
      return;
    }
    if (files.length + savedFiles.length + added.length > 5) {
      setFileError("每项任务最多添加 5 个附件。");
      return;
    }
    setFiles([...files, ...added.map((file) => ({ id: ++fileId.current, file }))]);
    setFileError("");
  }

  const recorder = useAudioRecorder({ onRecordingComplete: (localFile) => addFiles([localFile.file]) });

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (recorder.isBusy) return;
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
        estimatedMinutes: Math.round(Number(values.get("estimatedHours")) * 60),
        reviewerStudentId: reviewerId,
        coordinates: coordinates && { latitude: coordinates.latitude, longitude: coordinates.longitude },
      }),
    );
    for (const file of savedFiles) payload.append("keep", file.id);
    for (const item of files) payload.append("attachment", item.file);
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
        setFiles([]);
        setReviewerId(0);
        setFileError("");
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
        <div className="school-actions school-task-tools" aria-label="插入任务内容">
          <Button type="button" variant="neutral" icon={<Image />} onClick={() => imageInput.current?.click()}>
            图片
          </Button>
          <Button type="button" variant="neutral" icon={<AudioLines />} onClick={() => audioInput.current?.click()}>
            音频
          </Button>
          <Button type="button" variant="neutral" icon={<Mic />} disabled={recorder.isBusy} onClick={() => void recorder.startRecording()}>
            录音
          </Button>
          <Button type="button" variant="neutral" icon={<MapPin />} onClick={() => setSelectingLocation(true)}>
            地点
          </Button>
          <input
            ref={imageInput}
            type="file"
            aria-label="上传任务图片"
            accept={imageTypes}
            multiple
            hidden
            onChange={(e) => {
              addFiles(Array.from(e.target.files ?? []));
              e.target.value = "";
            }}
          />
          <input
            ref={audioInput}
            type="file"
            aria-label="上传任务音频"
            accept={audioTypes}
            multiple
            hidden
            onChange={(e) => {
              addFiles(Array.from(e.target.files ?? []));
              e.target.value = "";
            }}
          />
        </div>
        {recorder.isBusy && (
          <AudioRecorderPanel
            audioRecorder={recorder}
            mediaStream={recorder.recordingStream}
            onStop={() => recorder.stopRecording()}
            onCancel={recorder.resetRecording}
          />
        )}
        {!recorder.isBusy && recorder.error && recorder.status === "error" && (
          <p className="school-field-error" role="alert">
            {recorder.error}
          </p>
        )}
        {recorder.status === "unsupported" && <p className="school-muted">录音需要浏览器安全连接，可使用音频上传。</p>}
        {fileError && (
          <p className="school-field-error" role="alert">
            {fileError}
          </p>
        )}
        {(savedFiles.length > 0 || files.length > 0) && (
          <ul className="school-draft-files">
            {savedFiles.map((file) => (
              <li key={file.id}>
                <TaskFilePreview file={file} />
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  aria-label={`移除 ${file.name}`}
                  onClick={() => {
                    setSavedFiles(savedFiles.filter((item) => item.id !== file.id));
                    setFileError("");
                  }}
                >
                  移除
                </Button>
              </li>
            ))}
            {files.map(({ id, file }) => (
              <li key={id}>
                <TaskFilePreview file={{ id: String(id), name: file.name, mime: file.type }} draft={file} />
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  aria-label={`移除 ${file.name}`}
                  onClick={() => {
                    setFiles(files.filter((item) => item.id !== id));
                    setFileError("");
                  }}
                >
                  移除
                </Button>
              </li>
            ))}
          </ul>
        )}
        <label>
          活动地点
          <input name="location" value={location} onChange={(e) => setLocation(e.target.value)} required maxLength={90} />
        </label>
        {coordinates && (
          <div className="school-actions">
            <span className="school-muted">已选地图位置</span>
            <Button type="button" size="sm" variant="ghost" onClick={() => setCoordinates(undefined)}>
              移除地图位置
            </Button>
          </div>
        )}
        {selectingLocation && (
          <TaskLocationPicker
            location={location}
            coordinates={coordinates}
            onClose={() => setSelectingLocation(false)}
            onChange={(name, point) => {
              setLocation(name);
              setCoordinates(point);
              setSelectingLocation(false);
            }}
          />
        )}
        <div className="school-columns">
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
              min={0.1}
              max={24}
              step={0.1}
              defaultValue={task ? (Math.max(1, Math.round(task.estimatedMinutes / 6)) / 10).toFixed(1) : "1.0"}
              required
            />
          </label>
        </div>
        <div className="grid gap-2">
          <label htmlFor={reviewerInputId}>学生负责人（选填）</label>
          <Combobox.Root
            items={reviewerOptions}
            value={selectedReviewer}
            onValueChange={(student) => {
              if (student) setReviewerId(student.studentId);
            }}
            filter={reviewerMatches}
            itemToStringLabel={reviewerLabel}
            isItemEqualToValue={(student, selected) => student.studentId === selected.studentId}
            disabled={!reviewers.data}
          >
            <Combobox.Input
              id={reviewerInputId}
              placeholder={reviewers.isFetching ? "正在读取学生…" : "输入学号或姓名"}
              triggerLabel="显示学生名单"
            />
            <Combobox.Popup>
              <Combobox.Empty>没有找到匹配的学生。</Combobox.Empty>
              <Combobox.List aria-label="可指派的学生">
                {(student: ReviewerOption) => (
                  <Combobox.Item key={student.studentId} value={student}>
                    <span className="truncate">
                      {student.name} · {student.username}
                      {student.className ? ` · ${student.className}` : ""}
                    </span>
                  </Combobox.Item>
                )}
              </Combobox.List>
            </Combobox.Popup>
          </Combobox.Root>
          {reviewerId !== 0 && (
            <Button type="button" variant="ghost" size="sm" onClick={() => setReviewerId(0)}>
              清除负责人
            </Button>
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
            disabled={recorder.isBusy}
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
          disabled={recorder.isBusy}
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
