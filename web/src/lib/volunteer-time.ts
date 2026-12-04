export function localVolunteerTime(value: string) {
  return new Date(Date.parse(value) + 8 * 3600000).toISOString().slice(0, 16);
}

export function volunteerCheckout(start: string, hours: string) {
  const stamp = Date.parse(`${start}+08:00`);
  const minutes = Math.round(Number(hours) * 60);
  if (!Number.isFinite(stamp) || !Number.isFinite(minutes) || minutes < 1 || minutes > 1440) return "";
  return localVolunteerTime(new Date(stamp + minutes * 60000).toISOString());
}

export function volunteerDuration(start: string, end: string) {
  const minutes = Math.round((Date.parse(`${end}+08:00`) - Date.parse(`${start}+08:00`)) / 60000);
  return Number.isFinite(minutes) && minutes > 0 && minutes <= 1440 ? String(Number((minutes / 60).toFixed(6))) : "";
}

// Keep five-minute picker increments where possible without rejecting calculated minutes.
export function volunteerTimeStep(value: string) {
  const minute = Number(value.slice(-2));
  return Number.isFinite(minute) && minute % 5 !== 0 ? 60 : 300;
}
