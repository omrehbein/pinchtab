import { useEffect, useMemo } from "react";
import * as api from "../../services/api";
import type { ActivityEvent, Agent, Instance, InstanceTab } from "../../types";
import { computeHandoffTabs, deriveHandoffIndex } from "../handoffState";
import { parseActivityAgentKey } from "../helpers";
import {
  deriveActivityGroups,
  deriveAgentOptions,
  deriveAgents,
  mergeDashboardActivityEvents,
  mergeVisibleAgents,
  partitionAgentThreadEvents,
  partitionCatalogEvents,
  toDashboardActivityEvent,
} from "../selectors";
import type {
  ActivityFilters,
  ActivityGroup,
  ActivitySidebarTab,
  DashboardActivityEvent,
} from "../types";

interface UseActivityDerivationOptions {
  catalogEvents: DashboardActivityEvent[];
  threadEvents: DashboardActivityEvent[];
  profileWorkspaces: api.Workspace[];
  liveEvents: ActivityEvent[];
  agentEventsById: Record<string, ActivityEvent[]>;
  agents: Agent[];
  instances: Instance[];
  tabs: InstanceTab[];
  filters: ActivityFilters;
  setFilters: React.Dispatch<React.SetStateAction<ActivityFilters>>;
  sidebarTab: ActivitySidebarTab;
  usesAgentThreadView: boolean;
  normalizedHiddenSources: string[];
  requireAgentIdentity: boolean;
  requireSelectedAgent: boolean;
  preferKnownAgents: boolean;
}

export interface UseActivityDerivationResult {
  filteredInstances: Instance[];
  visibleTabs: InstanceTab[];
  agentOptions: string[];
  handoffTabs: Set<string>;
  sessionsWithHandoff: Set<string>;
  agentsWithHandoff: Set<string>;
  derivedSessions: ActivityGroup[];
  visibleAgents: Agent[];
  displayedEvents: DashboardActivityEvent[];
}

