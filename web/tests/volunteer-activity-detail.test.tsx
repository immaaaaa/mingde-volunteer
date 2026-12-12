import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { schoolFetch } from "@/lib/volunteer-http";
import VolunteerActivityDetail from "@/pages/VolunteerActivityDetail";

vi.mock("@/lib/volunteer-http", () => ({ schoolFetch: vi.fn() }));
const management = vi.hoisted(() => ({ role: "teacher", task: { id: 12, title: "值班活动", canEdit: true, hidden: false } }));
vi.mock("@/hooks/useVolunteerDashboard", () => ({
  useVolunteerDashboard: () => ({ data: { role: management.role, tasks: [management.task] } }),
  useVolunteerHoursRecords: () => ({ data: { records: [] } }),
}));
vi.mock("@/pages/VolunteerTaskComposer", () => ({
  default: ({ onClose }: { onClose: () => void }) => (
    <div>
      修改活动表单
      <button type="button" onClick={onClose}>
        取消修改
      </button>
    </div>
  ),
}));
vi.mock("@/pages/VolunteerDirectHours", () => ({
  default: ({ fixedTaskId, delegated }: { fixedTaskId: number; delegated: boolean }) => (
    <p>
      <span>固定活动 {fixedTaskId}</span>
      <span>委托 {String(delegated)}</span>
    </p>
  ),
}));

