import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { schoolFetch } from "@/lib/volunteer-http";
import VolunteerBackups from "@/pages/VolunteerBackups";

const { entry } = vi.hoisted(() => ({
  entry: {
    id: "11111111111111111111111111111111",
    createdAt: "2026-12-05T01:00:00Z",
    reason: "manual",
    applicationVersion: "26.12.0",
    bytes: 1024,
    sha256: "test-hash",
    database: { schoolSchema: 12, foundationSchema: "26.11.1", accounts: 3, activities: 1, approvedRecords: 2, approvedMinutes: 120 },
  },
}));
vi.mock("@/lib/volunteer-http", () => ({
  schoolFetch: vi.fn(async (path: string) => ({
    json: async () =>
      path.endsWith("/preview")
        ? { entry, uploaded: false }
        : { entries: [entry], settings: { enabled: true, time: "02:00", retain: 7 }, status: { error: "", failedAt: "", operation: "" } },
  })),
  downloadSchoolFile: vi.fn(),
}));

describe("school backups", () => {
  it("requires the current password and an explicit overwrite confirmation after preview", async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <VolunteerBackups />
      </QueryClientProvider>,
    );
    fireEvent.click(await screen.findByRole("button", { name: "校验并恢复" }));
    expect(await screen.findByRole("dialog", { name: "核对备份并恢复" })).toBeInTheDocument();
    const restore = screen.getByRole("button", { name: "备份当前数据并恢复" });
    expect(restore).toBeDisabled();
    fireEvent.change(screen.getByLabelText("当前管理员密码"), { target: { value: "current-password" } });
    expect(restore).toBeDisabled();
    fireEvent.change(screen.getByLabelText("输入“恢复”确认覆盖"), { target: { value: "恢复" } });
    expect(restore).toBeEnabled();
    expect(vi.mocked(schoolFetch).mock.calls.some(([path]) => path === "backups/restore")).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "取消" }));
    fireEvent.click(screen.getByRole("button", { name: "立即备份" }));
    await waitFor(() => expect(schoolFetch).toHaveBeenCalledWith("backups", { method: "POST" }));
    client.clear();
  });
});
