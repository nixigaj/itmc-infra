import type { BootstrapInfo } from "@/lib/api";

export interface InitialPageData {
  bootstrap?: BootstrapInfo;
  home_html?: string;
}

let cached: InitialPageData | null | undefined;

export function getInitialData(): InitialPageData | null {
  if (cached !== undefined) return cached;
  try {
    const el = document.getElementById("itmc-initial-data");
    const raw = el?.textContent?.trim();
    if (!raw || raw === "__ITMC_INITIAL_DATA__") {
      cached = null;
      return null;
    }
    cached = JSON.parse(raw) as InitialPageData;
    return cached;
  } catch {
    cached = null;
    return null;
  }
}

export function updateCachedHomeHtml(html: string) {
  if (cached) {
    cached.home_html = html;
  } else {
    cached = { home_html: html };
  }
}
