import { useEffect, useMemo, useState } from "react";
import * as api from "../../services/api";
import type { InstanceTab } from "../../types";
import { fetchActivity } from "../api";
import { buildActivityQuery, parseActivityAgentKey } from "../helpers";
import {
  normalizeDashboardActivityEvent,
  toDashboardActivityEvent,
  mergeDashboardActivityEvents,
  withClearedSessionFilter,
} from "../selectors";
import type { ActivityFilters, DashboardActivityEvent } from "../types";
import { useAllTabs } from "./useAllTabs";

interface UseActivityDataOptions {
  deferredFilters: ActivityFilters;
  usesAgentThreadView: boolean;
  threadAgentId: string;
  profileId?: string;
  workspaceId?: string;
}

export interface UseActivityDataResult {
  catalogEvents: DashboardActivityEvent[];
  threadEvents: DashboardActivityEvent[];
  tabs: InstanceTab[];
  profileWorkspaces: api.Workspace[];
  workspaceLoading: boolean;
  workspaceError: string;
  activityLoading: boolean;
  agentLoading: boolean;
  error: string;
  refresh: () => void;
}

export function useActivityData({
  deferredFilters,
  usesAgentThreadView,
  threadAgentId,
  profileId,
  workspaceId,
}: UseActivityDataOptions): UseActivityDataResult {
  const identity = useMemo(
    () =>
      profileId?.trim() && workspaceId?.trim()
        ? { profileId, workspaceId }
        : null,
    [profileId, workspaceId],
  );
  const pairKey = identity ? api.workspaceKey(identity) : "";
  type ActivityResult = {
    key: string;
    events: DashboardActivityEvent[];
    loading: boolean;
    error: string;
  };
  const [catalog, setCatalog] = useState<ActivityResult>();
  const [thread, setThread] = useState<ActivityResult>();
  const [profileWorkspaces, setProfileWorkspaces] = useState<api.Workspace[]>(
    [],
  );
  const [workspaceLoading, setWorkspaceLoading] = useState(false);
  const [workspaceError, setWorkspaceError] = useState("");
  const [refreshNonce, setRefreshNonce] = useState(0);

  const catalogQuery = useMemo(() => {
    const q = buildActivityQuery(deferredFilters);
    if (usesAgentThreadView) {
      delete q.agentId;
      if (!deferredFilters.workspaceId) delete q.profileId;
      delete q.sessionId;
    }
    q.source = "client";
    return q;
  }, [deferredFilters, usesAgentThreadView]);
  const catalogReady =
    identity !== null &&
    catalogQuery.profileId === identity.profileId &&
    catalogQuery.workspaceId === identity.workspaceId;
  const threadQuery = useMemo(() => {
    if (!usesAgentThreadView || !threadAgentId) {
      return null;
    }
    const q = buildActivityQuery(withClearedSessionFilter(deferredFilters));
    q.source = "client";
    return q;
  }, [deferredFilters, threadAgentId, usesAgentThreadView]);
  const parsedAgent = useMemo(
    () => parseActivityAgentKey(threadAgentId),
    [threadAgentId],
  );
  const threadReady =
    identity !== null &&
    threadQuery !== null &&
    threadQuery.profileId === identity.profileId &&
    threadQuery.workspaceId === identity.workspaceId &&
    (!parsedAgent.profileId || parsedAgent.profileId === identity.profileId);
  const threadKey = JSON.stringify([pairKey, threadAgentId]);

  useEffect(() => {
    let cancelled = false;
    setWorkspaceLoading(true);
    setWorkspaceError("");
    void api
      .fetchProfileWorkspaces()
      .then((workspaces) => {
        if (!cancelled) setProfileWorkspaces(workspaces);
      })
      .catch((err) => {
        if (!cancelled)
          setWorkspaceError(
            err instanceof Error ? err.message : "Failed to load Workspaces",
          );
      })
      .finally(() => {
        if (!cancelled) setWorkspaceLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [refreshNonce]);

  const tabs = useAllTabs(profileId, workspaceId, refreshNonce);

  useEffect(() => {
    if (!catalogReady || !identity) {
      setCatalog(undefined);
      return;
    }
    let cancelled = false;
    setCatalog({ key: pairKey, events: [], loading: true, error: "" });
    void fetchActivity(identity, catalogQuery)
      .then((response) => {
        if (!cancelled)
          setCatalog({
            key: pairKey,
            events: response.events.map(normalizeDashboardActivityEvent),
            loading: false,
            error: "",
          });
      })
      .catch((err: unknown) => {
        if (!cancelled)
          setCatalog({
            key: pairKey,
            events: [],
            loading: false,
            error:
              err instanceof Error ? err.message : "Failed to load activity",
          });
      });
    return () => {
      cancelled = true;
    };
  }, [catalogQuery, catalogReady, identity, pairKey, refreshNonce]);

  useEffect(() => {
    if (!threadReady || !identity || !threadQuery) {
      setThread(undefined);
      return;
    }
    let cancelled = false;
    setThread({ key: threadKey, events: [], loading: true, error: "" });
    void Promise.all([
      api.fetchAgent(parsedAgent.agentId, identity),
      fetchActivity(identity, threadQuery),
    ])
      .then(([detail, response]) => {
        if (cancelled) return;
        const events = mergeDashboardActivityEvents(
          response.events.map(normalizeDashboardActivityEvent),
          detail.events.map(toDashboardActivityEvent),
        );
        setThread({ key: threadKey, events, loading: false, error: "" });
      })
      .catch((err: unknown) => {
        if (!cancelled)
          setThread({
            key: threadKey,
            events: [],
            loading: false,
            error:
              err instanceof Error
                ? err.message
                : "Failed to load agent activity",
          });
      });
    return () => {
      cancelled = true;
    };
  }, [
    identity,
    parsedAgent,
    refreshNonce,
    threadKey,
    threadQuery,
    threadReady,
  ]);

  const refresh = () => setRefreshNonce((current) => current + 1);

  return {
    catalogEvents:
      catalogReady && catalog?.key === pairKey ? catalog.events : [],
    threadEvents: threadReady && thread?.key === threadKey ? thread.events : [],
    tabs,
    profileWorkspaces,
    workspaceLoading,
    workspaceError,
    activityLoading:
      catalogReady && catalog?.key === pairKey && catalog.loading,
    agentLoading: threadReady && thread?.key === threadKey && thread.loading,
    error:
      (threadReady && thread?.key === threadKey ? thread.error : "") ||
      (catalogReady && catalog?.key === pairKey ? catalog.error : ""),
    refresh,
  };
}
