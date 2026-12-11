import { useState } from "react";
import ConfirmDialog from "@/components/ConfirmDialog";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { volunteerServiceClient as api } from "@/connect";
import type { VolunteerAction } from "@/lib/volunteer-http";

export default function VolunteerRevokeReviewButton({
  enrollmentId,
  reviewRevision,
  task,
  student,
  run,
}: {
  enrollmentId: number;
  reviewRevision: number;
  task: string;
  student: string;
  run: VolunteerAction;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <SchoolGlassButton variant="neutral" size="sm" onClick={() => setOpen(true)} aria-label={`撤回审批 · ${task} · ${student}`}>
        撤回审批
      </SchoolGlassButton>
      {open && (
        <ConfirmDialog
          open
          onOpenChange={setOpen}
          title="撤回这条审批？"
          description={`${student}的「${task}」申请将回到待审批，已计入的工时会扣回。若工时已归档，请核对外部系统中的记录。`}
          confirmLabel="确认撤回"
          cancelLabel="返回"
          onConfirm={() => run(() => api.revokeCompletionReview({ enrollmentId, reviewRevision }), "已撤回审批，申请已回到待审批。")}
        />
      )}
    </>
  );
}
