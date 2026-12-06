import React, { useCallback, useEffect, useState } from "react";
import { Loader2, LogIn, Shield, User } from "lucide-react";
import { apiFetch, type BootstrapInfo } from "@/lib/api";
import { getInitialData } from "@/lib/initialData";
import { Layout } from "@/components/Layout";
import { ThemeProvider } from "@/components/ThemeProvider";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Toaster } from "@/components/ui/sonner";
import { AdminDashboardPage } from "@/pages/AdminDashboardPage";
import { AdminLoginPage } from "@/pages/AdminLoginPage";
import { HomePage } from "@/pages/HomePage";
import { SetupPage } from "@/pages/SetupPage";
import { UserPortalPage } from "@/pages/UserPortalPage";

function AppShell() {
  const initialBootstrap = getInitialData()?.bootstrap ?? null;
  const [path, setPath] = useState(() => window.location.pathname);
  const [bootstrap, setBootstrap] = useState<BootstrapInfo | null>(
    initialBootstrap
  );
  const [loading, setLoading] = useState(initialBootstrap === null);

  const navigate = useCallback((nextPath: string) => {
    if (window.location.pathname !== nextPath) {
      window.history.pushState({}, "", nextPath);
    }
    setPath(nextPath);
  }, []);

  useEffect(() => {
    const onPop = () => setPath(window.location.pathname);
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);

  const loadBootstrap = useCallback(async () => {
    try {
      const data = await apiFetch<BootstrapInfo>("/api/bootstrap");
      setBootstrap(data);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadBootstrap();
  }, [loadBootstrap]);

  const isAdminRoute = path.startsWith("/admin");
  const isAccountRoute = path.startsWith("/konto");

  let content: React.ReactNode;
  if (loading || !bootstrap) {
    content = (
      <div className="flex items-center justify-center py-24 text-muted-foreground">
        <Loader2 className="mr-2 size-5 animate-spin" />
        Laddar ITMC...
      </div>
    );
  } else if (bootstrap.setup_required) {
    content = (
      <SetupPage
        rpId={bootstrap.rp_id}
        onComplete={() => {
          void loadBootstrap();
          navigate("/admin");
        }}
      />
    );
  } else if (isAdminRoute) {
    content = bootstrap.admin_logged_in ? (
      <AdminDashboardPage
        onLogout={() => {
          void loadBootstrap();
        }}
      />
    ) : (
      <AdminLoginPage
        onSuccess={() => {
          void loadBootstrap();
        }}
      />
    );
  } else if (isAccountRoute) {
    content = (
      <UserPortalPage
        bootstrap={bootstrap}
        onRefreshBootstrap={() => {
          void loadBootstrap();
        }}
      />
    );
  } else {
    content = <HomePage onNavigate={navigate} />;
  }

  let rightSlot: React.ReactNode = null;
  if (bootstrap?.setup_required) {
    rightSlot = (
      <Badge variant="outline" className="gap-1">
        <Shield className="size-3" />
        Första installation
      </Badge>
    );
  } else if (bootstrap) {
    rightSlot = (
      <div className="flex items-center gap-2">
        {isAdminRoute && (
          <Badge variant="secondary" className="gap-1">
            <Shield className="size-3" />
            Adminläge
          </Badge>
        )}
        {bootstrap.user_logged_in ? (
          <Button
            type="button"
            size="sm"
            variant={isAccountRoute ? "default" : "outline"}
            onClick={() => navigate("/konto")}
          >
            <User className="mr-1.5 size-4" />
            Mitt konto
          </Button>
        ) : bootstrap.discord_configured ? (
          <a
            href="/api/auth/discord/login"
            className={buttonVariants({ size: "sm" })}
          >
            <LogIn className="mr-1.5 size-4" />
            Logga in med Discord
          </a>
        ) : (
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={() => navigate("/konto")}
          >
            <LogIn className="mr-1.5 size-4" />
            Logga in
          </Button>
        )}
      </div>
    );
  }

  return (
    <Layout
      isAdminRoute={isAdminRoute}
      onNavigate={navigate}
      showAdminLink={bootstrap !== null && !bootstrap.setup_required}
      rightSlot={rightSlot}
    >
      {content}
    </Layout>
  );
}

export function App() {
  return (
    <ThemeProvider>
      <AppShell />
      <Toaster richColors position="bottom-right" />
    </ThemeProvider>
  );
}

export default App;
