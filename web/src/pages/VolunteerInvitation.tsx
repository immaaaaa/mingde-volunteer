import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useParams } from "react-router-dom";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import VolunteerBackground from "@/components/VolunteerBackground";
import VolunteerBrand from "@/components/VolunteerBrand";
import { getErrorMessage } from "@/lib/error";
import { formatVolunteerMinutes } from "@/lib/volunteer-hours";
import { volunteerDuration } from "@/lib/volunteer-time";
import type { ActivityInfo, ActivityPosition } from "./VolunteerActivityTypes";
import VolunteerParticipationTimes, { participationDefaults } from "./VolunteerParticipationTimes";
import VolunteerSignatureDialog from "./VolunteerSignatureDialog";
import { renderSlots } from "./VolunteerSlots";

interface InvitationForm {
  activity: ActivityInfo;
  expiresAt: string;
}

function invitationTime(value: string) {
  return new Date(value).toLocaleString("zh-CN", { timeZone: "Asia/Shanghai" });
}

async function invitationRequest(token: string, init?: RequestInit) {
  const response = await fetch(`/api/volunteer/invitations/${encodeURIComponent(token)}`, { ...init, credentials: "omit" });
  if (!response.ok) throw new Error((await response.text()).trim());
  return response;
}

function InvitationFields({ token, form }: { token: string; form: InvitationForm }) {
  const [name, setName] = useState("");
  const [phone, setPhone] = useState("");
  const [studentNumber, setStudentNumber] = useState("");
  const [volunteerNumber, setVolunteerNumber] = useState("");
  const [times, setTimes] = useState(() =>
    participationDefaults(
      form.activity.startsAt,
      form.activity.estimatedMinutes,
      form.activity.allowRepeat && !form.activity.positionsEnabled,
    ),
  );
  const [positionId, setPositionId] = useState(0);
  const [signing, setSigning] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [receipt, setReceipt] = useState<number>();
  const positions = form.activity.positions ?? [];
  const selectedPosition = positions.find((position) => position.id === positionId);

  function choosePosition(position: ActivityPosition) {
    setPositionId(position.id);
    setTimes(participationDefaults(position.startsAt, position.minutes));
  }

  async function submit(signature: Uint8Array) {
    setSigning(false);
    setBusy(true);
    setError("");
    try {
      const response = await invitationRequest(token, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          positionId,
          name,
          phone,
          studentNumber,
          volunteerNumber,
          checkIn: new Date(`${times.checkIn}+08:00`).toISOString(),
          checkOut: new Date(`${times.checkOut}+08:00`).toISOString(),
          minutes: Math.round(Number(times.hours) * 60),
          signature: btoa(Array.from(signature, (byte) => String.fromCharCode(byte)).join("")),
        }),
      });
      const result: { id: number } = await response.json();
      setReceipt(result.id);
    } catch (cause) {
      setError(getErrorMessage(cause));
    } finally {
      setBusy(false);
    }
  }

  if (receipt !== undefined) {
    return (
      <section className="school-card" role="status" data-glass-host>
        <SchoolGlass />
        <h2>已提交，等待教师确认</h2>
        <p>提交编号：{receipt}。批准后才会计入正式工时，请勿重复填写。</p>
      </section>
    );
  }
  return (
    <form
      className="school-card school-form"
      onSubmit={(event) => {
        event.preventDefault();
        setError("");
        if (form.activity.positionsEnabled) {
          if (!selectedPosition) {
            setError("请选择一个岗位。");
            return;
          }
          if (selectedPosition.claimed >= selectedPosition.capacity) {
            setError("所选岗位名额已满，请选择其他岗位。");
            return;
          }
        } else if (!volunteerDuration(times.checkIn, times.checkOut)) {
          setError("请填写正确的签到、签退时间，时长须在 1 分钟至 24 小时之间。");
          return;
        }
        if (!busy) setSigning(true);
      }}
      data-glass-host
    >
      <SchoolGlass />
      <h2>填写参与信息</h2>
      <p className="school-muted">无需注册账号。资料和签名仅用于本次活动的审核、工时记录与签到表。</p>
      <fieldset className="school-form school-activity-fields" disabled={busy}>
        <label>
          姓名
          <input required value={name} maxLength={40} autoComplete="name" onChange={(event) => setName(event.target.value)} />
        </label>
        <label>
          手机号
          <input
            required
            type="tel"
            inputMode="numeric"
            pattern="1[0-9]{10}"
            value={phone}
            autoComplete="tel"
            onChange={(event) => setPhone(event.target.value)}
          />
        </label>
        <label>
          学号
          <input
            required
            value={studentNumber}
            maxLength={40}
            autoCapitalize="none"
            spellCheck={false}
            onChange={(event) => setStudentNumber(event.target.value)}
          />
        </label>
        <label>
          义工号
          <input
            required
            value={volunteerNumber}
            maxLength={40}
            autoCapitalize="none"
            spellCheck={false}
            onChange={(event) => setVolunteerNumber(event.target.value)}
          />
        </label>
      </fieldset>
      {form.activity.positionsEnabled ? (
        <fieldset className="school-form" disabled={busy}>
          <legend>选择岗位</legend>
          <p className="school-muted">每个岗位的时间和名额不同，请选择一个岗位；岗位时长即本次工时。</p>
          {positions.length === 0 && <p className="school-muted">该活动暂无可选岗位，请联系老师。</p>}
          <div className="school-position-picker">
            {renderSlots(positions, form.activity.allowRepeat, (position) => {
              const full = position.claimed >= position.capacity;
              return (
                <label
                  key={position.id}
                  className={`school-position-option${positionId === position.id ? " is-selected" : ""}${full ? " is-full" : ""}`}
                >
                  <input
                    type="radio"
                    name="position"
                    value={position.id}
                    checked={positionId === position.id}
                    disabled={full || busy}
                    onChange={() => choosePosition(position)}
                  />
                  <span className="school-position-option-body">
                    <span className="school-position-option-head">
                      <strong>{position.name}</strong>
                      <span className="school-muted">
                        {position.claimed}/{position.capacity} 人{full ? " · 已满" : ""}
                      </span>
                    </span>
                    <span className="school-muted">
                      {invitationTime(position.startsAt)} — {invitationTime(position.endsAt)} · {formatVolunteerMinutes(position.minutes)}
                    </span>
                  </span>
                </label>
              );
            })}
          </div>
        </fieldset>
      ) : (
        <fieldset className="school-form" disabled={busy}>
          <VolunteerParticipationTimes value={times} onChange={setTimes} />
        </fieldset>
      )}
      {form.activity.allowRepeat && (
        <p className="school-muted">
          可参与日期：{form.activity.participationStart} 至 {form.activity.participationEnd}。每次参与分别填写，时间不能重叠。
        </p>
      )}
      {error && (
        <p role="alert" className="school-error">
          {error}
        </p>
      )}
      <SchoolGlassButton type="submit" variant="primary" disabled={busy}>
        {busy ? "正在提交…" : "签名并提交"}
      </SchoolGlassButton>
      {signing && (
        <VolunteerSignatureDialog
          title="确认本次活动签名"
          confirmLabel="确认签名并提交"
          onClose={() => setSigning(false)}
          onConfirm={(signature) => void submit(signature)}
        />
      )}
    </form>
  );
}

