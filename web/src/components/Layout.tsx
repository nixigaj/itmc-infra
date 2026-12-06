import React from "react";
import { Monitor, Moon, Shield, Sun } from "lucide-react";
import { useTheme, type ThemeMode } from "@/components/ThemeProvider";
import { Button } from "@/components/ui/button";

interface LayoutProps {
  children: React.ReactNode;
  rightSlot?: React.ReactNode;
  isAdminRoute: boolean;
  onNavigate: (path: string) => void;
  showAdminLink?: boolean;
}

const themeOptions: { value: ThemeMode; label: string; icon: React.ReactNode }[] = [
  { value: "system", label: "System", icon: <Monitor className="size-3.5" /> },
  { value: "light", label: "Ljust", icon: <Sun className="size-3.5" /> },
  { value: "dark", label: "Mörkt", icon: <Moon className="size-3.5" /> },
];

export function Layout({
  children,
  rightSlot,
  isAdminRoute,
  onNavigate,
  showAdminLink = true,
}: LayoutProps) {
  const { theme, setTheme } = useTheme();

  return (
    <div className="flex min-h-screen flex-col bg-background text-foreground">
      <header className="sticky top-0 z-30 border-b bg-background/85 backdrop-blur-md">
        <div className="mx-auto flex h-16 max-w-5xl items-center justify-between px-4 sm:px-6">
          <button
            type="button"
            onClick={() => onNavigate("/")}
            className="flex items-center gap-3 text-left transition-opacity hover:opacity-85"
          >
            <img
              src="/icon.svg"
              alt="ITMC"
              width={32}
              height={32}
              className="size-8 rounded-md shadow-xs"
            />
            <div className="flex flex-col">
              <span className="text-base font-semibold leading-none tracking-tight">
                ITMC
              </span>
              <span className="mt-1 text-xs text-muted-foreground">
                Uppsala IT Minecraft
              </span>
            </div>
          </button>

          <div className="flex items-center gap-2">{rightSlot}</div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-5xl flex-1 px-4 py-8 sm:px-6">
        {children}
      </main>

      <footer className="border-t bg-muted/30">
        <div className="mx-auto flex max-w-5xl flex-col items-center justify-between gap-4 px-4 py-5 text-xs text-muted-foreground sm:flex-row sm:px-6">
          <div className="flex items-center gap-3">
            <span>itmc.se — IT-programmet, Uppsala universitet</span>
            {showAdminLink && !isAdminRoute && (
              <>
                <span aria-hidden="true">·</span>
                <button
                  type="button"
                  onClick={() => onNavigate("/admin")}
                  className="inline-flex items-center gap-1 text-muted-foreground underline-offset-4 transition-colors hover:text-foreground hover:underline"
                >
                  <Shield className="size-3" />
                  Admin
                </button>
              </>
            )}
            {isAdminRoute && (
              <>
                <span aria-hidden="true">·</span>
                <button
                  type="button"
                  onClick={() => onNavigate("/")}
                  className="text-muted-foreground underline-offset-4 transition-colors hover:text-foreground hover:underline"
                >
                  Tillbaka till startsidan
                </button>
              </>
            )}
          </div>

          <div
            className="inline-flex items-center rounded-lg border bg-background p-0.5"
            role="group"
            aria-label="Färgtema"
          >
            {themeOptions.map((opt) => {
              const active = theme === opt.value;
              return (
                <Button
                  key={opt.value}
                  type="button"
                  size="sm"
                  variant={active ? "default" : "ghost"}
                  className="h-7 gap-1.5 px-2.5 text-xs"
                  onClick={() => setTheme(opt.value)}
                  aria-pressed={active}
                >
                  {opt.icon}
                  {opt.label}
                </Button>
              );
            })}
          </div>
        </div>
      </footer>
    </div>
  );
}
