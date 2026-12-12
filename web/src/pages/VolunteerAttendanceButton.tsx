import { Dialog } from "@usememos/ui";
import { type FormEvent, useState } from "react";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { getErrorMessage } from "@/lib/error";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import { volunteerCheckout, volunteerDuration, volunteerTimeStep } from "@/lib/volunteer-time";
import type { VolunteerHourRecord } from "@/types/proto/api/volunteer_service_pb";

function beijingTime(value: string) {
  return new Date(Date.parse(value) + 8 * 3600000).toISOString().slice(0, 16);
}

export default function VolunteerAttendanceButton({ record, run }: { record: VolunteerHourRecord; run: VolunteerAction }) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const [checkIn, setCheckIn] = useState(beijingTime(record.checkIn));
  const [checkOut, setCheckOut] = useState(beijingTime(record.checkOut));
  const [hours, setHours] = useState(volunteerDuration(beijingTime(record.checkIn), beijingTime(record.checkOut)));

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!volunteerDuration(checkIn, checkOut)) {
      setError("签退须晚于签到且时长不超过 24 小时。");
      return;
    }
    const values = new FormData(event.currentTarget);
    const checkInAt = new Date(`${values.get("checkIn")}+08:00`).toISOString();
    const checkOutAt = new Date(`${values.get("checkOut")}+08:00`).toISOString();
    setError("");
    void run(async () => {
      try {
        await schoolFetch(`enrollments/${record.enrollmentId}/attendance`, {
          method: "PUT",
          body: JSON.stringify({ checkIn: checkInAt, checkOut: checkOutAt }),
        });
      } catch (cause) {
        setError(getErrorMessage(cause));
        throw cause;
      }
      setOpen(false);
    }, "签到时间已保存。");
  }
  return (
    <>
      <SchoolGlassButton type="button" size="sm" variant="ghost" onClick={() => setOpen(true)}>
        签到时间
      </SchoolGlassButton>
      {open && (
        <Dialog.Root open onOpenChange={(value) => setOpen(value)}>
          <Dialog.Popup className="school-location-dialog">
            <Dialog.Title>修改签到时间</Dialog.Title>
            <Dialog.Description>
              {record.studentName} · {record.taskTitle}
            </Dialog.Description>
            <form className="school-form" onSubmit={submit}>
              <label>
                签到时间（北京时间）
                <input
                  name="checkIn"
                  type="datetime-local"
                  step={volunteerTimeStep(checkIn)}
                  value={checkIn}
                  onChange={(event) => {
                    setCheckIn(event.target.value);
                    setCheckOut(volunteerCheckout(event.target.value, hours));
                  }}
                  required
                />
              </label>
              <label>
                工时（小时）
                <input
                  type="number"
                  min={1 / 60}
                  max={24}
                  step="any"
                  required
                  value={hours}
                  onChange={(event) => {
                    setHours(event.target.value);
                    setCheckOut(volunteerCheckout(checkIn, event.target.value));
                  }}
                />
              </label>
              {error && (
                <p className="school-field-error" role="alert">
                  {error}
                </p>
              )}
              <label>
                签退时间（北京时间）
                <input
                  name="checkOut"
                  type="datetime-local"
                  step={volunteerTimeStep(checkOut)}
                  value={checkOut}
                  onChange={(event) => {
                    setCheckOut(event.target.value);
                    const value = volunteerDuration(checkIn, event.target.value);
                    if (value) setHours(value);
                  }}
                  required
                />
              </label>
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
