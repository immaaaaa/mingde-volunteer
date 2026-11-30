import { Button, Dialog } from "@usememos/ui";
import { type FormEvent, useState } from "react";
import { getErrorMessage } from "@/lib/error";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHourRecord } from "@/types/proto/api/volunteer_service_pb";

function beijingTime(value: string) {
  return new Date(Date.parse(value) + 8 * 3600000).toISOString().slice(0, 16);
}

export default function VolunteerAttendanceButton({ record, run }: { record: VolunteerHourRecord; run: VolunteerAction }) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const values = new FormData(event.currentTarget);
    const checkIn = new Date(`${values.get("checkIn")}+08:00`).toISOString();
    const checkOut = new Date(`${values.get("checkOut")}+08:00`).toISOString();
    setError("");
    void run(async () => {
      try {
        await schoolFetch(`enrollments/${record.enrollmentId}/attendance`, {
          method: "PUT",
          body: JSON.stringify({ checkIn, checkOut }),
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
      <Button type="button" size="sm" variant="ghost" onClick={() => setOpen(true)}>
        签到时间
      </Button>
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
                <input name="checkIn" type="datetime-local" step={300} defaultValue={beijingTime(record.checkIn)} required />
              </label>
              {error && (
                <p className="school-field-error" role="alert">
                  {error}
                </p>
              )}
              <label>
                签退时间（北京时间）
                <input name="checkOut" type="datetime-local" step={300} defaultValue={beijingTime(record.checkOut)} required />
              </label>
              <Dialog.Footer>
                <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
                  取消
                </Button>
                <Button type="submit" variant="primary">
                  保存
                </Button>
              </Dialog.Footer>
            </form>
          </Dialog.Popup>
        </Dialog.Root>
      )}
    </>
  );
}
