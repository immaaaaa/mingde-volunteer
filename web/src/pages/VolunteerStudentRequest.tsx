import { useState } from "react";
import { SchoolButton } from "@/components/SchoolButton";
import { SchoolGlass } from "@/components/SchoolGlass";
import VolunteerDateInput from "@/components/VolunteerDateInput";
import VolunteerSelect from "@/components/VolunteerSelect";
import { useVolunteerDashboard } from "@/hooks/useVolunteerDashboard";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import { localVolunteerTime, volunteerCheckout, volunteerDuration, volunteerTimeStep } from "@/lib/volunteer-time";
import { participationDefaults } from "./VolunteerParticipationTimes";

export default function VolunteerStudentRequest({ run }: { run: VolunteerAction }) {
  const { data } = useVolunteerDashboard();
  const [taskId, setTaskId] = useState("");
  const [positionId, setPositionId] = useState("");
  const [start, setStart] = useState("");
  const [end, setEnd] = useState("");
  const [hours, setHours] = useState("1");
  const [error, setError] = useState("");
  const task = data?.tasks.find((item) => String(item.id) === taskId);
  const positions = task?.positionsEnabled ? task.positions : [];
  return (
    <form
      className="school-card school-form"
      onSubmit={(event) => {
        event.preventDefault();
        if (!volunteerDuration(start, end)) {
          setError("结束时间须晚于开始时间，且总时长不超过 24 小时。");
          return;
        }
        if (task?.positionsEnabled && !positions.some((position) => String(position.id) === positionId)) {
          setError("请选择岗位。");
          return;
        }
        setError("");
        void run(async () => {
          await schoolFetch("request-hours", {
            method: "POST",
            body: JSON.stringify({
              taskId: Number(taskId),
              entries: [
                {
                  ...(positionId ? { positionId: Number(positionId) } : {}),
                  minutes: Math.round(Number(hours) * 60),
                  checkIn: new Date(`${start}+08:00`).toISOString(),
                  checkOut: new Date(`${end}+08:00`).toISOString(),
                },
              ],
            }),
          });
          setTaskId("");
          setPositionId("");
          setStart("");
          setEnd("");
        }, "申请已提交，等待活动发布老师审批。");
      }}
      data-glass-host
    >
      <SchoolGlass />
      <h2>申请录入工时</h2>
      <p>审核通过后计入工时，尚未签名的记录可在批准后补签。</p>
      <label>
        活动
        <VolunteerSelect
          required
          value={taskId}
          onValueChange={(selectedValue) => {
            const value = selectedValue;
            setTaskId(value);
            setPositionId("");
            const task = data?.tasks.find((item) => String(item.id) === value);
            if (task) {
              const time = task.allowRepeat && !task.positionsEnabled ? "" : localVolunteerTime(task.startsAt);
              const amount = String(task.estimatedMinutes / 60);
              setStart(time);
              setHours(amount);
              setEnd(volunteerCheckout(time, amount));
            }
          }}
        >
          <option value="">请选择活动</option>
          {data?.tasks.map((task) => {
            const record = data.enrollments.find((item) => item.taskId === task.id);
            const blocked = !task.allowRepeat && (record?.status === "approved" || record?.status === "submitted");
            return (
              <option key={task.id} value={task.id} disabled={blocked}>
                {task.title}
                {blocked ? "（已有获批或待审记录）" : ""}
              </option>
            );
          })}
        </VolunteerSelect>
      </label>
      {positions.length > 0 && (
        <label>
          岗位
          <VolunteerSelect
            required
            value={positionId}
            onValueChange={(selectedValue) => {
              setPositionId(selectedValue);
              const position = positions.find((item) => String(item.id) === selectedValue);
              if (position) {
                const times = participationDefaults(position.startsAt, position.minutes);
                setStart(times.checkIn);
                setHours(times.hours);
                setEnd(times.checkOut);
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
      <div className="school-review-time-grid">
        <label>
          开始时间
          <VolunteerDateInput
            required
            type="datetime-local"
            step={volunteerTimeStep(start)}
            value={start}
            onValueChange={(nextValue) => {
              setStart(nextValue);
              setEnd(volunteerCheckout(nextValue, hours));
            }}
          />
        </label>
        <label>
          结束时间
          <VolunteerDateInput
            required
            type="datetime-local"
            step={volunteerTimeStep(end)}
            value={end}
            onValueChange={(nextValue) => {
              setEnd(nextValue);
              const value = volunteerDuration(start, nextValue);
              if (value) setHours(value);
            }}
          />
        </label>
        <label>
          录入时长（小时）
          <input
            required
            type="number"
            min={1 / 60}
            max={24}
            step="any"
            value={hours}
            onChange={(event) => {
              setHours(event.target.value);
              setEnd(volunteerCheckout(start, event.target.value));
            }}
          />
        </label>
      </div>
      {error && (
        <p className="school-field-error" role="alert">
          {error}
        </p>
      )}
      <SchoolButton type="submit" variant="primary">
        提交申请
      </SchoolButton>
    </form>
  );
}
