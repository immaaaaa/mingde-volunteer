import { Button, Dialog } from "@usememos/ui";
import { useState } from "react";
import { volunteerServiceClient } from "@/connect";
import type { VolunteerAction } from "@/lib/volunteer-http";
import { localVolunteerTime, volunteerCheckout, volunteerDuration, volunteerTimeStep } from "@/lib/volunteer-time";
import type { VolunteerTask } from "@/types/proto/api/volunteer_service_pb";
import VolunteerSignatureDialog from "./VolunteerSignatureDialog";

export default function VolunteerParticipationDialog({
  task,
  run,
  onClose,
}: {
  task: VolunteerTask;
  run: VolunteerAction;
  onClose: () => void;
}) {
  const [start, setStart] = useState(localVolunteerTime(task.startsAt));
  const [hours, setHours] = useState(String(task.estimatedMinutes / 60));
  const [end, setEnd] = useState(volunteerCheckout(start, hours));
  const [signing, setSigning] = useState(false);
  const [error, setError] = useState("");
  if (signing)
    return (
      <VolunteerSignatureDialog
        onClose={() => setSigning(false)}
        onConfirm={(signaturePng) =>
          void run(async () => {
            await volunteerServiceClient.claimTask({
              taskId: task.id,
              signaturePng,
              checkIn: new Date(`${start}+08:00`).toISOString(),
              checkOut: new Date(`${end}+08:00`).toISOString(),
            });
            onClose();
          }, "本次参与已登记，完成后请提交审批。")
        }
      />
    );
  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <Dialog.Popup className="school-location-dialog school-participation-dialog">
        <Dialog.Title>登记本次参与</Dialog.Title>
        <Dialog.Description>
          {task.title} · {task.participationStart} 至 {task.participationEnd}，每次参与单独签名、审批。
        </Dialog.Description>
        <form
          className="school-form"
          onSubmit={(event) => {
            event.preventDefault();
            if (!volunteerDuration(start, end)) {
              setError("签退须晚于签到，总时长不超过 24 小时。");
              return;
            }
            if (start.slice(0, 10) < task.participationStart || start.slice(0, 10) > task.participationEnd) {
              setError("请选择可参与日期范围内的时间。");
              return;
            }
            setError("");
            setSigning(true);
          }}
        >
          <div className="school-review-time-grid">
            <label>
              签到时间
              <input
                required
                type="datetime-local"
                min={`${task.participationStart}T00:00`}
                max={`${task.participationEnd}T23:59`}
                step={volunteerTimeStep(start)}
                value={start}
                onChange={(event) => {
                  setStart(event.target.value);
                  setEnd(volunteerCheckout(event.target.value, hours));
                }}
              />
            </label>
            <label>
              工时（小时）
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
            <label>
              签退时间
              <input
                required
                type="datetime-local"
                step={volunteerTimeStep(end)}
                value={end}
                onChange={(event) => {
                  setEnd(event.target.value);
                  const value = volunteerDuration(start, event.target.value);
                  if (value) setHours(value);
                }}
              />
            </label>
          </div>
          {error && (
            <p className="school-field-error" role="alert">
              {error}
            </p>
          )}
          <Dialog.Footer>
            <Button type="button" variant="ghost" onClick={onClose}>
              取消
            </Button>
            <Button type="submit" variant="primary">
              下一步：签名
            </Button>
          </Dialog.Footer>
        </form>
      </Dialog.Popup>
    </Dialog.Root>
  );
}
