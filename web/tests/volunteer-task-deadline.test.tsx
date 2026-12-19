import { create } from "@bufbuild/protobuf";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { schoolFetch } from "@/lib/volunteer-http";
import VolunteerTaskComposer from "@/pages/VolunteerTaskComposer";
import { VolunteerTaskSchema } from "@/types/proto/api/volunteer_service_pb";

vi.mock("@/hooks/useVolunteerDashboard", () => ({ useVolunteerReviewerCandidates: () => ({ data: { students: [] } }) }));
vi.mock("@/lib/volunteer-http", () => ({ schoolFetch: vi.fn(async () => ({})) }));
vi.mock("@/components/MemoEditor/edit/hooks/useAudioRecorder", () => ({
  useAudioRecorder: () => ({ isBusy: false, state: "idle" }),
}));
vi.mock("@/components/MemoEditor/edit/components/AudioRecorderPanel", () => ({ AudioRecorderPanel: () => null }));
vi.mock("@/pages/VolunteerTaskMedia", () => ({ TaskFilePreview: () => null, TaskLocationPicker: () => null }));

describe("volunteer task deadline", () => {
  it("keeps ordinary activities as default and exposes a period for repeat participation", () => {
    const clock = vi.spyOn(Date, "now").mockReturnValue(Date.parse("2028-01-31T16:00:00Z"));
    render(<VolunteerTaskComposer run={vi.fn()} />);
    fireEvent.focus(screen.getByPlaceholderText("写下要发布的任务…"));
    const toggle = screen.getByRole("checkbox", { name: "允许重复参与（长期活动）" }) as HTMLInputElement;
    expect(toggle.checked).toBe(false);
    expect(screen.queryByLabelText("可参与开始日期")).toBeNull();
    fireEvent.change(screen.getByLabelText("活动时间（北京时间）"), { target: { value: "2099-11-01T09:00" } });
    fireEvent.click(toggle);
    expect((screen.getByLabelText("可参与开始日期") as HTMLInputElement).value).toBe("2028-02-01");
    expect((screen.getByLabelText("可参与结束日期") as HTMLInputElement).value).toBe("2028-02-29");
    expect((screen.getByLabelText("可参与结束日期") as HTMLInputElement).required).toBe(true);
    expect(screen.queryByLabelText("活动时间（北京时间）")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("签退时间（北京时间）")).not.toBeInTheDocument();
    expect(screen.getByLabelText("每次参考工时（小时）")).toBeRequired();
    const deadline = screen.getByLabelText("登记截止（北京时间）");
    expect(deadline).toHaveValue("2028-02-29T23:59");
    fireEvent.change(screen.getByLabelText("可参与结束日期"), { target: { value: "2028-03-12" } });
    expect(deadline).toHaveValue("2028-03-12T23:59");
    expect(deadline).toBeValid();
    clock.mockRestore();
  });

  it("saves a repeat activity without a fixed time and keeps an independently edited deadline", async () => {
    const task = create(VolunteerTaskSchema, {
      id: 3,
      title: "长期值班",
      description: "每次登记实际时间",
      location: "书院",
      startsAt: "2020-01-01T01:00:00Z",
      deadline: "2099-01-31T15:55:00Z",
      allowRepeat: true,
      participationStart: "2099-01-01",
      participationEnd: "2099-01-31",
      capacity: 10,
      estimatedMinutes: 60,
    });
    render(
      <VolunteerTaskComposer
        task={task}
        run={async (operation) => {
          await operation();
        }}
      />,
    );
    fireEvent.change(screen.getByLabelText("登记截止（北京时间）"), { target: { value: "2099-02-02T18:00" } });
    fireEvent.change(screen.getByLabelText("可参与结束日期"), { target: { value: "2099-02-28" } });
    expect(screen.getByLabelText("登记截止（北京时间）")).toHaveValue("2099-02-02T18:00");
    fireEvent.submit(screen.getByRole("form", { name: "修改任务" }));
    await waitFor(() => expect(schoolFetch).toHaveBeenCalled());
    const body = vi.mocked(schoolFetch).mock.calls[0][1]?.body as FormData;
    expect(JSON.parse(String(body.get("task")))).toMatchObject({
      startsAt: "",
      allowRepeat: true,
      participationStart: "2099-01-01",
      participationEnd: "2099-02-28",
      deadline: "2099-02-02T10:00:00.000Z",
    });
  });
  it("follows new activity times until the deadline is edited", () => {
    render(<VolunteerTaskComposer run={vi.fn()} />);
    fireEvent.focus(screen.getByPlaceholderText("写下要发布的任务…"));
    const start = screen.getByLabelText("活动时间（北京时间）") as HTMLInputElement;
    const deadline = screen.getByLabelText("报名截止（北京时间）") as HTMLInputElement;
    fireEvent.change(start, { target: { value: "2027-01-10T14:00" } });
    expect(deadline.value).toBe("2027-01-10T14:00");
    fireEvent.change(deadline, { target: { value: "2027-01-10T12:00" } });
    fireEvent.change(start, { target: { value: "2027-01-10T15:00" } });
    expect(deadline.value).toBe("2027-01-10T12:00");
  });

  it("preserves the deadline of an existing task", () => {
    const task = create(VolunteerTaskSchema, { startsAt: "2027-01-10T06:00:00Z", deadline: "2027-01-10T06:00:00Z" });
    render(<VolunteerTaskComposer run={vi.fn()} task={task} />);
    const start = screen.getByLabelText("活动时间（北京时间）") as HTMLInputElement;
    const deadline = screen.getByLabelText("报名截止（北京时间）") as HTMLInputElement;
    fireEvent.change(start, { target: { value: "2027-01-10T15:00" } });
    expect(deadline.value).toBe("2027-01-10T14:00");
  });
});

it("warns immediately about duplicate position names without renaming them", () => {
  render(<VolunteerTaskComposer run={vi.fn()} />);
  fireEvent.focus(screen.getByPlaceholderText("写下要发布的任务…"));
  fireEvent.click(screen.getByRole("checkbox", { name: /允许重复参与/ }));
  fireEvent.click(screen.getByRole("checkbox", { name: /开启岗位分配/ }));
  expect(screen.queryByText("添加时段")).toBeNull();
  fireEvent.click(screen.getByText("添加岗位"));
  const [a, b] = screen.getAllByPlaceholderText("如：上午引导");
  fireEvent.change(a, { target: { value: "引导" } });
  fireEvent.change(b, { target: { value: " 引导 " } });
  expect(screen.getAllByText("请检查相同的岗位名称，必要时用时间重命名")).toHaveLength(2);
  fireEvent.change(b, { target: { value: "引导 14:00" } });
  expect(screen.queryByText("请检查相同的岗位名称，必要时用时间重命名")).toBeNull();
});
