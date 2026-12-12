import VolunteerDateInput from "@/components/VolunteerDateInput";

export default function VolunteerMonthPicker({
  id,
  name,
  value,
  onValueChange,
}: {
  id: string;
  name?: string;
  value: string;
  onValueChange: (value: string) => void;
}) {
  if (!/^[0-9]{4}-(0[1-9]|1[0-2])$/.test(value) || Number(value.slice(0, 4)) < 1) {
    throw new Error("VolunteerMonthPicker requires a valid YYYY-MM value.");
  }
  return <VolunteerDateInput type="month" id={id} name={name} value={value} onValueChange={onValueChange} />;
}