export function useActivityDerivation({
  catalogEvents,
  threadEvents,
  profileWorkspaces,
  liveEvents,
  agentEventsById,
  agents,
  instances,
  tabs,
  filters,
  setFilters,
  sidebarTab,
  usesAgentThreadView,
  normalizedHiddenSources,
  requireAgentIdentity,
  requireSelectedAgent,
  preferKnownAgents,
}: UseActivityDerivationOptions): UseActivityDerivationResult {
  const filteredInstances = useMemo(
    () =>
      filters.profileName === ""
        ? instances
        : instances.filter(
            (instance) => instance.profileName === filters.profileName,
          ),
    [filters.profileName, instances],
  );

  const visibleTabs = useMemo(
    () =>
      filters.instanceId === ""
        ? tabs
        : tabs.filter((tab) => tab.instanceId === filters.instanceId),
    [filters.instanceId, tabs],
  );

  const agentOptions = useMemo(
    () => deriveAgentOptions(catalogEvents),
    [catalogEvents],
  );

  // Handoff detection runs against the union of polled catalog events and the
  // live SSE-driven store events so the sidebar dots update in real time, not
  // only when filters change and catalogEvents re-fetches.
  const handoffEventPool = useMemo(() => {
    const combined: DashboardActivityEvent[] = [...catalogEvents];
    for (const live of liveEvents) {
      combined.push(toDashboardActivityEvent(live));
    }
    return combined;
  }, [catalogEvents, liveEvents]);

  const handoffTabs = useMemo(
    () => computeHandoffTabs(handoffEventPool),
    [handoffEventPool],
  );
  const { sessionsWithHandoff, agentsWithHandoff } = useMemo(
    () => deriveHandoffIndex(handoffEventPool, handoffTabs),
    [handoffEventPool, handoffTabs],
  );

  const scopedLiveEvents = useMemo(() => {
    const { profileId, workspaceId } = filters;
    if (!profileId || !workspaceId) return [];
    return liveEvents
      .filter(api.isScopedServerActivityEvent)
      .map(toDashboardActivityEvent)
      .filter(
        (event) =>
          event.profileId === profileId && event.workspaceId === workspaceId,
      );
  }, [filters.profileId, filters.workspaceId, liveEvents]);

  const catalogBaseEvents = useMemo(
    () => mergeDashboardActivityEvents(scopedLiveEvents, catalogEvents),
    [catalogEvents, scopedLiveEvents],
  );

  // One pass partitions catalogEvents into the three nested sets that were
  // previously three separate filterMatchingEvents scans.
  const { visibleEvents, sessionCatalogEvents, agentCatalogEvents } = useMemo(
    () =>
      partitionCatalogEvents(
        catalogBaseEvents,
        filters,
        normalizedHiddenSources,
        requireAgentIdentity && sidebarTab === "agents",
      ),
    [
      catalogBaseEvents,
      filters,
      normalizedHiddenSources,
      requireAgentIdentity,
      sidebarTab,
    ],
  );

  const agentThreadBaseEvents = useMemo(() => {
    if (filters.profileId && filters.workspaceId) {
      return mergeDashboardActivityEvents(scopedLiveEvents, threadEvents);
    }
    if (filters.profileId || filters.workspaceId) return [];
    return (
      agentEventsById[parseActivityAgentKey(filters.agentId).agentId] ?? []
    ).map(toDashboardActivityEvent);
  }, [
    agentEventsById,
    filters.agentId,
    filters.profileId,
    filters.workspaceId,
    scopedLiveEvents,
    threadEvents,
  ]);

  // One pass partitions the thread base events into the two sets that were
  // previously two separate filterAgentThreadEvents scans.
  const { agentThreadEvents, agentThreadSessionCatalogEvents } = useMemo(
    () =>
      partitionAgentThreadEvents(
        agentThreadBaseEvents,
        filters,
        normalizedHiddenSources,
        requireAgentIdentity,
      ),
    [
      agentThreadBaseEvents,
      filters,
      normalizedHiddenSources,
      requireAgentIdentity,
    ],
  );

  const displayedEvents = usesAgentThreadView
    ? agentThreadEvents
    : visibleEvents;

  const derivedSessions = useMemo<ActivityGroup[]>(() => {
    const sourceEvents =
      usesAgentThreadView && filters.agentId
        ? agentThreadSessionCatalogEvents
        : sessionCatalogEvents;
    return deriveActivityGroups([], sourceEvents).map((session) => {
      const identity = profileWorkspaces.find(
        (workspace) =>
          workspace.workspaceId === session.workspaceId &&
          workspace.profileId === session.profileId,
      );
      return { ...session, label: identity?.label };
    });
  }, [
    usesAgentThreadView,
    filters.agentId,
    agentThreadSessionCatalogEvents,
    sessionCatalogEvents,
    profileWorkspaces,
  ]);

  const derivedAgents = useMemo<Agent[]>(
    () => deriveAgents(agentCatalogEvents),
    [agentCatalogEvents],
  );

  const visibleAgents = useMemo<Agent[]>(
    () =>
      mergeVisibleAgents(
        derivedAgents,
        agents,
        preferKnownAgents,
        requireAgentIdentity,
      ),
    [agents, derivedAgents, preferKnownAgents, requireAgentIdentity],
  );

  useEffect(() => {
    if (sidebarTab !== "agents") {
      return;
    }
    if (!requireSelectedAgent || visibleAgents.length === 0) {
      return;
    }

    const hasAgent = visibleAgents.some(
      (agent) => agent.id === filters.agentId,
    );
    const targetAgent = hasAgent ? filters.agentId : visibleAgents[0].id;
    if (!hasAgent) {
      setFilters((current) => ({
        ...current,
        agentId: targetAgent,
        sessionId: "",
      }));
    }
  }, [
    filters.agentId,
    requireSelectedAgent,
    sidebarTab,
    visibleAgents,
    setFilters,
  ]);

  return {
    filteredInstances,
    visibleTabs,
    agentOptions,
    handoffTabs,
    sessionsWithHandoff,
    agentsWithHandoff,
    derivedSessions,
    visibleAgents,
    displayedEvents,
  };
}
