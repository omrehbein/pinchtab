import { useEffect, useState } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { ActivityPage, AgentsPage } from "./activities";
import { HandoffNotifications, NavBar } from "./components/molecules";
import { MonitoringPage, ProfilesPage, SettingsPage } from "./pages";
import * as api from "./services/api";
import { SERVER_UNREACHABLE_EVENT } from "./services/auth";
import { acquireDashboardRealtime } from "./services/dashboardRealtime";
import { useAppStore } from "./stores/useAppStore";

type ServerReadiness = "checking" | "ready" | "unreachable";
const READINESS_RETRY_DELAYS_MS = [1000, 2000, 4000, 8000, 15000] as const;

function AppContent() {
  const setInstances = useAppStore((state) => state.setInstances);
  const setProfiles = useAppStore((state) => state.setProfiles);
  const setAgents = useAppStore((state) => state.setAgents);
  const setServerInfo = useAppStore((state) => state.setServerInfo);
  const memoryMetricsEnabled = useAppStore(
    (state) => state.settings.monitoring?.memoryMetrics ?? false,
  );
  const [readiness, setReadiness] = useState<ServerReadiness>("checking");
  const [retryCount, setRetryCount] = useState(0);
  const dashboardAccessible = readiness === "ready";

  useEffect(() => {
    document.documentElement.setAttribute("data-site-mode", "agent");
  }, []);

  useEffect(() => {
    if (readiness !== "checking") {
      return;
    }

    let cancelled = false;
    api
      .fetchHealth()
      .then((health) => {
        if (cancelled) return;
        setServerInfo(health);
        setRetryCount(0);
        setReadiness("ready");
      })
      .catch((error) => {
        if (cancelled) return;
        console.error("Failed to check server readiness", error);
        setReadiness("unreachable");
      });

    return () => {
      cancelled = true;
    };
  }, [readiness, setServerInfo]);

  useEffect(() => {
    if (
      readiness !== "unreachable" ||
      retryCount >= READINESS_RETRY_DELAYS_MS.length
    ) {
      return;
    }

    const timer = window.setTimeout(() => {
      setRetryCount((count) => count + 1);
      setReadiness("checking");
    }, READINESS_RETRY_DELAYS_MS[retryCount]);

    return () => {
      window.clearTimeout(timer);
    };
  }, [readiness, retryCount]);

  useEffect(() => {
    const handleServerUnreachable = () => {
      setReadiness("unreachable");
    };

    window.addEventListener(SERVER_UNREACHABLE_EVENT, handleServerUnreachable);
    return () => {
      window.removeEventListener(
        SERVER_UNREACHABLE_EVENT,
        handleServerUnreachable,
      );
    };
  }, []);

  useEffect(() => {
    if (!dashboardAccessible) {
      return;
    }
    const load = async () => {
      try {
        const [instances, profiles, agents] = await Promise.all([
          api.fetchInstances(),
          api.fetchProfiles(),
          api.fetchAgents(),
        ]);
        setInstances(instances);
        setProfiles(profiles);
        setAgents(agents);
      } catch (e) {
        console.error("Failed to load initial data", e);
      }
    };
    void load();
  }, [dashboardAccessible, setAgents, setInstances, setProfiles]);

  useEffect(() => {
    if (!dashboardAccessible) {
      return;
    }
    return acquireDashboardRealtime(memoryMetricsEnabled);
  }, [dashboardAccessible, memoryMetricsEnabled]);

  if (readiness === "checking") {
    return (
      <div className="flex min-h-screen items-center justify-center bg-bg-app px-4">
        <div className="rounded-sm border border-border-subtle bg-black/10 px-4 py-3 text-sm text-text-muted">
          Checking server readiness...
        </div>
      </div>
    );
  }

  if (readiness === "unreachable") {
    const nextRetryDelay =
      retryCount < READINESS_RETRY_DELAYS_MS.length
        ? READINESS_RETRY_DELAYS_MS[retryCount]
        : null;

    return (
      <div className="flex min-h-screen items-center justify-center bg-bg-app px-4">
        <div className="max-w-md space-y-3 rounded-sm border border-border-subtle bg-black/10 px-4 py-3 text-sm text-text-muted">
          <div>
            PinchTab is restarting or unreachable.
            {nextRetryDelay !== null
              ? ` Retrying in ${Math.ceil(nextRetryDelay / 1000)}s...`
              : " Automatic retries stopped."}
          </div>
          {nextRetryDelay === null && (
            <div className="flex justify-end gap-2">
              <button
                type="button"
                className="rounded-sm border border-border-subtle px-3 py-2 text-sm text-text-primary transition-all duration-150 hover:border-primary/30 hover:bg-bg-elevated"
                onClick={() => {
                  setRetryCount(0);
                  setReadiness("checking");
                }}
              >
                Retry now
              </button>
              <button
                type="button"
                className="rounded-sm border border-border-subtle px-3 py-2 text-sm text-text-primary transition-all duration-150 hover:border-primary/30 hover:bg-bg-elevated"
                onClick={() => window.location.reload()}
              >
                Refresh
              </button>
            </div>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="dashboard-shell flex h-screen flex-col bg-bg-app">
      <NavBar />
      <HandoffNotifications />
      <main className="dashboard-grid flex-1 overflow-hidden">
        <Routes>
          <Route
            path="/"
            element={<Navigate to="/dashboard/monitoring" replace />}
          />
          <Route
            path="/dashboard"
            element={<Navigate to="/dashboard/monitoring" replace />}
          />
          <Route path="/dashboard/monitoring" element={<MonitoringPage />} />
          <Route path="/dashboard/activity" element={<ActivityPage />} />
          <Route path="/dashboard/profiles" element={<ProfilesPage />} />
          <Route path="/dashboard/agents" element={<AgentsPage />} />
          <Route path="/dashboard/settings" element={<SettingsPage />} />
          <Route
            path="*"
            element={<Navigate to="/dashboard/monitoring" replace />}
          />
        </Routes>
      </main>
    </div>
  );
}

export default function App() {
  return (
    <BrowserRouter>
      <AppContent />
    </BrowserRouter>
  );
}
