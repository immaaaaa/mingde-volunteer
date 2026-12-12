import { Dialog } from "@usememos/ui";
import { useState } from "react";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import VolunteerDateInput from "@/components/VolunteerDateInput";
import { volunteerServiceClient } from "@/connect";
import type { VolunteerAction } from "@/lib/volunteer-http";
import { volunteerCheckout, volunteerDuration, volunteerTimeStep } from "@/lib/volunteer-time";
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
  const [date, setDate] = useState(() => {
    const today = new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 10);
    return today >= task.participationStart && today <= task.participationEnd ? today : "";
  });
  const [clock, setClock] = useState("");
  const start = date && clock ? `${date}T${clock}` : "";
  const [hours, setHours] = useState(String(task.estimatedMinutes / 60));
  const [end, setEnd] = useState("");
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
      <Dialog.Popup sheet={false} className="school-location-dialog school-claim-dialog school-participation-dialog">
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
              参与日期（北京时间）
              <VolunteerDateInput
                required
                type="date"
                min={task.participationStart}
                max={task.participationEnd}
                value={date}
                onValueChange={(nextValue) => {
                  setDate(nextValue);
                  setEnd(volunteerCheckout(nextValue && clock ? `${nextValue}T${clock}` : "", hours));
                }}
              />
            </label>
            <label>
              签到时间
              <VolunteerDateInput
                required
                type="time"
                step={volunteerTimeStep(start)}
                value={clock}
                onValueChange={(nextValue) => {
                  setClock(nextValue);
                  setEnd(volunteerCheckout(date && nextValue ? `${date}T${nextValue}` : "", hours));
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
          </div>
          {error && (
            <p className="school-field-error" role="alert">
              {error}
            </p>
          )}
          <Dialog.Footer data-school-cancel="">
            <SchoolGlassButton type="button" variant="ghost" onClick={onClose}>
              取消
            </SchoolGlassButton>
            <SchoolGlassButton type="submit" variant="primary">
              下一步：签名
            </SchoolGlassButton>
          </Dialog.Footer>
        </form>
      </Dialog.Popup>
    </Dialog.Root>
  );
}
