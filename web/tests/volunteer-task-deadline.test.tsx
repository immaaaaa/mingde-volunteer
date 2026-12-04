import { create } from "@bufbuild/protobuf";
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import VolunteerTaskComposer from "@/pages/VolunteerTaskComposer";
import { VolunteerTaskSchema } from "@/types/proto/api/volunteer_service_pb";

vi.mock("@/hooks/useVolunteerDashboard", () => ({ useVolunteerReviewerCandidates: () => ({ data: { students: [] } }) }));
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
    clock.mockRestore();
  });
  it("follows new activity times until edited and can resume following", () => {
    render(<VolunteerTaskComposer run={vi.fn()} />);
    fireEvent.focus(screen.getByPlaceholderText("写下要发布的任务…"));
    const start = screen.getByLabelText("活动时间（北京时间）") as HTMLInputElement;
    const deadline = screen.getByLabelText("报名截止（北京时间）") as HTMLInputElement;
    fireEvent.change(start, { target: { value: "2027-01-10T14:00" } });
    expect(deadline.value).toBe("2027-01-10T14:00");
    fireEvent.change(deadline, { target: { value: "2027-01-10T12:00" } });
    fireEvent.change(start, { target: { value: "2027-01-10T15:00" } });
    expect(deadline.value).toBe("2027-01-10T12:00");
    fireEvent.click(screen.getByRole("button", { name: "延用活动时间" }));
    fireEvent.change(start, { target: { value: "2027-01-10T16:00" } });
    expect(deadline.value).toBe("2027-01-10T16:00");
  });

  it("preserves the deadline of an existing task until following is enabled", () => {
    const task = create(VolunteerTaskSchema, { startsAt: "2027-01-10T06:00:00Z", deadline: "2027-01-10T06:00:00Z" });
    render(<VolunteerTaskComposer run={vi.fn()} task={task} />);
    const start = screen.getByLabelText("活动时间（北京时间）") as HTMLInputElement;
    const deadline = screen.getByLabelText("报名截止（北京时间）") as HTMLInputElement;
    fireEvent.change(start, { target: { value: "2027-01-10T15:00" } });
    expect(deadline.value).toBe("2027-01-10T14:00");
    fireEvent.click(screen.getByRole("button", { name: "延用活动时间" }));
    expect(deadline.value).toBe("2027-01-10T15:00");
  });
});
