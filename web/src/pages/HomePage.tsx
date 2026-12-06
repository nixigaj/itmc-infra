import React from "react";
import HomeContent from "@/content/home.mdx";

interface HomePageProps {
  onNavigate: (path: string) => void;
}

export function HomePage({ onNavigate }: HomePageProps) {
  const components = {
    h1: (props: React.ComponentProps<"h1">) => (
      <h1
        className="mb-4 text-3xl font-bold tracking-tight text-foreground"
        {...props}
      />
    ),
    h2: (props: React.ComponentProps<"h2">) => (
      <h2
        className="mt-8 mb-3 border-b pb-2 text-xl font-semibold tracking-tight text-foreground"
        {...props}
      />
    ),
    h3: (props: React.ComponentProps<"h3">) => (
      <h3
        className="mt-6 mb-2 text-lg font-semibold tracking-tight text-foreground"
        {...props}
      />
    ),
    p: (props: React.ComponentProps<"p">) => (
      <p
        className="mb-4 text-sm leading-relaxed text-muted-foreground"
        {...props}
      />
    ),
    ul: (props: React.ComponentProps<"ul">) => (
      <ul
        className="mb-4 list-disc space-y-1.5 pl-6 text-sm text-muted-foreground"
        {...props}
      />
    ),
    ol: (props: React.ComponentProps<"ol">) => (
      <ol
        className="mb-4 list-decimal space-y-1.5 pl-6 text-sm text-muted-foreground"
        {...props}
      />
    ),
    li: (props: React.ComponentProps<"li">) => (
      <li className="leading-relaxed" {...props} />
    ),
    strong: (props: React.ComponentProps<"strong">) => (
      <strong className="font-semibold text-foreground" {...props} />
    ),
    code: (props: React.ComponentProps<"code">) => (
      <code
        className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-foreground"
        {...props}
      />
    ),
    blockquote: (props: React.ComponentProps<"blockquote">) => (
      <blockquote
        className="my-5 rounded-lg border border-primary/25 bg-primary/5 px-4 py-3 text-sm text-muted-foreground [&>p]:mb-0"
        {...props}
      />
    ),
    hr: (props: React.ComponentProps<"hr">) => (
      <hr className="my-6 border-border" {...props} />
    ),
    a: ({ href, onClick, ...rest }: React.ComponentProps<"a">) => {
      const isInternal = href && href.startsWith("/") && !href.startsWith("/api/");
      return (
        <a
          href={href}
          className="font-medium text-primary underline underline-offset-4 hover:opacity-85"
          onClick={(e) => {
            onClick?.(e);
            if (isInternal && !e.defaultPrevented) {
              e.preventDefault();
              onNavigate(href);
            }
          }}
          {...rest}
        />
      );
    },
  };

  return (
    <article className="mx-auto max-w-3xl py-4">
      <HomeContent components={components} />
    </article>
  );
}
