import { Button } from "@usememos/ui";
import copy from "copy-to-clipboard";
import { Check, Copy } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import "./volunteer-copy.css";

export default function VolunteerCopyButton({ text, label }: { text: string; label: string }) {
  const [result, setResult] = useState<"done" | "failed" | null>(null);
  const timer = useRef<number>(undefined);

  useEffect(() => () => window.clearTimeout(timer.current), []);

  async function copyText() {
    const copied = await copy(text).catch(() => false);
    window.clearTimeout(timer.current);
    setResult(copied ? "done" : "failed");
    timer.current = window.setTimeout(() => setResult(null), copied ? 1600 : 3000);
  }

  return (
    <span className="school-copy" data-result={result}>
      <Button type="button" variant="neutral" aria-label={label} onClick={copyText}>
        <span className="school-copy-content" aria-hidden="true">
          <span>
            <Copy className="mu-icon-sm" />
            <Check className="mu-icon-sm" />
          </span>
          <span>
            <span>{result === "failed" ? "复制失败" : label}</span>
            <span>已复制</span>
          </span>
        </span>
      </Button>
      <span className="mu-visually-hidden" role="status">
        {result === "done" ? "已复制" : result === "failed" ? "复制失败，请手动复制" : null}
      </span>
    </span>
  );
}
