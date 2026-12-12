import { Dialog } from "@usememos/ui";
import { useEffect, useRef, useState } from "react";
import SignaturePad from "signature_pad";

import { SchoolGlassButton } from "@/components/SchoolGlassButton";

export default function VolunteerSignatureDialog({
  onClose,
  onConfirm,
  supplemental = false,
  title,
  confirmLabel,
}: {
  onClose: () => void;
  onConfirm: (signature: Uint8Array) => void;
  supplemental?: boolean;
  title?: string;
  confirmLabel?: string;
}) {
  const [canvas, setCanvas] = useState<HTMLCanvasElement | null>(null);
  const padRef = useRef<SignaturePad | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!canvas) return;
    const ratio = Math.min(window.devicePixelRatio || 1, 2);
    canvas.width = Math.round(canvas.offsetWidth * ratio);
    canvas.height = Math.round(180 * ratio);
    canvas.getContext("2d")?.scale(ratio, ratio);
    const pad = new SignaturePad(canvas, { penColor: "#101828" });
    padRef.current = pad;
    return () => {
      pad.off();
      padRef.current = null;
    };
  }, [canvas]);

  function confirm() {
    const pad = padRef.current;
    if (!pad || pad.isEmpty()) {
      setError("请先手写签名。 ");
      return;
    }
    canvas?.toBlob(async (blob) => {
      if (!blob || blob.size > 40 * 1024) {
        setError("签名过大，请清除后重新签名。");
        return;
      }
      onConfirm(new Uint8Array(await blob.arrayBuffer()));
    }, "image/png");
  }

  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <Dialog.Popup sheet={supplemental} className="school-location-dialog school-claim-dialog">
        <Dialog.Title>{title ?? (supplemental ? "为工时记录补签" : "签名领取任务")}</Dialog.Title>
        <Dialog.Description>请在下方手写签名，签名将用于该活动的签到表。</Dialog.Description>
        <canvas ref={setCanvas} className="school-signature" aria-label="手写签名区域" />
        {error && (
          <p className="school-field-error" role="alert">
            {error}
          </p>
        )}
        <Dialog.Footer data-school-cancel="">
          <SchoolGlassButton
            type="button"
            variant="ghost"
            onClick={() => {
              padRef.current?.clear();
              setError("");
            }}
          >
            清除
          </SchoolGlassButton>
          <SchoolGlassButton type="button" variant="ghost" onClick={onClose}>
            取消
          </SchoolGlassButton>
          <SchoolGlassButton type="button" variant="primary" onClick={confirm}>
            {confirmLabel ?? (supplemental ? "确认签名" : "确认领取")}
          </SchoolGlassButton>
        </Dialog.Footer>
      </Dialog.Popup>
    </Dialog.Root>
  );
}
