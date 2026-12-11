import { CalendarDays, Check, Clock3 } from "lucide-react";
import { type FormEvent, useState } from "react";
import { Link, Navigate, useSearchParams } from "react-router-dom";
import GlassCard from "@/components/liquid-glass/glass-card";
import PasswordSignInForm from "@/components/PasswordSignInForm";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { GLASS_TONE } from "@/components/school-glass-palette";
import VolunteerBackground from "@/components/VolunteerBackground";
import VolunteerBrand from "@/components/VolunteerBrand";
import VolunteerThemeSwitch from "@/components/VolunteerThemeSwitch";
import SplitText from "@/components/volunteer-effects/SplitText";
import { userServiceClient, volunteerServiceClient } from "@/connect";
import { useAuth } from "@/contexts/AuthContext";
import { useInstance } from "@/contexts/InstanceContext";
import { getErrorMessage } from "@/lib/error";

export function AccountFields({ student = false }: { student?: boolean }) {
  return (
    <>
      <label>
        姓名
        <input name="name" required maxLength={40} autoComplete="name" />
      </label>
      <label>
        {student ? "学号" : "账号"}
        <input name="username" required maxLength={36} pattern="[A-Za-z0-9](?:[A-Za-z0-9\-]*[A-Za-z0-9])?" autoComplete="username" />
      </label>
      {student && <VolunteerNumberField />}
      {student && (
        <label>
          手机号
          <input name="phone" type="tel" inputMode="numeric" autoComplete="tel" pattern="1[0-9]{10}" required />
        </label>
      )}
      {!student && (
        <label>
          密码
          <input name="password" type="password" required minLength={8} maxLength={72} autoComplete="new-password" />
        </label>
      )}
      {student && <p className="school-muted">初始密码为学号，登录后可在设置中修改。</p>}
    </>
  );
}

export function VolunteerNumberField({ defaultValue }: { defaultValue?: string }) {
  return (
    <label>
      义工号
      <input name="volunteerNumber" defaultValue={defaultValue} required maxLength={40} autoCapitalize="none" spellCheck={false} />
    </label>
  );
}

export function accountValues(form: HTMLFormElement) {
  const data = new FormData(form);
  return {
    name: String(data.get("name") ?? ""),
    username: String(data.get("username") ?? ""),
    volunteerNumber: String(data.get("volunteerNumber") ?? ""),
    phone: String(data.get("phone") ?? ""),
    password: String(data.get("password") ?? ""),
  };
}

