export function formatHourTenths(tenths: number): string {
  return `${(Math.round(tenths) / 10).toFixed(1)} 小时`;
}

export function formatVolunteerMinutes(minutes: number): string {
  return formatHourTenths(Math.round(minutes / 6));
}
