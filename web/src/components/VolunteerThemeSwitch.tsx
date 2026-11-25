import { Switch } from "@usememos/ui";
import { Moon } from "lucide-react";
import { useEffect, useState } from "react";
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
    <label className="mu-label inline-flex shrink-0 cursor-pointer items-center gap-2 text-mu-text-secondary">
      <Moon className="mu-icon" aria-hidden="true" />
      深色模式
      <Switch
        checked={dark}
        onCheckedChange={(checked) => {
          const next = checked ? "default-dark" : "default";
          loadTheme(next);
          setPreference(next);
        }}
      />
    </label>
  );
}
