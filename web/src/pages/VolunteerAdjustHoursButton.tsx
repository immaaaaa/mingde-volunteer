import { Button, Dialog } from "@usememos/ui";
import { type FormEvent, useState } from "react";
import { getErrorMessage } from "@/lib/error";
import { schoolFetch, type VolunteerAction } from "@/lib/volunteer-http";
import type { VolunteerHourRecord } from "@/types/proto/api/volunteer_service_pb";

export default function VolunteerAdjustHoursButton({ record, run }: { record: VolunteerHourRecord; run: VolunteerAction }) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const values = new FormData(event.currentTarget);
    const minutes = Math.round(Number(values.get("hours")) * 60);
    const reason = String(values.get("reason"));
    setError("");
    void run(async () => {
      try {
        await schoolFetch(`enrollments/${record.enrollmentId}/hours`, {
          method: "PUT",
          body: JSON.stringify({ minutes, reason, revision: record.reviewRevision, align: values.get("align") === "on" }),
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
      <Button type="button" size="sm" variant="ghost" onClick={() => setOpen(true)}>
        调整工时
      </Button>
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
                <input name="hours" type="number" min="0.1" max="24" step="0.1" defaultValue={record.approvedHourTenths / 10} required />
              </label>
              <label>
                调整原因（选填）
                <textarea name="reason" maxLength={2000} />
              </label>
              <label>
                <input type="checkbox" name="align" defaultChecked />
                对齐签到时间，按批准工时自动计算并保存签退时间
              </label>
              {record.exportState === "pending" && <p>修改后，待归档批次将作废，需要重新导出。</p>}
              {record.exportState === "archived" && <p>修改后，请核对外部系统中的已归档记录。</p>}
              {error && (
                <p className="school-field-error" role="alert">
                  {error}
                </p>
              )}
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