export default function VolunteerAuth({ signup = false }: { signup?: boolean }) {
  const { currentUser } = useAuth();
  const { profile, initialize } = useInstance();
  const [searchParams] = useSearchParams();
  const [notice, setNotice] = useState(searchParams.get("restored") === "1" ? "数据已恢复，请使用备份中的账号和密码重新登录。" : "");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [headlineFirstLineComplete, setHeadlineFirstLineComplete] = useState(false);
  const setup = profile.needsSetup;
  if (currentUser) return <Navigate to="/" replace />;

  async function register(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const values = accountValues(form);
    setError("");
    setNotice("");
    setBusy(true);
    try {
      if (setup) {
        await userServiceClient.createUser({
          user: { username: values.username, displayName: values.name, password: values.password },
        });
        await initialize();
        setNotice("管理员已创建，请登录。");
      } else {
        let approved = false;
        await volunteerServiceClient.submitRegistration(values, {
          onHeader: (headers) => {
            approved = headers.get("X-Volunteer-Registration-Approved") === "true";
          },
        });
        setNotice(approved ? "注册成功，可直接使用学号登录，初始密码为学号。" : "申请已提交。批准后使用学号登录，初始密码为学号。");
      }
      form.reset();
    } catch (err) {
      setError(getErrorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="school-auth" translate="no">
      <VolunteerBackground />
      <aside className="school-auth-story" aria-label="Volunteer service">
        <p className="school-eyebrow mu-label">
          <span>明德书院 · 志愿服务</span>
          <span className="school-eyebrow-en">Mingde College · Volunteer Service</span>
        </p>
        <h2 className="school-auth-headline">
          <SplitText
            tag="span"
            text="Every hour of care"
            onLetterAnimationComplete={() => setHeadlineFirstLineComplete(true)}
            effect="rise"
            splitType="chars"
            staggerFrom="start"
            trigger="view"
            hoverEffect="lift"
            delay={180}
            duration={1.25}
            loop={false}
            mask={false}
          />
          <br />
          {headlineFirstLineComplete ? (
            <SplitText
              tag="span"
              text="leaves a trace."
              effect="rise"
              splitType="chars"
              staggerFrom="start"
              trigger="load"
              hoverEffect="lift"
              delay={180}
              duration={1.25}
              loop={false}
              mask={false}
            />
          ) : (
            <span className="invisible inline-block">leaves a trace.</span>
          )}
        </h2>
        <p className="school-auth-headline-cn">让每一份热心，都有迹可循。</p>
        <p className="school-auth-intro-en mu-body">One sign-up, one record, one more hour given to something that matters.</p>
        <p className="school-auth-intro mu-body">从一次报名到一份记录，把时间留给有意义的事。</p>
        <ol className="school-service-journey">
          <li>
            <span>
              <CalendarDays className="mu-icon" aria-hidden="true" />
            </span>
            <div>
              <strong>发现活动</strong>
              <em className="school-journey-en">Discover</em>
            </div>
          </li>
          <li>
            <span>
              <Check className="mu-icon" aria-hidden="true" />
            </span>
            <div>
              <strong>参与服务</strong>
              <em className="school-journey-en">Serve</em>
            </div>
          </li>
          <li>
            <span>
              <Clock3 className="mu-icon" aria-hidden="true" />
            </span>
            <div>
              <strong>积累时光</strong>
              <em className="school-journey-en">Keep the hours</em>
            </div>
          </li>
        </ol>
        <p className="school-auth-footnote mu-caption">
          每一次参与，都是书院共同的成长。
          <span className="school-auth-footnote-en">Every hour you give becomes part of the college's story.</span>
        </p>
      </aside>
      <GlassCard
        className="school-panel school-glass-panel"
        tint={GLASS_TONE.light.cover}
        optics={{
          borderAlpha: GLASS_TONE.light.lineAlpha,
          dark: {
            tintColor: GLASS_TONE.dark.tintColor,
            tint: GLASS_TONE.dark.cover,
            borderColor: GLASS_TONE.dark.lineColor,
            borderAlpha: GLASS_TONE.dark.lineAlpha,
          },
        }}
        live
      >
        <div className="school-panel-heading">
          <VolunteerBrand />
          <VolunteerThemeSwitch />
        </div>
        <h1>{setup ? "初始化管理员" : signup ? "学生注册" : "登录"}</h1>
        {(setup || signup) && (
          <>
            <p className="school-panel-eyebrow">{setup ? "Set up the first admin" : "Create your student account"}</p>
            <p className="school-muted school-auth-description mu-body">
              {setup ? "创建首个管理员账号，开始管理书院服务。" : "填写个人信息，加入书院志愿服务。"}
            </p>
          </>
        )}
        {notice && (
          <p className="school-success" role="status">
            {notice}
          </p>
        )}
        {error && (
          <p className="school-error" role="alert">
            {error}
          </p>
        )}
        {setup || signup ? (
          <form className="school-form" onSubmit={register}>
            <AccountFields student={!setup} />
            <SchoolGlassButton type="submit" variant="primary" disabled={busy}>
              {setup ? "创建管理员" : "提交注册申请"}
            </SchoolGlassButton>
          </form>
        ) : (
          <PasswordSignInForm redirectPath="/" usernameLabel="用户名（学号）" />
        )}
        {!setup && (
          <Link className="school-auth-link" to={signup ? "/auth" : "/auth/signup"} viewTransition>
            {signup ? "返回登录" : "学生注册"}
          </Link>
        )}
      </GlassCard>
    </main>
  );
}
