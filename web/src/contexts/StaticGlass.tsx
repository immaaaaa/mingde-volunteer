import { createContext, type ReactNode, useContext, useEffect, useState } from "react";
import "./static-glass.css";

const StaticGlass = createContext(false);
export const useStaticGlass = () => useContext(StaticGlass);

export function StaticGlassProvider({ children }: { children: ReactNode }) {
  const [media] = useState(() => window.matchMedia("(max-width: 849px), (pointer: coarse)"));
  const [enabled, setEnabled] = useState(media.matches);

  useEffect(() => {
    const sync = () => setEnabled(media.matches);
    media.addEventListener("change", sync);
    sync();
    return () => media.removeEventListener("change", sync);
  }, [media]);

  return <StaticGlass.Provider value={enabled}>{children}</StaticGlass.Provider>;
}
