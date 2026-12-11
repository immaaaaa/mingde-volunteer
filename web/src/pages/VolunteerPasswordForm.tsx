import { Field, Input } from "@usememos/ui";
import { type FormEvent, useState } from "react";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { refreshAccessToken, volunteerServiceClient } from "@/connect";
import { useAuth } from "@/contexts/AuthContext";
import { useFieldErrors } from "@/hooks/useFieldErrors";
import { getErrorMessage, hasErrorReason } from "@/lib/error";
import { showErrorToast, toast } from "@/lib/toast";

const fields = [
  { name: "currentPassword", label: "当前密码", autoComplete: "current-password" },
  { name: "newPassword", label: "新密码", autoComplete: "new-password" },
  { name: "confirmPassword", label: "确认新密码", autoComplete: "new-password" },
] as const;

export default function VolunteerPasswordForm() {
  const { logout } = useAuth();
  const [pending, setPending] = useState(false);
  const fieldErrors = useFieldErrors<(typeof fields)[number]["name"]>();

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (pending) return;

    const form = e.currentTarget;
    const data = new FormData(form);
    const currentPassword = String(data.get("currentPassword") ?? "");
    const newPassword = String(data.get("newPassword") ?? "");
    const size = new TextEncoder().encode(newPassword).length;
    if (size < 8 || size > 72) {
      fieldErrors.set("newPassword", "新密码长度须为 8–72 字节。");
      return;
    }
    if (newPassword === currentPassword) {
      fieldErrors.set("newPassword", "新密码须与当前密码不同。");
      return;
    }
    if (newPassword !== data.get("confirmPassword")) {
      fieldErrors.set("confirmPassword", "两次输入的新密码不一致。");
      return;
    }

    setPending(true);
    try {
      await volunteerServiceClient.changePassword({ currentPassword, newPassword });
      form.reset();
      fieldErrors.clear("currentPassword");
      try {
        await refreshAccessToken();
        toast.add({ title: "密码已修改。", type: "success" });
      } catch {
        toast.add({ title: "密码已修改，请用新密码重新登录。", type: "success" });
        await logout();
      }
    } catch (error) {
      if (hasErrorReason(error, "CURRENT_PASSWORD_INCORRECT")) {
        fieldErrors.set("currentPassword", "当前密码不正确。");
      } else {
        showErrorToast(getErrorMessage(error, "密码修改失败，请重试。"));
      }
    } finally {
      setPending(false);
    }
  }

  return (
    <form className="school-card grid gap-3.5 content-start" onSubmit={submit} data-glass-host>
      <SchoolGlass />
      <h3>修改密码</h3>
      {fields.map(({ name, label, autoComplete }) => (
        <Field.Root key={name} name={name} invalid={!!fieldErrors.errors[name]}>
          <Field.Label>{label}</Field.Label>
          <Input
            type="password"
            autoComplete={autoComplete}
            required
            maxLength={72}
            readOnly={pending}
            onChange={() => fieldErrors.clear(name)}
          />
          {fieldErrors.errors[name] && <Field.Error match>{fieldErrors.errors[name]}</Field.Error>}
        </Field.Root>
      ))}
      <SchoolGlassButton
        className="school-settings-save justify-self-start"
        type="submit"
        variant="primary"
        loading={pending}
        loadingLabel="正在修改密码"
      >
        保存新密码
      </SchoolGlassButton>
    </form>
  );
}