const participant = {
  id: 1,
  kind: "invitation",
  studentId: 0,
  name: "填写学生",
  studentNumber: "0001",
  volunteerNumber: "0002",
  phone: "13800138000",
  checkIn: "2099-01-02T00:00:00Z",
  checkOut: "2099-01-02T01:00:00Z",
  minutes: 60,
  status: "pending",
  hasSignature: true,
  canReview: true,
  canEdit: true,
  identityConflict: false,
  match: { id: 9, name: "系统学生", studentNumber: "0001", volunteerNumber: "0002" },
};
const detail = {
  activity: {
    id: 12,
    title: "值班活动",
    description: "值班说明",
    location: "书院",
    teacherName: "老师",
    startsAt: "2099-01-02T00:00:00Z",
    estimatedMinutes: 60,
    allowRepeat: false,
  },
  records: [participant],
  canViewRoster: true,
  canAdd: true,
  canInvite: true,
};
function mount() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={["/activities/12"]}>
        <Routes>
          <Route path="/activities/:id" element={<VolunteerActivityDetail />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return client;
}
beforeEach(() => {
  vi.stubGlobal("matchMedia", () => Object.assign(new EventTarget(), { matches: false }));
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
  management.role = "teacher";
  management.task.canEdit = true;
  management.task.hidden = false;
  detail.canInvite = true;
  delete (detail.activity as typeof detail.activity & { positionsEnabled?: boolean }).positionsEnabled;
  Element.prototype.scrollIntoView = vi.fn();
  vi.mocked(schoolFetch).mockImplementation(async () => ({ json: async () => detail }) as Response);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("activity participants", () => {
  it("opens the selected student among namesakes and returns to the roster", async () => {
    const records = [11, 12].map((studentId) => ({
      ...participant,
      id: studentId,
      studentId,
      studentNumber: String(studentId),
      kind: "enrollment",
      status: "approved",
    }));
    vi.mocked(schoolFetch).mockResolvedValue({ json: async () => ({ ...detail, records }) } as Response);
    mount();
    const names = await screen.findAllByRole("button", { name: participant.name });
    fireEvent.click(names[1]);
    expect(screen.getByText(/学号 12/)).toBeTruthy();
    expect(screen.queryByText(/学号 11/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "返回活动详情" }));
    expect(screen.getAllByRole("button", { name: participant.name })).toHaveLength(2);
  });

  it("does not link an unconfirmed invitation to a suggested student", async () => {
    mount();
    await screen.findByText(participant.name);
    expect(screen.queryByRole("button", { name: participant.name })).toBeNull();
  });

  it("opens activity editing and uses the same visibility operation as the task square", async () => {
    const client = mount();
    fireEvent.click(await screen.findByRole("button", { name: "隐藏" }));
    await waitFor(() =>
      expect(schoolFetch).toHaveBeenCalledWith("tasks/12/visibility", { method: "PUT", body: JSON.stringify({ hidden: true }) }),
    );
    fireEvent.click(screen.getByRole("button", { name: "修改" }));
    expect(screen.getByText("修改活动表单")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "取消修改" }));
    expect(screen.getByRole("heading", { name: "活动信息" })).toBeInTheDocument();
    client.clear();
  });
  it("requires confirmation before deleting an activity", async () => {
    const client = mount();
    fireEvent.click(await screen.findByRole("button", { name: "删除" }));
    expect(vi.mocked(schoolFetch).mock.calls.some(([, init]) => init?.method === "DELETE")).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "确认删除" }));
    await waitFor(() => expect(schoolFetch).toHaveBeenCalledWith("tasks/12", { method: "DELETE" }));
    client.clear();
  });
  it("deletes one participant record after confirmation", async () => {
    const client = mount();
    fireEvent.click(await screen.findByRole("button", { name: "删除参与记录" }));
    expect(vi.mocked(schoolFetch).mock.calls.some(([, init]) => init?.method === "DELETE")).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "确认删除" }));
    await waitFor(() => expect(schoolFetch).toHaveBeenCalledWith("activities/12/participants/invitation/1", { method: "DELETE" }));
    client.clear();
  });
  it("edits attendance with linked duration without approving the record", async () => {
    const client = mount();
    fireEvent.click(await screen.findByRole("button", { name: "编辑" }));
    fireEvent.change(screen.getByLabelText("工时（小时）"), { target: { value: "2.5" } });
    expect(screen.getByLabelText("签退时间（北京时间）")).toHaveValue("2099-01-02T10:30");
    fireEvent.change(screen.getByLabelText("签到时间（北京时间）"), { target: { value: "2099-01-02T23:05" } });
    expect(screen.getByLabelText("签退时间（北京时间）")).toHaveValue("2099-01-03T01:35");
    fireEvent.change(screen.getByLabelText("签退时间（北京时间）"), { target: { value: "2099-01-03T01:40" } });
    expect(Number((screen.getByLabelText("工时（小时）") as HTMLInputElement).value) * 60).toBeCloseTo(155);
    fireEvent.click(screen.getByRole("button", { name: "保存修改" }));
    await waitFor(() =>
      expect(schoolFetch).toHaveBeenCalledWith("activities/12/participants/invitation/1/times", expect.objectContaining({ method: "PUT" })),
    );
    const request = vi.mocked(schoolFetch).mock.calls.find((args) => args[1]?.method === "PUT")?.[1];
    expect(JSON.parse(request?.body as string)).toMatchObject({
      minutes: 155,
      expectedMinutes: 60,
      expectedStatus: "pending",
      checkOut: "2099-01-02T17:40:00.000Z",
    });
    client.clear();
  });
  it("opens the fixed-activity entry from the bottom button", async () => {
    const client = mount();
    fireEvent.click(await screen.findByRole("button", { name: "直接录入" }));
    expect(screen.getByText("固定活动 12")).toBeInTheDocument();
    expect(Element.prototype.scrollIntoView).toHaveBeenCalled();
    client.clear();
  });
  it("batch approves eligible requests and leaves identity matches for confirmation", async () => {
    vi.mocked(schoolFetch).mockImplementation(
      async () =>
        ({
          json: async () => ({ ...detail, records: [participant, { ...participant, id: 2, name: "新参与者", match: undefined }] }),
        }) as Response,
    );
    const client = mount();
    fireEvent.click(await screen.findByRole("button", { name: "一键批准" }));
    await waitFor(() =>
      expect(schoolFetch).toHaveBeenCalledWith("activities/12/submissions/2/review", expect.objectContaining({ method: "POST" })),
    );
    expect(
      vi.mocked(schoolFetch).mock.calls.some(([path, init]) => path === "activities/12/submissions/1/review" && init?.method === "POST"),
    ).toBe(false);
    await screen.findByText(/已批准 1 条/);
    client.clear();
  });
  it("requires explicit identity confirmation before approval", async () => {
    const client = mount();
    fireEvent.click(await screen.findByRole("button", { name: "审核记录" }));
    const approve = screen.getByRole("button", { name: "批准" });
    expect(approve).toBeDisabled();
    fireEvent.click(screen.getByRole("checkbox", { name: /确认关联已有档案/ }));
    expect(approve).toBeEnabled();
    fireEvent.click(approve);
    await waitFor(() =>
      expect(schoolFetch).toHaveBeenCalledWith("activities/12/submissions/1/review", expect.objectContaining({ method: "POST" })),
    );
    const request = vi.mocked(schoolFetch).mock.calls.find((args) => args[1]?.method === "POST")?.[1];
    expect(JSON.parse(request?.body as string)).toMatchObject({ studentId: 9, approve: true, minutes: 60 });
    client.clear();
  });
  it("keeps manager entry undelegated for position activities", async () => {
    detail.canInvite = false;
    Object.assign(detail.activity, { positionsEnabled: true });
    const client = mount();
    fireEvent.click(await screen.findByRole("button", { name: "直接录入" }));
    expect(screen.getByText("固定活动 12")).toBeInTheDocument();
    expect(screen.getByText("委托 false")).toBeInTheDocument();
    client.clear();
  });
  it("shows position guidance when inviting for a position activity", async () => {
    Object.assign(detail.activity, { positionsEnabled: true });
    const client = mount();
    fireEvent.click(await screen.findByRole("button", { name: "直接录入" }));
    fireEvent.click(screen.getByRole("button", { name: "其他人员 · 邀请填写" }));
    expect(screen.getByText(/邀请填写时需选择岗位/)).toBeInTheDocument();
    client.clear();
  });
  it("offers a fixed activity entry and invite form to managers", async () => {
    const client = mount();
    fireEvent.click(await screen.findByRole("button", { name: "直接录入" }));
    expect(screen.getByText("固定活动 12")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "其他人员 · 邀请填写" }));
    expect(screen.getByLabelText("链接截止时间（北京时间）")).toBeRequired();
    client.clear();
  });
  it("does not show roster or add controls to ordinary students", async () => {
    management.role = "student";
    management.task.canEdit = false;
    vi.mocked(schoolFetch).mockResolvedValue({
      json: async () => ({ ...detail, records: [], canViewRoster: false, canAdd: false, canInvite: false }),
    } as Response);
    const client = mount();
    await screen.findByRole("heading", { name: "我的参与记录" });
    expect(screen.queryByRole("button", { name: "添加参与人员" })).not.toBeInTheDocument();
    expect(screen.queryByText("13800138000")).not.toBeInTheDocument();
    for (const name of ["隐藏", "修改", "删除"]) expect(screen.queryByRole("button", { name })).not.toBeInTheDocument();
    client.clear();
  });
});
