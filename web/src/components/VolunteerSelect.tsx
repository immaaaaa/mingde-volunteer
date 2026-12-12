import { Select as BaseSelect } from "@base-ui/react/select";
import { Check as CheckIcon, ChevronDown as ChevronDownIcon } from "lucide-react";
import { Children, type CSSProperties, isValidElement, type ReactNode, useState } from "react";
import { GlassPopupAnchor, GlassPopupSurface, useGlassPopup } from "@/components/liquid-glass/glass-popup";
import { SchoolGlass } from "@/components/SchoolGlass";
import { FIELD_OPTICS, FIELD_TINT } from "@/components/school-field-glass";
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

/**
 * A select of liquid glass: the list swells out of the trigger as one body with it, holds on by a
 * neck that thins and snaps, and its options arrive one after another (GlassPopup, the kit's own
 * motion and shader). Base UI owns selection, focus, forms and the portal; the glass replaces the
 * paint only.
 *
 * Base UI is composed here rather than through `@usememos/ui`'s Select, because that one wraps
 * every child of `Popup` in its own list: the kit needs the popup element itself as the surface's
 * host (it reads `data-open` on it and draws the trigger's half of the shape from it).
 */
export default function VolunteerSelect({ children, value, defaultValue, onValueChange, ...props }: VolunteerSelectProps) {
  const popup = useGlassPopup({ matchWidth: true });
  const [popupActive, setPopupActive] = useState(false);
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
      onOpenChange={(open) => {
        if (open) setPopupActive(true);
      }}
      onOpenChangeComplete={(open) => {
        if (!open) setPopupActive(false);
      }}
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
        {/* Keep the shared popup lens until its closing animation finishes. */}
        {popupActive ? <GlassPopupAnchor popup={popup} /> : <SchoolGlass tint={FIELD_TINT} optics={FIELD_OPTICS} />}
        <BaseSelect.Value className="mu-select-value" />
        <BaseSelect.Icon className="mu-select-icon">
          <ChevronDownIcon aria-hidden="true" />
        </BaseSelect.Icon>
      </BaseSelect.Trigger>
      <BaseSelect.Portal>
        <BaseSelect.Positioner sideOffset={10} align="start" alignItemWithTrigger={false} className="mu-positioner mu-select-positioner">
          <BaseSelect.Popup data-glass-popup="" data-glass-skip="" className="mu-popup school-glide-popup school-glass-popup">
            <GlassPopupSurface popup={popup} />
            <BaseSelect.List className="mu-select-list">
              {options.map((option, index) => (
                <BaseSelect.Item
                  key={option.value}
                  value={option.value}
                  label={option.label}
                  disabled={option.disabled}
                  style={{ "--glass-i": index } as CSSProperties}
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
