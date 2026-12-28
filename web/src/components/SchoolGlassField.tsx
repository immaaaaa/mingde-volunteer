import type { ReactNode } from "react";

/** Shared surface for search and date controls. */
export function SchoolGlassField({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <div data-glass-host className={`school-glass-field ${className}`}>
      {children}
    </div>
  );
}
