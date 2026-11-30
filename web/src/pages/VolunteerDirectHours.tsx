import { Button, Dialog } from "@usememos/ui";
import { type FormEvent, useState } from "react";
import { useVolunteerDashboard, useVolunteerHoursRecords, useVolunteerReviewerCandidates } from "@/hooks/useVolunteerDashboard";
import { getErrorMessage } from "@/lib/error";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";

type Row = { id: number; hours: string; checkIn: string; checkOut: string; choice: "" | "skip" | "replace" };

export default function VolunteerDirectHours({ run }: { run: VolunteerAction }) {
  const { data: dashboard } = useVolunteerDashboard();
  const { data: candidates } = useVolunteerReviewerCandidates(true);
  const { data: records } = useVolunteerHoursRecords();
  const [taskId, setTaskId] = useState("");
  const [rows, setRows] = useState<Row[]>([]);
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [startsAt, setStartsAt] = useState("");
  const [estimate, setEstimate] = useState("1");
  const [search, setSearch] = useState("");
  const [bulkHours, setBulkHours] = useState("");
  const [bulkCheckIn, setBulkCheckIn] = useState("");
  const [bulkCheckOut, setBulkCheckOut] = useState("");
  const [conflictsOpen, setConflictsOpen] = useState(false);
  const [error, setError] = useState("");
  const task = dashboard?.tasks.find((entry) => String(entry.id) === taskId);
  const existing = (id: number) => records?.records.find((record) => record.taskId === Number(taskId) && record.studentId === id);
  const conflicts = rows.filter((row) => existing(row.id));

  function update(id: number, changes: Partial<Row>) {
    setRows((current) => current.map((row) => (row.id === id ? { ...row, ...changes } : row)));
  }

  function save() {
    if (conflicts.some((row) => !row.choice)) return;
    const entries = rows.map((row) => ({
      studentId: row.id,
      minutes: Math.round(Number(row.hours) * 60),
      revision: existing(row.id)?.reviewRevision ?? 0,
      expectedStatus: existing(row.id)?.status === "upcoming" ? "claimed" : (existing(row.id)?.status ?? ""),
      choice: row.choice,
      checkIn: row.checkIn ? new Date(`${row.checkIn}+08:00`).toISOString() : "",
      checkOut: row.checkOut ? new Date(`${row.checkOut}+08:00`).toISOString() : "",
    }));
    void run(async () => {
      try {
        await schoolFetch("direct-hours", {
          method: "POST",
          body: JSON.stringify({
            taskId: taskId === "new" ? 0 : Number(taskId),
            title,
            description,
            startsAt: taskId === "new" ? new Date(`${startsAt}+08:00`).toISOString() : "",
            estimatedMinutes: Math.round(Number(estimate) * 60),
            entries,
          }),
        });
      } catch (cause) {
        setError(getErrorMessage(cause));
        throw cause;
      }
      setRows([]);
      setConflictsOpen(false);
      setTaskId("");
      setTitle("");
      setDescription("");
      setStartsAt("");
    }, "工时已录入，请提醒学生登录补签。");
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    if (!rows.length || !records || !dashboard || !candidates) {
      setError("请选择至少一名学生并等待数据加载完成。");
    } else if (rows.some((row) => Boolean(row.checkIn) !== Boolean(row.checkOut))) {
      setError("如需修改签到时间，请同时填写签到和签退时间。");
    } else if (conflicts.length) {
      setConflictsOpen(true);
    } else {
      save();
    }
  }

  return (
    <form className="school-card school-form" onSubmit={submit}>
      <h2>直接录入工时</h2>
      <label>
        选择活动
        <select
          required
          value={taskId}
          onChange={(event) => {
            setTaskId(event.target.value);
            setRows([]);
          }}
        >
          <option value="">请选择活动</option>
          <option value="new">新建活动</option>
          {dashboard?.tasks.map((item) => (
            <option key={item.id} value={item.id}>
              {item.title}
            </option>
          ))}
        </select>
      </label>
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
            <input required type="datetime-local" step={300} value={startsAt} onChange={(event) => setStartsAt(event.target.value)} />
          </label>
          <label>
            预计工时（小时）
            <input
              required
              type="number"
              min="0.1"
              max="24"
              step="0.1"
              value={estimate}
              onChange={(event) => setEstimate(event.target.value)}
            />
          </label>
        </>
      )}
      {taskId && (
        <>
          <fieldset className="school-form">
            <legend>统一填写已选学生</legend>
            <label>
              批准工时（小时）
              <input type="number" min="0.1" max="24" step="0.1" value={bulkHours} onChange={(event) => setBulkHours(event.target.value)} />
            </label>
            <label>
              签到时间
              <input type="datetime-local" step={300} value={bulkCheckIn} onChange={(event) => setBulkCheckIn(event.target.value)} />
            </label>
            <label>
              签退时间
              <input type="datetime-local" step={300} value={bulkCheckOut} onChange={(event) => setBulkCheckOut(event.target.value)} />
            </label>
            <Button
              type="button"
              variant="neutral"
              disabled={!rows.length}
              onClick={() => {
                setRows((current) =>
                  current.map((row) => ({
                    ...row,
                    hours: bulkHours || row.hours,
                    checkIn: bulkCheckIn || row.checkIn,
                    checkOut: bulkCheckOut || row.checkOut,
                  })),
                );
              }}
            >
              应用到已选学生
            </Button>
          </fieldset>
          <label>
            搜索学生
            <input type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder="姓名或学号" />
          </label>
          <div className="school-form" role="group" aria-label="选择学生">
            {candidates?.students
              .filter((student) => `${student.name} ${student.username}`.toLowerCase().includes(search.toLowerCase()))
              .map((student) => {
                const row = rows.find((entry) => entry.id === student.studentId);
                const current = existing(student.studentId);
                return (
                  <div key={student.studentId} className="school-card">
                    <label className="school-choice">
                      <input
                        type="checkbox"
                        checked={Boolean(row)}
                        disabled={current?.status === "approved"}
                        onChange={(event) => {
                          setRows((currentRows) =>
                            event.target.checked
                              ? [
                                  ...currentRows,
                                  {
                                    id: student.studentId,
                                    hours: String(task ? task.estimatedMinutes / 60 : Number(estimate)),
                                    checkIn: "",
                                    checkOut: "",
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
                      <div className="school-form">
                        <label>
                          批准工时
                          <input
                            required
                            type="number"
                            min="0.1"
                            max="24"
                            step="0.1"
                            value={row.hours}
                            onChange={(event) => update(row.id, { hours: event.target.value })}
                          />
                        </label>
                        <label>
                          签到时间（可选）
                          <input
                            type="datetime-local"
                            step={300}
                            value={row.checkIn}
                            onChange={(event) => update(row.id, { checkIn: event.target.value })}
                          />
                        </label>
                        <label>
                          签退时间（可选）
                          <input
                            type="datetime-local"
                            step={300}
                            value={row.checkOut}
                            onChange={(event) => update(row.id, { checkOut: event.target.value })}
                          />
                        </label>
                      </div>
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
      <Button type="submit" variant="primary">
        录入工时
      </Button>
      {conflictsOpen && (
        <Dialog.Root open onOpenChange={setConflictsOpen}>
          <Dialog.Popup className="school-location-dialog">
            <Dialog.Title>处理已有记录</Dialog.Title>
            <Dialog.Description>请为每名已有待处理记录的学生选择处理方式。</Dialog.Description>
            {conflicts.map((row) => {
              const record = existing(row.id);
              return (
                <fieldset key={row.id}>
                  <legend>
                    {record?.studentName} · 当前状态：{record?.status}
                  </legend>
                  <label className="school-choice">
                    <input
                      type="radio"
                      name={`conflict-${row.id}`}
                      checked={row.choice === "skip"}
                      onChange={() => update(row.id, { choice: "skip" })}
                    />
                    保留原记录
                  </label>
                  <label className="school-choice">
                    <input
                      type="radio"
                      name={`conflict-${row.id}`}
                      checked={row.choice === "replace"}
                      onChange={() => update(row.id, { choice: "replace" })}
                    />
                    使用本次录入并批准
                  </label>
                </fieldset>
              );
            })}
            {error && (
              <p role="alert" className="school-field-error">
                {error}
              </p>
            )}
            <Dialog.Footer>
              <Button type="button" variant="ghost" onClick={() => setConflictsOpen(false)}>
                返回
              </Button>
              <Button type="button" variant="primary" disabled={conflicts.some((row) => !row.choice)} onClick={save}>
                确认录入
              </Button>
            </Dialog.Footer>
          </Dialog.Popup>
        </Dialog.Root>
      )}
    </form>
  );
}
