import { Moon } from "lucide-react";
import { useEffect, useState } from "react";
import SchoolGlassSwitch from "@/components/SchoolGlassSwitch";
import { getInitialTheme, getSystemTheme, isDarkTheme, loadTheme, setupSystemThemeListener } from "@/utils/theme";

export default function VolunteerThemeSwitch() {
  const [preference, setPreference] = useState(getInitialTheme);
  const [systemTheme, setSystemTheme] = useState(getSystemTheme);
  const dark = isDarkTheme(preference === "system" ? systemTheme : preference);

  useEffect(() => {
    if (preference !== "system") return;
    return setupSystemThemeListener(() => {
      loadTheme("system");
      setSystemTheme(getSystemTheme());
    });
  }, [preference]);

  return (
    <div className="school-theme-switch mu-label inline-flex shrink-0 items-center gap-2 text-mu-text-secondary">
      <Moon className="mu-icon" aria-hidden="true" />
      <span className="school-theme-label">深色模式</span>
      <SchoolGlassSwitch
        aria-label="深色模式"
        checked={dark}
        onChange={(checked) => {
          const next = checked ? "default-dark" : "default";
          loadTheme(next);
          setPreference(next);
        }}
      />
    </div>
  );
}
