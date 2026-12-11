import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Input } from "@usememos/ui";
import { useEffect, useState } from "react";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import VolunteerSelect from "@/components/VolunteerSelect";
import { volunteerDashboardKey } from "@/hooks/useVolunteerDashboard";
import { volunteerTodosKey } from "@/hooks/useVolunteerTodos";
import { getErrorMessage } from "@/lib/error";
import { schoolFetch } from "@/lib/volunteer-http";

const windowKey = ["volunteer", "registration-window"];
interface RegistrationWindow {
  expiresAt: string;
  remainingSeconds: number;
}

export default function VolunteerRegistrationWindow() {
  const client = useQueryClient();
  const { data, error } = useQuery({
    queryKey: windowKey,
    queryFn: async () => {
      const window: RegistrationWindow = await (await schoolFetch("registration-window")).json();
      return { ...window, receivedAt: Date.now() };
    },
    refetchInterval: 15_000,
  });
  const [amount, setAmount] = useState("30");
  const [unit, setUnit] = useState("minute");
  const [now, setNow] = useState(Date.now());
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState("");
  useEffect(() => {
    if (!data || data.remainingSeconds <= 0) return;
    setNow(Date.now());
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [data]);
  const remaining = data ? Math.max(0, data.remainingSeconds - Math.floor(Math.max(0, now - data.receivedAt) / 1000)) : 0;
  const active = remaining > 0;

  async function change(cancel: boolean) {
    setBusy(true);
    setFailure("");
    try {
      const response = await schoolFetch("registration-window", {
        method: cancel ? "DELETE" : "PUT",
        ...(cancel ? {} : { body: JSON.stringify({ amount: Number(amount), unit }) }),
      });
      const window: RegistrationWindow = await response.json();
      client.setQueryData(windowKey, { ...window, receivedAt: Date.now() });
      setNow(Date.now());
      await Promise.all([
        client.invalidateQueries({ queryKey: volunteerDashboardKey }),
        client.invalidateQueries({ queryKey: volunteerTodosKey }),
      ]);
    } catch (cause) {
      setFailure(getErrorMessage(cause));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form
      className="school-registration-window"
      onSubmit={(event) => {
        event.preventDefault();
        if (data && !busy) void change(active);
      }}
    >
      <div className="school-registration-window-controls">
        {active ? (
          <span className="school-registration-window-active" role="status">
            免审核中 · 剩余 {Math.ceil(remaining / 60)} 分钟
          </span>
        ) : (
          <>
            <span>限时免审核</span>
            <Input
              className="school-registration-window-amount"
              aria-label="免审核时长"
              type="number"
              min="1"
              step="1"
              required
              value={amount}
              disabled={busy || !data}
              onChange={(event) => setAmount(event.target.value)}
            />
            <VolunteerSelect
              aria-label="免审核时间单位"
              value={unit}
              disabled={busy || !data}
              onValueChange={(selectedValue) => setUnit(selectedValue)}
            >
              <option value="minute">分钟</option>
              <option value="hour">小时</option>
              <option value="day">天</option>
              <option value="week">周</option>
            </VolunteerSelect>
          </>
        )}
        <SchoolGlassButton type="submit" variant={active ? "neutral" : "primary"} disabled={busy || !data}>
          {active ? "取消" : "开启免审核"}
        </SchoolGlassButton>
      </div>
      {active && data && (
        <p className="school-muted school-registration-window-note">
          {new Intl.DateTimeFormat("zh-CN", {
            timeZone: "Asia/Shanghai",
            month: "numeric",
            day: "numeric",
            hour: "2-digit",
            minute: "2-digit",
          }).format(new Date(data.expiresAt))}
          自动恢复审核，仅对新申请生效。
        </p>
      )}
      {(failure || error) && (
        <p className="school-error" role="alert">
          {failure || getErrorMessage(error)}
        </p>
      )}
    </form>
  );
}