export default function VolunteerInvitation() {
  const { token } = useParams<{ token: string }>();
  const { data, error } = useQuery({
    queryKey: ["volunteer-invitation", token],
    queryFn: async (): Promise<InvitationForm> => {
      if (!token) throw new Error("填写链接无效，请联系活动老师。");
      return (await invitationRequest(token)).json();
    },
    retry: false,
    staleTime: 0,
  });
  return (
    <main className="school-shell school-activity-page">
      <VolunteerBackground />
      <meta name="referrer" content="no-referrer" />
      <div className="school-activity-top">
        <VolunteerBrand />
      </div>
      {error && (
        <p className="school-card school-error" role="alert">
          {getErrorMessage(error)}
        </p>
      )}
      {!data && !error && <p role="status">正在读取活动信息…</p>}
      {data && token && (
        <>
          <section className="school-card school-activity-summary" data-glass-host>
            <SchoolGlass />
            <p className="school-muted">活动参与信息收集</p>
            <h1>{data.activity.title}</h1>
            <p className="school-description">{data.activity.description}</p>
            <p>活动地点：{data.activity.location}</p>
            <p className="school-muted">
              链接截止：{new Date(data.expiresAt).toLocaleString("zh-CN", { timeZone: "Asia/Shanghai" })}（北京时间）
            </p>
          </section>
          <InvitationFields key={token} token={token} form={data} />
        </>
      )}
    </main>
  );
}
