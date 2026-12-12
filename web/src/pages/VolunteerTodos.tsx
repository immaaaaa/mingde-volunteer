import { useQueryClient } from "@tanstack/react-query";
import { Dialog } from "@usememos/ui";
import { ChevronDown } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { useVolunteerTodos, type VolunteerTodo, type VolunteerTodoEntry, volunteerTodosKey } from "@/hooks/useVolunteerTodos";
import { getErrorMessage } from "@/lib/error";
import { showErrorToast } from "@/lib/toast";
import { schoolFetch } from "@/lib/volunteer-http";

import "./volunteer-todos.css";

const dateFormatter = new Intl.DateTimeFormat("zh-CN", {
  timeZone: "Asia/Shanghai",
  month: "numeric",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});

export default function VolunteerTodos({ onOpen }: { onOpen: (item: VolunteerTodo, entry?: VolunteerTodoEntry) => void }) {
  const { data, error, refetch } = useVolunteerTodos();
  const client = useQueryClient();
  const [open, setOpen] = useState(false);
  const reading = useRef("");
  useEffect(() => {
    if (!open || !data) return;
    const items = data.items.filter((item) => item.unread && item.kind !== "notice").map(({ key, version }) => ({ key, version }));
    if (!items.length) return;
    const signature = JSON.stringify(items);
    if (reading.current === signature) return;
    reading.current = signature;
    void schoolFetch("todos/read", { method: "POST", body: JSON.stringify({ items }) })
      .then(() => client.invalidateQueries({ queryKey: volunteerTodosKey }))
      .catch((error) => {
        reading.current = "";
        showErrorToast(getErrorMessage(error));
      });
  }, [open, data, client]);
  function navigate(item: VolunteerTodo, entry?: VolunteerTodoEntry) {
    setOpen(false);
    if (item.kind === "notice") {
      if (item.unread) {
        void schoolFetch("todos/read", { method: "POST", body: JSON.stringify({ items: [{ key: item.key, version: item.version }] }) })
          .then(() => client.invalidateQueries({ queryKey: volunteerTodosKey }))
          .catch((error) => showErrorToast(getErrorMessage(error)));
      }
      if (entry?.taskId ?? item.entries?.[0]?.taskId) onOpen(item, entry);
      return;
    }
    onOpen(item, entry);
  }
  return (
    <>
      <SchoolGlassButton
        className="school-todo-trigger"
        type="button"
        variant="neutral"
        title="待办提醒"
        aria-label={data?.unread ? `待办提醒，${data.unread} 项未读` : "待办提醒"}
        onClick={() => {
          reading.current = "";
          setOpen(true);
        }}
      >
        <svg key={open ? "open" : "idle"} data-open={open} aria-hidden="true" viewBox="0 0 32 32" width="32" height="32" fill="none">
          <g className="school-bell" stroke="currentColor" strokeLinecap="round" strokeLinejoin="round">
            <path transform="translate(15.241 14.145)" d="M10 7.5H-10a3 3 0 0 0 3-3v-5a7 7 0 0 1 14 0v5a3 3 0 0 0 3 3Z" />
            <path className="school-bell-clapper" d="M16.971 25.644a2 2 0 0 1-3.46 0" />
          </g>
          {data && data.unread > 0 && <circle cx="23" cy="7" r="5.5" fill="#ef3737" stroke="white" />}
        </svg>
      </SchoolGlassButton>
      <Dialog.Root open={open} onOpenChange={setOpen}>
        <Dialog.Popup className="school-todo-popup">
          <Dialog.Title>待办提醒</Dialog.Title>
          <Dialog.Description>
            {data ? `待处理 ${data.pending} 条 · 未读 ${data.unread} 项` : "正在读取待办…"}，处理完成后自动消失。
          </Dialog.Description>
          <p className="school-muted">打开提醒仅标为已读，不会清除未完成事项。</p>
          {error && (
            <div role="alert">
              <p>{getErrorMessage(error)}</p>
              <SchoolGlassButton variant="neutral" onClick={() => void refetch()}>
                重新读取
              </SchoolGlassButton>
            </div>
          )}
          {data?.items.length === 0 && <p className="school-empty">暂无待处理事项。</p>}
          <div className="school-todo-list">
            {data?.items.map((item) => (
              <section key={item.key} className="school-todo-item">
                <div className="school-card-title">
                  <h3>{item.title}</h3>
                  <span className="school-tag">{item.count} 条</span>
                </div>
                <p className="school-muted">{item.detail}</p>
                {item.entries && item.entries.length > 1 ? (
                  <details>
                    <summary>
                      查看并处理 <ChevronDown className="mu-icon-sm" aria-hidden="true" />
                    </summary>
                    <ul>
                      {item.entries.map((entry) => (
                        <li key={`${entry.enrollmentId}-${entry.registrationId}`}>
                          <SchoolGlassButton variant="ghost" onClick={() => navigate(item, entry)}>
                            {entry.label}
                            {entry.checkIn && ` · ${dateFormatter.format(new Date(entry.checkIn))}`}
                          </SchoolGlassButton>
                        </li>
                      ))}
                    </ul>
                  </details>
                ) : (
                  <SchoolGlassButton variant="neutral" size="sm" onClick={() => navigate(item, item.entries?.[0])}>
                    {item.kind === "notice" ? (item.entries?.[0]?.taskId ? "查看活动" : "知道了") : "去处理"}
                  </SchoolGlassButton>
                )}
              </section>
            ))}
          </div>
        </Dialog.Popup>
      </Dialog.Root>
    </>
  );
}
