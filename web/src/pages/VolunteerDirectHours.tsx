import { Dialog } from "@usememos/ui";
import { type FormEvent, useEffect, useState } from "react";
import { SchoolButton } from "@/components/SchoolButton";
import { SchoolGlass } from "@/components/SchoolGlass";
import VolunteerCheckbox from "@/components/VolunteerCheckbox";
import VolunteerCopyButton from "@/components/VolunteerCopyButton";
import VolunteerDateInput from "@/components/VolunteerDateInput";
import VolunteerSelect from "@/components/VolunteerSelect";
import { useVolunteerDashboard, useVolunteerHoursRecords, useVolunteerReviewerCandidates } from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import { localVolunteerTime, volunteerCheckout, volunteerDuration, volunteerTimeStep } from "@/lib/volunteer-time";
import { participationDefaults } from "./VolunteerParticipationTimes";

type Row = { id: number; positionId: string; hours: string; checkIn: string; checkOut: string; choice: "" | "skip" | "replace" };
const conflictStatuses: Record<string, string> = {
  approved: "已批准",
  submitted: "待审批",
  returned: "已退回",
  claimed: "已领取",
  upcoming: "已领取",
};

export default function VolunteerDirectHours({
  run,
  delegated = false,
  fixedTaskId,
}: {
  run: VolunteerAction;
  delegated?: boolean;
  fixedTaskId?: number;
}) {
  const { data: dashboard } = useVolunteerDashboard();
  const { data: candidates } = useVolunteerReviewerCandidates(true);
  const { data: records } = useVolunteerHoursRecords(!delegated);
  const [taskId, setTaskId] = useState(fixedTaskId === undefined ? "" : String(fixedTaskId));
  const [rows, setRows] = useState<Row[]>([]);
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [startsAt, setStartsAt] = useState("");
  const [estimate, setEstimate] = useState("1");
  const [names, setNames] = useState("");
  const [failures, setFailures] = useState<string[]>([]);
  const [reportOpen, setReportOpen] = useState(false);
  const [bulkHours, setBulkHours] = useState("");
  const [bulkCheckIn, setBulkCheckIn] = useState("");
  const [bulkCheckOut, setBulkCheckOut] = useState("");
  const [bulkPositionId, setBulkPositionId] = useState("");
  const [conflictsOpen, setConflictsOpen] = useState(false);
  const [error, setError] = useState("");
  const task = dashboard?.tasks.find((entry) => String(entry.id) === taskId);
  const positions = task?.positionsEnabled ? task.positions : [];
  const selectedBulkPosition = positions.find((position) => String(position.id) === bulkPositionId);
  useEffect(() => {
    if (fixedTaskId === undefined || !task) return;
    const times = participationDefaults(task.startsAt, task.estimatedMinutes, task.allowRepeat && !task.positionsEnabled);
    setBulkCheckIn(times.checkIn);
    setBulkHours(times.hours);
    setBulkCheckOut(times.checkOut);
  }, [fixedTaskId, task]);
  const existing = (id: number) =>
    !task?.allowRepeat ? records?.records.find((record) => record.taskId === Number(taskId) && record.studentId === id) : undefined;
  const conflicts = rows.filter((row) => existing(row.id));

  function update(id: number, changes: Partial<Row>) {
    setRows((current) =>
      current.map((row) => {
        if (row.id !== id) return row;
        const next = { ...row, ...changes };
        if (changes.checkOut !== undefined) {
          const hours = volunteerDuration(next.checkIn, next.checkOut);
          if (hours) next.hours = hours;
        } else next.checkOut = volunteerCheckout(next.checkIn, next.hours);
        return next;
      }),
    );
  }

  function save() {
    if (conflicts.some((row) => !row.choice)) return;
    const entries = rows.map((row) => ({
      studentId: row.id,
      ...(row.positionId ? { positionId: Number(row.positionId) } : {}),
      minutes: Math.round(Number(row.hours) * 60),
      revision: existing(row.id)?.reviewRevision ?? 0,
      expectedStatus: existing(row.id)?.status === "upcoming" ? "claimed" : (existing(row.id)?.status ?? ""),
      choice: row.choice,
      checkIn: row.checkIn ? new Date(`${row.checkIn}+08:00`).toISOString() : "",
      checkOut: row.checkOut ? new Date(`${row.checkOut}+08:00`).toISOString() : "",
    }));
    void run(
      async () => {
        try {
          const response = await schoolFetch("direct-hours", {
            method: "POST",
            body: JSON.stringify({
              partial: true,
              taskId: taskId === "new" ? 0 : Number(taskId),
              title,
              description,
              startsAt: taskId === "new" ? new Date(`${startsAt}+08:00`).toISOString() : "",
              estimatedMinutes: Math.round(Number(estimate) * 60),
              entries,
            }),
          });
          const result = (await response.json()) as { taskId: number; imported: number[]; failed: Record<string, string> };
          const failed = [
            ...failures,
            ...rows
              .filter((row) => result.failed[row.id])
              .map((row) => `${candidates?.students.find((student) => student.studentId === row.id)?.name}：${result.failed[row.id]}`),
          ];
          setFailures(failed);
          setReportOpen(failed.length > 0);
        } catch (cause) {
          setError(getErrorMessage(cause));
          throw cause;
        }
        setRows([]);
        setConflictsOpen(false);
        setTaskId(fixedTaskId === undefined ? "" : String(fixedTaskId));
        setBulkPositionId("");
        setTitle("");
        setDescription("");
        setStartsAt("");
      },
      delegated ? "提交已处理，成功记录由教师或管理员审核后生效。" : "录入已处理，请核对结果；未签名的记录需提醒学生补签。",
    );
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    if (!rows.length || (!delegated && !records) || !dashboard || !candidates) {
      setError("请填写有效学生姓名并等待数据加载完成。");
      if (failures.length) setReportOpen(true);
    } else if (rows.some((row) => !volunteerDuration(row.checkIn, row.checkOut))) {
      setError("如需修改签到时间，请同时填写签到和签退时间。");
    } else if (task?.positionsEnabled && rows.some((row) => !positions.some((position) => String(position.id) === row.positionId))) {
      setError("请为每位学生选择岗位。");
    } else if (conflicts.length) {
      setConflictsOpen(true);
    } else {
      save();
    }
  }

  return (
    <form className="school-form school-entry-form" onSubmit={submit}>
      <h2>直接录入工时</h2>
      <label>
        选择活动
        <VolunteerSelect
          required
          value={taskId}
          onValueChange={(selectedValue) => {
            setTaskId(selectedValue);
            setBulkPositionId("");
            setRows([]);
            setNames("");
            setFailures([]);
            const selected = dashboard?.tasks.find((item) => String(item.id) === selectedValue);
            if (selected) {
              const times = participationDefaults(
                selected.startsAt,
                selected.estimatedMinutes,
                selected.allowRepeat && !selected.positionsEnabled,
              );
              setBulkCheckIn(times.checkIn);
              setBulkHours(times.hours);
              setBulkCheckOut(times.checkOut);
            }
          }}
        >
          <option value="">请选择活动</option>
          {!delegated && <option value="new">新建活动</option>}
          {dashboard?.tasks
            .filter((item) => !delegated || item.reviewerStudentId !== 0 || item.id === fixedTaskId)
            .map((item) => (
              <option key={item.id} value={item.id}>
                {item.title}
              </option>
            ))}
        </VolunteerSelect>
      </label>
      {!delegated && fixedTaskId === undefined && task && (
        <a className="school-text-link" href={`/activities/${task.id}?add=invite`}>
          其他人员 · 邀请填写
        </a>
      )}
      {taskId === "new" && (
        <>
          <label>
            活动名称
            <input required maxLength={80} value={title} onChange={(event) => setTitle(event.target.value)} />
          </label>
          <label>
            活动说明
            <textarea required maxLength={3000} value={description} onChange={(event) => setDescription(event.target.value)} />
          </label>
          <label>
            活动开始时间（北京时间）
            <VolunteerDateInput
              required
              type="datetime-local"
              step={300}
              value={startsAt}
              onValueChange={(nextValue) => {
                setStartsAt(nextValue);
                setBulkCheckIn(nextValue);
                setBulkHours(estimate);
                setBulkCheckOut(volunteerCheckout(nextValue, estimate));
              }}
            />
          </label>
          <label>
            预计工时（小时）
            <input
              required
              type="number"
              min={1 / 60}
              max="24"
              step="any"
              value={estimate}
              onChange={(event) => {
                setEstimate(event.target.value);
                setBulkHours(event.target.value);
                setBulkCheckOut(volunteerCheckout(bulkCheckIn, event.target.value));
              }}
            />
          </label>
        </>
      )}
      {taskId && (
        <>
          <fieldset className="school-form school-entry-bulk">
            <legend>统一填写已选学生</legend>
            <div className="school-review-time-grid">
              <label>
                批准工时（小时）
                <input
                  type="number"
                  min={1 / 60}
                  max="24"
                  step="any"
                  value={bulkHours}
                  onChange={(event) => {
                    setBulkHours(event.target.value);
                    setBulkCheckOut(volunteerCheckout(bulkCheckIn, event.target.value));
                  }}
                />
              </label>
              <label>
                签到时间
                <VolunteerDateInput
                  type="datetime-local"
                  step={volunteerTimeStep(bulkCheckIn)}
                  value={bulkCheckIn}
                  onValueChange={(nextValue) => {
                    setBulkCheckIn(nextValue);
                    setBulkCheckOut(volunteerCheckout(nextValue, bulkHours));
                  }}
                />
              </label>
              <label>
                签退时间
                <VolunteerDateInput
                  type="datetime-local"
                  step={volunteerTimeStep(bulkCheckOut)}
                  value={bulkCheckOut}
                  onValueChange={(nextValue) => {
                    setBulkCheckOut(nextValue);
                    const amount = volunteerDuration(bulkCheckIn, nextValue);
                    if (amount) setBulkHours(amount);
                  }}
                />
              </label>
            </div>
            {positions.length > 0 && (
              <label>
                岗位
                <VolunteerSelect
                  value={bulkPositionId}
                  onValueChange={(selectedValue) => {
                    setBulkPositionId(selectedValue);
                    const position = positions.find((item) => String(item.id) === selectedValue);
                    if (position) {
                      const times = participationDefaults(position.startsAt, position.minutes);
                      setBulkCheckIn(times.checkIn);
                      setBulkHours(times.hours);
                      setBulkCheckOut(times.checkOut);
                    }
                  }}
                >
                  <option value="">请选择岗位</option>
                  {positions.map((position) => (
                    <option key={position.id} value={position.id}>
                      {position.name}
                    </option>
                  ))}
                </VolunteerSelect>
              </label>
            )}
            <div className="school-entry-bulk-actions">
              <SchoolButton
                type="button"
                variant="neutral"
                disabled={!rows.length}
                onClick={() => {
                  setRows((current) =>
                    current.map((row) => ({
                      ...row,
                      positionId: bulkPositionId || row.positionId,
                      hours: bulkHours || row.hours,
                      checkIn: bulkCheckIn || row.checkIn,
                      checkOut: volunteerCheckout(bulkCheckIn || row.checkIn, bulkHours || row.hours),
                    })),
                  );
                }}
              >
                应用到已选学生
              </SchoolButton>
            </div>
          </fieldset>
          <label>
            粘贴学生姓名（每行一个）
            <textarea
              rows={2}
              disabled={!candidates}
              value={names}
              onChange={(event) => {
                const value = event.target.value;
                setNames(value);
                const failed: string[] = [];
                const selected: Row[] = [];
                for (const name of new Set(
                  value
                    .split(/\r?\n/)
                    .map((line) => line.trim())
                    .filter(Boolean),
                )) {
                  const matches = candidates?.students.filter((student) => student.name === name);
                  if (!matches || matches.length !== 1) {
                    failed.push(`${name}：${matches?.length ? "存在重名" : "未找到学生"}`);
                    continue;
                  }
                  const hours = bulkHours || String(task ? task.estimatedMinutes / 60 : Number(estimate));
                  const checkIn =
                    task?.allowRepeat && !task.positionsEnabled
                      ? bulkCheckIn
                      : bulkCheckIn || (task ? localVolunteerTime(task.startsAt) : startsAt);
                  selected.push({
                    id: matches[0].studentId,
                    positionId: selectedBulkPosition ? String(selectedBulkPosition.id) : "",
                    hours,
                    checkIn,
                    checkOut: volunteerCheckout(checkIn, hours),
                    choice: "",
                  });
                }
                setRows(selected);
                setFailures(failed);
              }}
              placeholder="每行一个学生姓名"
            />
          </label>
          <div className="school-form" role="group" aria-label="选择学生">
            {candidates?.students
              .filter((student) => rows.some((row) => row.id === student.studentId))
              .map((student) => {
                const row = rows.find((entry) => entry.id === student.studentId);
                const current = existing(student.studentId);
                return (
                  <div key={student.studentId} className="school-card" data-glass-host>
                    <SchoolGlass />
                    <label className="school-choice">
                      <VolunteerCheckbox
                        checked={Boolean(row)}
                        disabled={current?.status === "approved"}
                        onChange={(event) => {
                          const times = selectedBulkPosition
                            ? participationDefaults(selectedBulkPosition.startsAt, selectedBulkPosition.minutes)
                            : undefined;
                          setRows((currentRows) =>
                            event.target.checked
                              ? [
                                  ...currentRows,
                                  {
                                    id: student.studentId,
                                    positionId: selectedBulkPosition ? String(selectedBulkPosition.id) : "",
                                    hours: times?.hours ?? String(task ? task.estimatedMinutes / 60 : Number(estimate)),
                                    checkIn: times?.checkIn ?? "",
                                    checkOut: times?.checkOut ?? "",
                                    choice: "",
                                  },
                                ]
                              : currentRows.filter((entry) => entry.id !== student.studentId),
                          );
                        }}
                      />{" "}
                      {student.name} · {student.username} {current?.status === "approved" ? "（已有获批记录）" : ""}
                    </label>
                    {row && (
                      <>
                        {positions.length > 0 && (
                          <label className="school-direct-position">
                            岗位
                            <VolunteerSelect
                              required
                              value={row.positionId}
                              onValueChange={(selectedValue) => {
                                const position = positions.find((item) => String(item.id) === selectedValue);
                                if (!position) {
                                  update(row.id, { positionId: "" });
                                  return;
                                }
                                const times = participationDefaults(position.startsAt, position.minutes);
                                update(row.id, { positionId: selectedValue, ...times });
                              }}
                            >
                              <option value="">请选择岗位</option>
                              {positions.map((position) => (
                                <option key={position.id} value={position.id}>
                                  {position.name}
                                </option>
                              ))}
                            </VolunteerSelect>
                          </label>
                        )}
                        <div className="school-review-time-grid">
                          <label>
                            批准工时
                            <input
                              required
                              type="number"
                              min={1 / 60}
                              max="24"
                              step="any"
                              value={row.hours}
                              onChange={(event) => update(row.id, { hours: event.target.value })}
                            />
                          </label>
                          <label>
                            签到时间
                            <VolunteerDateInput
                              type="datetime-local"
                              step={volunteerTimeStep(row.checkIn)}
                              value={row.checkIn}
                              onValueChange={(nextValue) => update(row.id, { checkIn: nextValue })}
                            />
                          </label>
                          <label>
                            签退时间
                            <VolunteerDateInput
                              type="datetime-local"
                              step={volunteerTimeStep(row.checkOut)}
                              value={row.checkOut}
                              onValueChange={(nextValue) => update(row.id, { checkOut: nextValue })}
                            />
                          </label>
                        </div>
                      </>
                    )}
                  </div>
                );
              })}
          </div>
        </>
      )}
      {error && (
        <p role="alert" className="school-field-error">
          {error}
        </p>
      )}
      <div className="school-entry-actions">
        <SchoolButton type="submit" variant="primary">
          录入工时
        </SchoolButton>
      </div>
      <Dialog.Root open={reportOpen} onOpenChange={setReportOpen}>
        <Dialog.Popup className="school-location-dialog">
          <Dialog.Title>以下学生信息导入失败</Dialog.Title>
          <Dialog.Description>请核对失败名单后重新录入，成功记录无需重复导入。</Dialog.Description>
          <textarea aria-label="导入失败名单" readOnly rows={8} value={failures.join("\n")} />
          <Dialog.Footer>
            <VolunteerCopyButton label="复制失败名单" text={failures.map((line) => line.split("：")[0]).join("\n")} />
            <SchoolButton type="button" variant="primary" onClick={() => setReportOpen(false)}>
              关闭
            </SchoolButton>
          </Dialog.Footer>
        </Dialog.Popup>
      </Dialog.Root>
      {conflictsOpen && (
        <Dialog.Root open onOpenChange={setConflictsOpen}>
          <Dialog.Popup className="school-location-dialog">
            <Dialog.Title>处理已有记录</Dialog.Title>
            <Dialog.Description>
              请选择保留原记录，或使用本次填写更新。已批准记录会调整原工时，保留签名与历史，不重复新增。
            </Dialog.Description>
            {conflicts.map((row) => {
              const record = existing(row.id);
              const locked = record?.exportState === "archived" && !record.canRevokeReview && dashboard?.role !== "admin";
              return (
                <fieldset key={row.id}>
                  <legend>
                    {record?.studentName} · 当前状态：{record && (conflictStatuses[record.status] ?? record.status)}
                  </legend>
                  {record?.exportState === "archived" && (
                    <p className="school-muted">{locked ? "该记录已归档，仅管理员可修改。" : "该记录已归档，调整后请核对原归档材料。"}</p>
                  )}
                  <label className="school-choice">
                    <input
                      type="radio"
                      name={`conflict-${row.id}`}
                      checked={row.choice === "skip"}
                      onChange={() => update(row.id, { choice: "skip" })}
                    />
                    保留原记录
                  </label>
                  {!locked && (
                    <label className="school-choice">
                      <input
                        type="radio"
                        name={`conflict-${row.id}`}
                        checked={row.choice === "replace"}
                        onChange={() => update(row.id, { choice: "replace" })}
                      />
                      {record?.status === "approved" ? "按本次填写调整原记录" : "使用本次录入并批准"}
                    </label>
                  )}
                </fieldset>
              );
            })}
            {error && (
              <p role="alert" className="school-field-error">
                {error}
              </p>
            )}
            <Dialog.Footer>
              <SchoolButton type="button" variant="ghost" onClick={() => setConflictsOpen(false)}>
                返回
              </SchoolButton>
              <SchoolButton type="button" variant="primary" disabled={conflicts.some((row) => !row.choice)} onClick={save}>
                确认录入
              </SchoolButton>
            </Dialog.Footer>
          </Dialog.Popup>
        </Dialog.Root>
      )}
    </form>
  );
}
