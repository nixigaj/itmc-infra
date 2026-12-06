import React, { useEffect, useState } from "react";
import { Loader2 } from "lucide-react";
import { apiFetch } from "@/lib/api";

interface HomePageProps {
  onNavigate: (path: string) => void;
}

export function HomePage({ onNavigate }: HomePageProps) {
  const [html, setHtml] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    apiFetch<{ html: string }>("/api/home")
      .then((res) => {
        if (active) setHtml(res.html);
      })
      .catch(() => {
        if (active) setHtml("<p>Kunde inte ladda startsidan.</p>");
      });
    return () => {
      active = false;
    };
  }, []);

  const handleClick = (e: React.MouseEvent<HTMLElement>) => {
    const target = (e.target as HTMLElement | null)?.closest("a");
    if (!target) return;
    const href = target.getAttribute("href");
    if (
      href &&
      href.startsWith("/") &&
      !href.startsWith("/api/") &&
      !href.startsWith("/uploads/")
    ) {
      e.preventDefault();
      onNavigate(href);
    }
  };

  if (html === null) {
    return (
      <div className="flex items-center justify-center py-20 text-muted-foreground">
        <Loader2 className="mr-2 size-5 animate-spin" />
        Laddar...
      </div>
    );
  }

  return (
    <article
      className="itmc-markdown mx-auto max-w-3xl py-4"
      onClick={handleClick}
      dangerouslySetInnerHTML={{ __html: html }}
    />
  );
}
