import { Table } from "@usememos/ui";
import { useState } from "react";
import { SchoolGlass } from "@/components/SchoolGlass";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { getErrorMessage } from "@/lib/error";
import type { VolunteerAction } from "@/lib/volunteer-http";
import { localVolunteerTime } from "@/lib/volunteer-time";
import { VolunteerActivityReview } from "./VolunteerActivityDetail";
import type { ActivityDetail, ActivityParticipant } from "./VolunteerActivityTypes";

export default function VolunteerInvitationReviews({
  activities,
  error,
  run,
}: {
  activities: ActivityDetail[];
  error: Error | null;
  run: VolunteerAction;
}) {
  const [reviewing, setReviewing] = useState<{ activityId: number; record: ActivityParticipant }>();
  return (
    <>
      {error && <p role="alert">{getErrorMessage(error)}</p>}
      {activities.map(({ activity, records }) => (
        <section className="school-card school-form" key={activity.id} data-glass-host>
          <SchoolGlass />
          <h2>
            <a href={`/activities/${activity.id}`}>{activity.title}</a> · 其他人员申请（{records.length}）
          </h2>
          <Table.Root>
            <Table.Header>
              <Table.Row>
                {["姓名", "学号", "义工号", "签到—签退", "申请工时", "手机号", "操作"].map((label) => (
                  <Table.Head key={label}>{label}</Table.Head>
                ))}
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {records.map((record) => (
                <Table.Row key={record.id}>
                  <Table.Cell>{record.name}</Table.Cell>
                  <Table.Cell>{record.studentNumber}</Table.Cell>
                  <Table.Cell>{record.volunteerNumber}</Table.Cell>
                  <Table.Cell>
                    {localVolunteerTime(record.checkIn).replace("T", " ")}—{localVolunteerTime(record.checkOut).replace("T", " ")}
                  </Table.Cell>
                  <Table.Cell>{(record.minutes / 60).toFixed(1)} 小时</Table.Cell>
                  <Table.Cell>{record.phone}</Table.Cell>
                  <Table.Cell>
                    <SchoolGlassButton onClick={() => setReviewing({ activityId: activity.id, record })}>审核记录</SchoolGlassButton>
                  </Table.Cell>
                </Table.Row>
              ))}
            </Table.Body>
          </Table.Root>
        </section>
      ))}
      {reviewing && <VolunteerActivityReview {...reviewing} run={run} onClose={() => setReviewing(undefined)} />}
    </>
  );
}
