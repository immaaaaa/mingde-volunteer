import VolunteerDateInput from "@/components/VolunteerDateInput";

export default function VolunteerYearPicker({
  id,
  value,
  onValueChange,
}: {
  id: string;
  value: string;
  onValueChange: (value: string) => void;
}) {
  if (!/^[1-9][0-9]{0,3}$/.test(value)) throw new Error("VolunteerYearPicker requires a year from 1 to 9999.");
  return <VolunteerDateInput type="year" id={id} value={value} onValueChange={onValueChange} />;
}
