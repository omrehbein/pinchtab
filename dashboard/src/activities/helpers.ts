import type {
  ActivityFilters,
  ActivityQuery,
  DashboardActivityEvent,
} from "./types";

// Returns the precomputed numeric timestamp, falling back to parsing the
// string for events that were not normalized through the activity pipeline.
export function eventTsMs(event: DashboardActivityEvent): number {
  return event.tsMs ?? new Date(event.timestamp).getTime();
}

export function withClearedSessionFilter(
  filters: ActivityFilters,
): ActivityFilters {
  return {
    ...filters,
    sessionId: "",
  };
}

export const defaultActivityFilters: ActivityFilters = {
  agentId: "",
  tabId: "",
  instanceId: "",
  profileName: "",
  sessionId: "",
  action: "",
  pathPrefix: "",
  ageSec: "3600",
  limit: "200",
};

export const actionOptions = [
  "",
  "navigate",
  "click",
  "dblclick",
  "type",
  "hover",
];

// Selection keys are profile-scoped; API/telemetry identifiers remain raw.
export function activityAgentKey(
  profileId: string | undefined,
  agentId: string,
): string {
  return profileId ? JSON.stringify([profileId, agentId]) : agentId;
}

export function parseActivityAgentKey(key: string): {
  profileId?: string;
  agentId: string;
} {
  try {
    const pair: unknown = JSON.parse(key);
    if (
      Array.isArray(pair) &&
      pair.length === 2 &&
      pair.every((part) => typeof part === "string")
    ) {
      return { profileId: pair[0], agentId: pair[1] };
    }
  } catch {
    /* Legacy activity attribution IDs are plain strings. */
  }
  return { agentId: key };
}

export function activityAgentLabel(key: string): string {
  const { profileId, agentId } = parseActivityAgentKey(key);
  return profileId ? agentId + " · " + profileId : agentId;
}

export function activityGroupKey(event: Pick<DashboardActivityEvent, "profileId" | "workspaceId" | "agentId" | "sessionId">): string {
  return event.sessionId ? JSON.stringify([event.profileId ?? "", event.workspaceId ?? "", event.agentId ?? "", event.sessionId]) : "";
}

export function parseActivityGroupKey(key: string): {profileId?: string; workspaceId?: string; agentId?: string; sessionId: string} {
  try {
    const parts: unknown = JSON.parse(key);
    if (Array.isArray(parts) && parts.length === 4 && parts.every(part => typeof part === "string")) {
      return {profileId: parts[0], workspaceId: parts[1], agentId: parts[2], sessionId: parts[3]};
    }
  } catch { /* Legacy correlation filters contain a raw sessionId. */ }
  return {sessionId: key};
}

export function matchesActivityGroup(event: DashboardActivityEvent, key: string): boolean {
  const group = parseActivityGroupKey(key);
  return event.sessionId === group.sessionId && (group.profileId === undefined || (event.profileId ?? "") === group.profileId) && (group.workspaceId === undefined || (event.workspaceId ?? "") === group.workspaceId) && (group.agentId === undefined || (event.agentId ?? "") === group.agentId);
}
export function buildActivityQuery(filters: ActivityFilters): ActivityQuery {
  const query: ActivityQuery = {};
  if (filters.profileId) query.profileId = filters.profileId;
  if (filters.workspaceId) query.workspaceId = filters.workspaceId;
  if (filters.credentialId) query.credentialId = filters.credentialId;
  if (filters.agentId.trim()) {
    const identity = parseActivityAgentKey(filters.agentId.trim());
    query.agentId = identity.agentId;
    if (!filters.profileId && identity.profileId) query.profileId = identity.profileId;
  }
  if (filters.tabId.trim()) query.tabId = filters.tabId.trim();
  if (filters.instanceId.trim()) query.instanceId = filters.instanceId.trim();
  if (filters.profileName.trim()) {
    query.profileName = filters.profileName.trim();
  }
  if (filters.sessionId) {
    const group = parseActivityGroupKey(filters.sessionId);
    query.sessionId = group.sessionId;
    if (!filters.profileId && group.profileId) query.profileId = group.profileId;
    if (!filters.workspaceId && group.workspaceId) query.workspaceId = group.workspaceId;
    if (group.agentId) query.agentId = group.agentId;
  }
  if (filters.action.trim()) query.action = filters.action.trim();
  if (filters.pathPrefix.trim()) query.pathPrefix = filters.pathPrefix.trim();
  if (filters.ageSec.trim()) {
    const ageSec = Number(filters.ageSec);
    if (Number.isFinite(ageSec) && ageSec >= 0) {
      query.ageSec = ageSec;
    }
  }
  if (filters.limit.trim()) {
    const limit = Number(filters.limit);
    if (Number.isFinite(limit) && limit > 0) {
      query.limit = limit;
    }
  }
  return query;
}

export function applyLockedFilters(
  filters: ActivityFilters,
  lockedFilters?: Partial<ActivityFilters>,
): ActivityFilters {
  if (!lockedFilters) {
    return filters;
  }
  return { ...filters, ...lockedFilters };
}

export function sameActivityFilters(
  left: ActivityFilters,
  right: ActivityFilters,
): boolean {
  return (
    left.profileId === right.profileId &&
    left.workspaceId === right.workspaceId &&
    left.credentialId === right.credentialId &&
    left.agentId === right.agentId &&
    left.tabId === right.tabId &&
    left.instanceId === right.instanceId &&
    left.profileName === right.profileName &&
    left.sessionId === right.sessionId &&
    left.action === right.action &&
    left.pathPrefix === right.pathPrefix &&
    left.ageSec === right.ageSec &&
    left.limit === right.limit
  );
}

export function formatActivityTimestamp(timestamp: string): string {
  return new Date(timestamp).toLocaleString("en-GB", {
    year: "numeric",
    month: "short",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

export function activityMethodVariant(
  method: string,
): "default" | "info" | "success" | "warning" {
  switch (method.toUpperCase()) {
    case "GET":
      return "info";
    case "POST":
      return "success";
    case "DELETE":
      return "warning";
    default:
      return "default";
  }
}

export function activityStatusVariant(
  status: number,
): "default" | "success" | "warning" | "danger" {
  if (status >= 500) return "danger";
  if (status >= 400) return "warning";
  if (status >= 200) return "success";
  return "default";
}
