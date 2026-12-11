import { Select } from "@usememos/ui";
import { Children, isValidElement, type ReactNode, useLayoutEffect, useRef } from "react";
import "./volunteer-effects/GlideSelect.css";

interface OptionProps {
  value?: string | number;
  disabled?: boolean;
  children: ReactNode;
}

interface VolunteerSelectProps {
  children: ReactNode;
  value?: string | number;
  defaultValue?: string | number;
  onValueChange: (value: string) => void;
  id?: string;
  name?: string;
  required?: boolean;
  disabled?: boolean;
  "aria-label"?: string;
}

interface SelectOption {
  value: string;
  label: string;
  disabled?: boolean;
}

function GlideOptions({ options }: { options: SelectOption[] }) {
  const listRef = useRef<HTMLDivElement>(null);
  const pillRef = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => {
    const list = listRef.current;
    const pill = pillRef.current;
    if (!list || !pill) return;
    const update = () => {
      let row = list.querySelector<HTMLElement>("[data-highlighted]");
      if (!row) row = list.querySelector<HTMLElement>("[data-selected]");
      if (!row) {
        pill.style.opacity = "0";
        return;
      }
      pill.style.height = `${row.getBoundingClientRect().height}px`;
      pill.style.transform = `translateY(${row.getBoundingClientRect().top - list.getBoundingClientRect().top}px)`;
      pill.style.opacity = "1";
    };
    update();
    const frame = requestAnimationFrame(() => {
      pill.dataset.ready = "";
    });
    const observer = new MutationObserver(update);
    observer.observe(list, { subtree: true, childList: true, attributes: true, attributeFilter: ["data-highlighted", "data-selected"] });
    const resize = new ResizeObserver(update);
    resize.observe(list);
    return () => {
      cancelAnimationFrame(frame);
      observer.disconnect();
      resize.disconnect();
    };
  }, []);

  return (
    <div className="school-glide-list" ref={listRef}>
      <span ref={pillRef} className="school-glide-pill" aria-hidden="true" />
      {options.map((option) => (
        <Select.Item key={option.value} value={option.value} label={option.label} disabled={option.disabled}>
          {option.label}
        </Select.Item>
      ))}
    </div>
  );
}

/** Glide Select's moving pill, with Base UI handling selection, focus, forms and portals. */
export default function VolunteerSelect({ children, value, defaultValue, onValueChange, ...props }: VolunteerSelectProps) {
  const options = Children.toArray(children).map((child) => {
    if (!isValidElement<OptionProps>(child) || child.type !== "option") throw new Error("VolunteerSelect requires option children.");
    const label = Children.toArray(child.props.children).join("");
    return {
      value: child.props.value === undefined ? label : String(child.props.value),
      label,
      disabled: child.props.disabled,
    };
  });

  return (
    <Select.Root
      items={options}
      value={value === undefined ? undefined : String(value)}
      defaultValue={defaultValue === undefined ? undefined : String(defaultValue)}
      onValueChange={(next) => {
        if (next !== null) onValueChange(next);
      }}
      name={props.name}
      required={props.required}
      disabled={props.disabled}
    >
      <Select.Trigger id={props.id} aria-label={props["aria-label"]} className="school-glide-select">
        <Select.Value />
      </Select.Trigger>
      <Select.Popup className="school-glide-popup" align="start" alignItemWithTrigger={false}>
        <GlideOptions options={options} />
      </Select.Popup>
    </Select.Root>
  );
}
