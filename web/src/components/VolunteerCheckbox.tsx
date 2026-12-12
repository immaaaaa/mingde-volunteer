import type { ComponentProps } from "react";

export default function VolunteerCheckbox(props: Omit<ComponentProps<"input">, "type">) {
  return (
    <span className="school-check">
      <input {...props} type="checkbox" />
      <svg aria-hidden="true" viewBox="0 0 32 32" fill="none" stroke="currentColor" strokeLinecap="round" strokeLinejoin="round">
        <path d="M25 16v7a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2V9a2 2 0 0 1 2-2h7" />
        <path className="school-check-corner" d="M16 7h7a2 2 0 0 1 2 2v7" />
        <path className="school-check-short" d="M13 15l3 3" />
        <path className="school-check-long" d="M16 18 27 7" />
      </svg>
    </span>
  );
}
