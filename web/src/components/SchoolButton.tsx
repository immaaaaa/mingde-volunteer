import { Button } from "@usememos/ui";
import type { ComponentProps } from "react";

import { cn } from "@/lib/utils";

/** School button: the design system's button without the liquid-glass layer. */
export function SchoolButton({ children, className, variant, ...rest }: ComponentProps<typeof Button>) {
  const strong = variant === "primary" || variant === "danger";
  return (
    <Button variant={variant} className={cn(strong && "font-semibold", className)} {...rest}>
      {children}
    </Button>
  );
}
