import { create } from "@bufbuild/protobuf";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { volunteerServiceClient } from "@/connect";
import VolunteerParticipationDialog from "@/pages/VolunteerParticipationDialog";
import { VolunteerTaskSchema } from "@/types/proto/api/volunteer_service_pb";

vi.mock("@/connect", () => ({ volunteerServiceClient: { claimTask: vi.fn(async () => ({})) } }));
vi.mock("@/pages/VolunteerSignatureDialog", () => ({
  default: ({ onConfirm }: { onConfirm: (signature: Uint8Array) => void }) => (
    <button type="button" onClick={() => onConfirm(new Uint8Array([1]))}>
      确认签名
    </button>
  ),
}));

const task = create(VolunteerTaskSchema, {
  id: 1,
  title: "长期服务",
  startsAt: "2030-01-01T00:00:00Z",
  allowRepeat: true,
  participationStart: "2030-05-01",
  participationEnd: "2030-05-31",
  estimatedMinutes: 60,
});

describe("repeat participation times", () => {
  it("uses today's Beijing date inside the range and waits for an actual start time", async () => {
    vi.spyOn(Date, "now").mockReturnValue(Date.parse("2030-05-09T17:00:00Z"));
    const close = vi.fn();
    render(
      <VolunteerParticipationDialog
        task={task}
        onClose={close}
        run={async (operation) => {
          await operation();
        }}
      />,
    );
    expect(screen.getByLabelText("参与日期（北京时间）")).toHaveValue("2030-05-10");
    expect(screen.getByLabelText("签到时间")).toHaveValue("");
    expect(screen.getByLabelText("签退时间")).toHaveValue("");
    expect(screen.getByLabelText("签到时间")).toBeRequired();
    fireEvent.change(screen.getByLabelText("签到时间"), { target: { value: "23:00" } });
    expect(screen.getByLabelText("签退时间")).toHaveValue("2030-05-11T00:00");
    fireEvent.change(screen.getByLabelText("签退时间"), { target: { value: "2030-05-11T01:05" } });
    expect(Number((screen.getByLabelText("工时（小时）") as HTMLInputElement).value) * 60).toBeCloseTo(125);
    fireEvent.click(screen.getByRole("button", { name: "下一步：签名" }));
    fireEvent.click(screen.getByRole("button", { name: "确认签名" }));
    await waitFor(() => expect(volunteerServiceClient.claimTask).toHaveBeenCalled());
    expect(vi.mocked(volunteerServiceClient.claimTask).mock.calls[0][0]).toMatchObject({
      taskId: 1,
      checkIn: "2030-05-10T15:00:00.000Z",
      checkOut: "2030-05-10T17:05:00.000Z",
    });
    expect(close).toHaveBeenCalled();
  });

  it("leaves the date empty outside the range and rejects dates outside it", () => {
    vi.spyOn(Date, "now").mockReturnValue(Date.parse("2030-06-01T00:00:00Z"));
    render(<VolunteerParticipationDialog task={task} run={vi.fn()} onClose={vi.fn()} />);
    expect(screen.getByLabelText("参与日期（北京时间）")).toHaveValue("");
    fireEvent.change(screen.getByLabelText("参与日期（北京时间）"), { target: { value: "2030-06-01" } });
    fireEvent.change(screen.getByLabelText("签到时间"), { target: { value: "09:00" } });
    fireEvent.submit(screen.getByRole("button", { name: "下一步：签名" }).closest("form")!);
    expect(screen.getByRole("alert")).toHaveTextContent("请选择可参与日期范围内的时间");
    expect(screen.queryByRole("button", { name: "确认签名" })).not.toBeInTheDocument();
  });
});
