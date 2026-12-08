import { Button } from "@usememos/ui";
import { type FormEvent, useState } from "react";
import { Link, Navigate, useSearchParams } from "react-router-dom";
import PasswordSignInForm from "@/components/PasswordSignInForm";
import VolunteerBrand from "@/components/VolunteerBrand";
import VolunteerThemeSwitch from "@/components/VolunteerThemeSwitch";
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
    <main className="school-auth">
      <section className="school-panel">
        <div className="school-panel-heading">
          <VolunteerBrand />
          <VolunteerThemeSwitch />
        </div>
        <h1>{setup ? "初始化管理员" : signup ? "学生注册" : "登录"}</h1>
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
            <Button type="submit" variant="primary" disabled={busy}>
              {setup ? "创建管理员" : "提交注册申请"}
            </Button>
          </form>
        ) : (
          <PasswordSignInForm redirectPath="/" usernameLabel="用户名（学号）" />
        )}
        {!setup && (
          <Link className="school-auth-link" to={signup ? "/auth" : "/auth/signup"}>
            {signup ? "返回登录" : "学生注册"}
          </Link>
        )}
      </section>
    </main>
  );
}
