import { Dialog } from "@usememos/ui";
import { type FormEvent, useState } from "react";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import VolunteerDateInput from "@/components/VolunteerDateInput";
import { getErrorMessage } from "@/lib/error";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import { localVolunteerTime, volunteerCheckout, volunteerDuration, volunteerTimeStep } from "@/lib/volunteer-time";
import type { VolunteerHourRecord } from "@/types/proto/api/volunteer_service_pb";

export default function VolunteerAdjustHoursButton({ record, run }: { record: VolunteerHourRecord; run: VolunteerAction }) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const [checkIn, setCheckIn] = useState(localVolunteerTime(record.checkIn));
  const [checkOut, setCheckOut] = useState(localVolunteerTime(record.checkOut));
  const [hours, setHours] = useState(volunteerDuration(localVolunteerTime(record.checkIn), localVolunteerTime(record.checkOut)));

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!volunteerDuration(checkIn, checkOut)) {
      setError("签退须晚于签到且时长不超过 24 小时。");
      return;
    }
    const values = new FormData(event.currentTarget);
    const minutes = Math.round(Number(values.get("hours")) * 60);
    const reason = String(values.get("reason"));
    setError("");
    void run(async () => {
      try {
        await schoolFetch(`enrollments/${record.enrollmentId}/hours`, {
          method: "PUT",
          body: JSON.stringify({
            minutes,
            reason,
            revision: record.reviewRevision,
            align: true,
            checkIn: new Date(`${checkIn}+08:00`).toISOString(),
            checkOut: new Date(`${checkOut}+08:00`).toISOString(),
          }),
        });
      } catch (cause) {
        setError(getErrorMessage(cause));
        throw cause;
      }
      setOpen(false);
    }, "工时已调整。");
  }
  return (
    <>
      <SchoolGlassButton type="button" size="sm" variant="ghost" onClick={() => setOpen(true)}>
        调整工时
      </SchoolGlassButton>
      {open && (
        <Dialog.Root open onOpenChange={setOpen}>
          <Dialog.Popup className="school-location-dialog">
            <Dialog.Title>调整已批准工时</Dialog.Title>
            <Dialog.Description>
              {record.studentName} · {record.taskTitle}
            </Dialog.Description>
            <form className="school-form" onSubmit={submit}>
              <label>
                批准工时（小时）
                <input
                  name="hours"
                  type="number"
                  min={1 / 60}
                  max="24"
                  step="any"
                  value={hours}
                  onChange={(event) => {
                    setHours(event.target.value);
                    setCheckOut(volunteerCheckout(checkIn, event.target.value));
                  }}
                  required
                />
              </label>
              <label>
                调整原因（选填）
                <textarea name="reason" maxLength={2000} />
              </label>
              <label>
                签到时间
                <VolunteerDateInput
                  type="datetime-local"
                  step={volunteerTimeStep(checkIn)}
                  required
                  value={checkIn}
                  onValueChange={(nextValue) => {
                    setCheckIn(nextValue);
                    setCheckOut(volunteerCheckout(nextValue, hours));
                  }}
                />
              </label>
              <label>
                签退时间
                <VolunteerDateInput
                  type="datetime-local"
                  step={volunteerTimeStep(checkOut)}
                  required
                  value={checkOut}
                  onValueChange={(nextValue) => {
                    setCheckOut(nextValue);
                    const value = volunteerDuration(checkIn, nextValue);
                    if (value) setHours(value);
                  }}
                />
              </label>
              {record.exportState === "pending" && <p>修改后，待归档批次将作废，需要重新导出。</p>}
              {record.exportState === "archived" && <p>修改后，请核对外部系统中的已归档记录。</p>}
              {error && (
                <p className="school-field-error" role="alert">
                  {error}
                </p>
              )}
              <Dialog.Footer data-school-cancel="">
                <SchoolGlassButton type="button" variant="ghost" onClick={() => setOpen(false)}>
                  取消
                </SchoolGlassButton>
                <SchoolGlassButton type="submit" variant="primary">
                  保存
                </SchoolGlassButton>
              </Dialog.Footer>
            </form>
          </Dialog.Popup>
        </Dialog.Root>
      )}
    </>
  );
}
