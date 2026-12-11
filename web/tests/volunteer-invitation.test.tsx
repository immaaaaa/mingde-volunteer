import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import VolunteerInvitation from "@/pages/VolunteerInvitation";
import VolunteerParticipationTimes, { participationDefaults } from "@/pages/VolunteerParticipationTimes";

vi.mock("@/pages/VolunteerSignatureDialog", () => ({
  default: ({ onConfirm }: { onConfirm: (bytes: Uint8Array) => void }) => (
    <button type="button" onClick={() => onConfirm(new Uint8Array([1, 2, 3]))}>
      确认签名并提交
    </button>
  ),
}));

const form = {
  activity: {
    id: 1,
    title: "每周值班",
    description: "值班说明",
    location: "书院",
    startsAt: "2099-01-02T15:00:00Z",
    estimatedMinutes: 60,
    allowRepeat: true,
    participationStart: "2099-01-01",
    participationEnd: "2099-01-31",
  },
  expiresAt: "2099-02-01T00:00:00Z",
};
afterEach(() => vi.unstubAllGlobals());

function mount() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={["/join/test-token"]}>
        <Routes>
          <Route path="/join/:token" element={<VolunteerInvitation />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return client;
}

describe("public activity participation", () => {
  it("requires both identifiers and submits only after signature, without login", async () => {
    const fetch = vi.fn().mockImplementation(async (_url: string, init?: RequestInit) => ({
      ok: true,
      json: async () => (init?.method === "POST" ? { id: 42, status: "pending" } : form),
    }));
    vi.stubGlobal("fetch", fetch);
    const client = mount();
    await screen.findByRole("heading", { name: "填写参与信息" });
    for (const label of ["姓名", "手机号", "学号", "义工号"]) expect(screen.getByLabelText(label)).toBeRequired();
    expect(screen.getByLabelText("签到时间（北京时间）")).toHaveValue("");
    expect(screen.getByLabelText("签退时间（北京时间）")).toHaveValue("");
    fireEvent.change(screen.getByLabelText("姓名"), { target: { value: "测试学生" } });
    fireEvent.change(screen.getByLabelText("手机号"), { target: { value: "13800138000" } });
    fireEvent.change(screen.getByLabelText("学号"), { target: { value: "0000000001" } });
    fireEvent.change(screen.getByLabelText("义工号"), { target: { value: "0000000002" } });
    fireEvent.change(screen.getByLabelText("签到时间（北京时间）"), { target: { value: "2099-01-02T23:00" } });
    fireEvent.change(screen.getByLabelText("签退时间（北京时间）"), { target: { value: "2099-01-03T01:05" } });
    expect(Number((screen.getByLabelText("申请时长（小时）") as HTMLInputElement).value) * 60).toBeCloseTo(125);
    fireEvent.click(screen.getByRole("button", { name: "签名并提交" }));
    expect(fetch).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: "确认签名并提交" }));
    await screen.findByRole("heading", { name: "已提交，等待教师确认" });
    const request = fetch.mock.calls.find((args) => args[1]?.method === "POST")?.[1];
    expect(request.credentials).toBe("omit");
    expect(JSON.parse(request.body as string)).toMatchObject({
      studentNumber: "0000000001",
      volunteerNumber: "0000000002",
      minutes: 125,
      signature: "AQID",
    });
    expect(screen.queryByText("补充说明")).not.toBeInTheDocument();
    client.clear();
  });
  it("shows an expired link error and no information form", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, text: async () => "填写链接已失效或关闭" }));
    const client = mount();
    expect(await screen.findByRole("alert")).toHaveTextContent("填写链接已失效或关闭");
    expect(screen.queryByRole("button", { name: "签名并提交" })).not.toBeInTheDocument();
    client.clear();
  });
  it("recomputes checkout after changing start or duration across midnight", async () => {
    function Times() {
      const [value, setValue] = useState(() => participationDefaults(form.activity.startsAt, 60));
      return <VolunteerParticipationTimes value={value} onChange={setValue} />;
    }
    render(<Times />);
    fireEvent.change(screen.getByLabelText("申请时长（小时）"), { target: { value: "2.5" } });
    await waitFor(() => expect(screen.getByLabelText("签退时间（北京时间）")).toHaveValue("2099-01-03T01:30"));
    fireEvent.change(screen.getByLabelText("签到时间（北京时间）"), { target: { value: "2099-01-02T22:00" } });
    expect(screen.getByLabelText("签退时间（北京时间）")).toHaveValue("2099-01-03T00:30");
  });
  it("requires choosing a position and submits its slot and duration", async () => {
    const positionForm = {
      activity: {
        ...form.activity,
        positionsEnabled: true,
        positions: [
          { id: 11, name: "上午", startsAt: "2099-01-02T15:00:00Z", endsAt: "2099-01-02T16:30:00Z", minutes: 90, capacity: 2, claimed: 0 },
          { id: 12, name: "下午", startsAt: "2099-01-02T18:00:00Z", endsAt: "2099-01-02T19:00:00Z", minutes: 60, capacity: 2, claimed: 2 },
        ],
      },
      expiresAt: form.expiresAt,
    };
    const fetch = vi.fn().mockImplementation(async (_url: string, init?: RequestInit) => ({
      ok: true,
      json: async () => (init?.method === "POST" ? { id: 43, status: "pending" } : positionForm),
    }));
    vi.stubGlobal("fetch", fetch);
    const client = mount();
    await screen.findByRole("heading", { name: "填写参与信息" });
    expect(screen.queryByLabelText("申请时长（小时）")).not.toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /下午/ })).toBeDisabled();
    fireEvent.change(screen.getByLabelText("姓名"), { target: { value: "岗位学生" } });
    fireEvent.change(screen.getByLabelText("手机号"), { target: { value: "13800138000" } });
    fireEvent.change(screen.getByLabelText("学号"), { target: { value: "20240001" } });
    fireEvent.change(screen.getByLabelText("义工号"), { target: { value: "20240002" } });
    fireEvent.click(screen.getByRole("radio", { name: /上午/ }));
    fireEvent.click(screen.getByRole("button", { name: "签名并提交" }));
    fireEvent.click(screen.getByRole("button", { name: "确认签名并提交" }));
    await screen.findByRole("heading", { name: "已提交，等待教师确认" });
    const request = fetch.mock.calls.find((args) => args[1]?.method === "POST")?.[1];
    expect(JSON.parse(request?.body as string)).toMatchObject({ positionId: 11, minutes: 90 });
    client.clear();
  });
});
