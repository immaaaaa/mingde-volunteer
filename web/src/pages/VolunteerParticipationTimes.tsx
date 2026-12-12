import VolunteerDateInput from "@/components/VolunteerDateInput";
import { localVolunteerTime, volunteerCheckout, volunteerDuration, volunteerTimeStep } from "@/lib/volunteer-time";

export interface ParticipationTimes {
  checkIn: string;
  checkOut: string;
  hours: string;
}

export function participationDefaults(startsAt: string, minutes: number, requiresActualTimes = false): ParticipationTimes {
  if (requiresActualTimes) return { checkIn: "", checkOut: "", hours: String(minutes / 60) };
  const checkIn = localVolunteerTime(startsAt);
  const hours = String(minutes / 60);
  return { checkIn, hours, checkOut: volunteerCheckout(checkIn, hours) };
}

export default function VolunteerParticipationTimes({
  value,
  onChange,
  hoursLabel = "申请时长（小时）",
  disabled = false,
}: {
  value: ParticipationTimes;
  onChange: (value: ParticipationTimes) => void;
  hoursLabel?: string;
  disabled?: boolean;
}) {
  return (
    <div className="school-review-time-grid">
      <label>
        签到时间（北京时间）
        <VolunteerDateInput
          type="datetime-local"
          required
          disabled={disabled}
          step={volunteerTimeStep(value.checkIn)}
          value={value.checkIn}
          onValueChange={(nextValue) => onChange({ ...value, checkIn: nextValue, checkOut: volunteerCheckout(nextValue, value.hours) })}
        />
      </label>
      <label>
        {hoursLabel}
        <input
          type="number"
          min={1 / 60}
          max={24}
          step="any"
          required
          disabled={disabled}
          value={value.hours}
          onChange={(event) =>
            onChange({ ...value, hours: event.target.value, checkOut: volunteerCheckout(value.checkIn, event.target.value) })
          }
        />
      </label>
      <label>
        签退时间（北京时间）
        <VolunteerDateInput
          type="datetime-local"
          required
          disabled={disabled}
          step={volunteerTimeStep(value.checkOut)}
          value={value.checkOut}
          onValueChange={(nextValue) => onChange({ ...value, checkOut: nextValue, hours: volunteerDuration(value.checkIn, nextValue) })}
        />
      </label>
    </div>
  );
}
