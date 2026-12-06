import React, { useCallback, useEffect, useState } from "react";
import { Loader2, Shield } from "lucide-react";
import { apiFetch, type BootstrapInfo } from "@/lib/api";
import { Layout } from "@/components/Layout";
import { ThemeProvider } from "@/components/ThemeProvider";
import { Badge } from "@/components/ui/badge";
import { Toaster } from "@/components/ui/sonner";
import { AdminDashboardPage } from "@/pages/AdminDashboardPage";
import { AdminLoginPage } from "@/pages/AdminLoginPage";
import { SetupPage } from "@/pages/SetupPage";
import { UserPortalPage } from "@/pages/UserPortalPage";

function AppShell() {
  const [path, setPath] = useState(() => window.location.pathname);
  const [bootstrap, setBootstrap] = useState<BootstrapInfo | null>(null);
  const [loading, setLoading] = useState(true);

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
  } else {
    content = (
      <UserPortalPage
        bootstrap={bootstrap}
        onRefreshBootstrap={() => {
          void loadBootstrap();
        }}
      />
    );
  }

  return (
    <Layout
      isAdminRoute={isAdminRoute}
      onNavigate={navigate}
      showAdminLink={bootstrap !== null && !bootstrap.setup_required}
      rightSlot={
        bootstrap?.setup_required ? (
          <Badge variant="outline" className="gap-1">
            <Shield className="size-3" />
            Första installation
          </Badge>
        ) : isAdminRoute ? (
          <Badge variant="secondary" className="gap-1">
            <Shield className="size-3" />
            Adminläge
          </Badge>
        ) : null
      }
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
