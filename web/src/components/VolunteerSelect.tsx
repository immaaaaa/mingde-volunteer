import { Select as BaseSelect } from "@base-ui/react/select";
import { Check as CheckIcon, ChevronDown as ChevronDownIcon } from "lucide-react";
import { Children, isValidElement, type ReactNode } from "react";
import "./volunteer-effects/GlideSelect.css";
import "./volunteer-effects/GlassSelect.css";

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
  className?: string;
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

export default function VolunteerSelect({ children, value, defaultValue, onValueChange, ...props }: VolunteerSelectProps) {
  const options: SelectOption[] = Children.toArray(children).map((child) => {
    if (!isValidElement<OptionProps>(child) || child.type !== "option") throw new Error("VolunteerSelect requires option children.");
    const label = Children.toArray(child.props.children).join("");
    return {
      value: child.props.value === undefined ? label : String(child.props.value),
      label,
      disabled: child.props.disabled,
    };
  });

  return (
    <BaseSelect.Root
      items={options}
      value={value === undefined ? undefined : String(value)}
      defaultValue={defaultValue === undefined ? undefined : String(defaultValue)}
      onValueChange={(next) => {
        if (next !== null) onValueChange(String(next));
      }}
      name={props.name}
      required={props.required}
      disabled={props.disabled}
    >
      <BaseSelect.Trigger
        id={props.id}
        aria-label={props["aria-label"]}
        data-glass-host=""
        className={`mu-select-trigger school-glide-select school-glass-select ${props.className ?? ""}`}
      >
        <BaseSelect.Value className="mu-select-value" />
        <BaseSelect.Icon className="mu-select-icon">
          <ChevronDownIcon aria-hidden="true" />
        </BaseSelect.Icon>
      </BaseSelect.Trigger>
      <BaseSelect.Portal>
        <BaseSelect.Positioner sideOffset={10} align="start" alignItemWithTrigger={false} className="mu-positioner mu-select-positioner">
          <BaseSelect.Popup className="mu-popup school-glide-popup">
            <BaseSelect.List className="mu-select-list">
              {options.map((option) => (
                <BaseSelect.Item
                  key={option.value}
                  value={option.value}
                  label={option.label}
                  disabled={option.disabled}
                  className="mu-select-item"
                >
                  <BaseSelect.ItemText className="mu-select-item-text">{option.label}</BaseSelect.ItemText>
                  <span className="mu-select-indicator">
                    <BaseSelect.ItemIndicator render={<CheckIcon aria-hidden="true" />} />
                  </span>
                </BaseSelect.Item>
              ))}
            </BaseSelect.List>
          </BaseSelect.Popup>
        </BaseSelect.Positioner>
      </BaseSelect.Portal>
    </BaseSelect.Root>
  );
}
