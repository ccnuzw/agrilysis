import { MonitorIcon, MoonIcon, SunIcon } from "lucide-react";
import { useTheme } from "next-themes";

import { ChromeSegment } from "@/components/chrome/chrome";

/** 主题取值；system 表示跟随系统。 */
type ThemeValue = "light" | "dark" | "system";

/**
 * 主题切换：浅色 / 深色 / 跟随系统。
 *
 * 用 next-themes 管理（它会写 localStorage 并在系统主题变化时同步），
 * 不要自己再造一套 store。
 */
export function ThemeSwitch({ className }: { className?: string }) {
  const { theme, setTheme } = useTheme();

  return (
    <ChromeSegment<ThemeValue>
      id="theme"
      label="主题"
      className={className}
      value={(theme as ThemeValue | undefined) ?? "system"}
      onChange={setTheme}
      options={[
        { value: "light", label: <SunIcon className="size-3.5" /> },
        { value: "dark", label: <MoonIcon className="size-3.5" /> },
        { value: "system", label: <MonitorIcon className="size-3.5" /> },
      ]}
    />
  );
}
