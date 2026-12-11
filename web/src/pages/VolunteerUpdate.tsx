import { useQuery } from "@tanstack/react-query";

import { useState } from "react";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { getErrorMessage } from "@/lib/error";
import { schoolFetch } from "@/lib/volunteer-http";

export default function VolunteerUpdate() {
  const { data: availability, error: availabilityError } = useQuery({
    queryKey: ["volunteer", "update-availability"],
    queryFn: async (): Promise<{ supported: boolean; reason: string; platform: string; architecture: string }> =>
      (await schoolFetch("update")).json(),
  });
  const [file, setFile] = useState<File>();
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [failed, setFailed] = useState(false);
  return (
    <form
      className="school-card school-form"
      onSubmit={(event) => {
        event.preventDefault();
        if (!file || busy || !availability?.supported) return;
        setBusy(true);
        setFailed(false);
        setMessage("正在校验并安装更新包…");
        void schoolFetch("update", { method: "POST", body: file })
          .then(async () => {
            setMessage("更新已安装，正在重启…");
            for (let attempt = 0; attempt < 30; attempt++) {
              await new Promise((resolve) => setTimeout(resolve, 2000));
              try {
                await schoolFetch("identity");
                window.location.reload();
                return;
              } catch {
                /* The service is restarting. */
              }
            }
            setMessage("更新已安装，请稍后刷新页面；若仍无法连接，请检查服务器服务状态。");
          })
          .catch((cause) => {
            setFailed(true);
            setMessage(
              cause instanceof TypeError && cause.message === "Failed to fetch"
                ? "无法连接更新接口，当前更新结果未确认。请检查服务状态后再操作。"
                : getErrorMessage(cause),
            );
          })
          .finally(() => setBusy(false));
      }}
      data-glass-host
    >
      <SchoolGlass />
      <h3>导入更新包</h3>
      <p>上传本系统对应服务器架构的 tar.gz 安装包，校验通过后自动安装重启。适用于已启用自动更新权限的 Linux systemd 部署。</p>
      {!availability && !availabilityError && <p role="status">正在检查服务器更新环境…</p>}
      {availabilityError && <p role="alert">更新环境检查失败：{getErrorMessage(availabilityError)}</p>}
      {availability && !availability.supported && <p role="status">{availability.reason}</p>}
      {availability?.supported && (
        <p className="school-muted">
          当前服务器：{availability.platform} / {availability.architecture}，请选择对应架构的更新包。
        </p>
      )}
      <label>
        更新包
        <input
          required
          type="file"
          accept=".tar.gz"
          disabled={busy || !availability?.supported}
          onChange={(event) => setFile(event.target.files?.[0])}
        />
      </label>
      <SchoolGlassButton type="submit" variant="primary" disabled={busy || !file || !availability?.supported}>
        {busy ? "正在更新" : "导入并自动更新"}
      </SchoolGlassButton>
      {message && <p role={failed ? "alert" : "status"}>{message}</p>}
    </form>
  );
}
