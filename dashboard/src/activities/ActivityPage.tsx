import { useMemo } from "react";
import { useLocation } from "react-router-dom";
import type { ActivityFilters } from "./types";
import ActivityConsole from "./ActivityConsole.tsx";

interface ActivityPageLocationState {
  profileName?: string;
  instanceId?: string;
  tabId?: string;
}

export default function ActivityPage() {
  const location = useLocation();
  const routeState = location.state as ActivityPageLocationState | null;

  const initialFilters = useMemo<Partial<ActivityFilters>>(
    () => ({
      profileName: routeState?.profileName ?? "",
      instanceId: routeState?.instanceId ?? "",
      tabId: routeState?.tabId ?? "",
      ageSec: "",
      limit: "1000",
    }),
    [routeState],
  );

  return (
    <ActivityConsole
      key={location.key}
      initialFilters={initialFilters}
      defaultSidebarTab="activities"
      preferKnownAgents
    />
  );
}
