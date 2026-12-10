import type { ActivityLogEvent, ActivityLogResponse } from "../generated/types";

export type DashboardActivityEvent = ActivityLogEvent & {
  channel?: string;
  message?: string;
  progress?: number;
  total?: number;
  // Numeric timestamp (Date.parse of `timestamp`), computed once at
  // normalization so filtering/sorting never re-parses the string per render.
  tsMs?: number;
};
export type DashboardActivityResponse = ActivityLogResponse;

export type ActivitySidebarTab = "agents" | "activities" | "workspaces";

// Activity correlation grouping, never a credential or ownership identity.
export interface ActivityGroup {
  id: string;
  profileId?: string;
  workspaceId?: string;
  sessionId?: string;
  agentId: string;
  label?: string;
  createdAt: string;
  lastSeenAt: string;
  expiresAt: string;
  status: string;
}

export interface ActivityFilters {
  profileId?: string;
  workspaceId?: string;
  credentialId?: string;
  agentId: string;
  tabId: string;
  instanceId: string;
  profileName: string;
  sessionId: string;
  action: string;
  pathPrefix: string;
  ageSec: string;
  limit: string;
}

export interface ActivityQuery {
  workspaceId?: string;
  credentialId?: string;
  source?: string;
  requestId?: string;
  sessionId?: string;
  agentId?: string;
  instanceId?: string;
  profileId?: string;
  profileName?: string;
  tabId?: string;
  action?: string;
  pathPrefix?: string;
  since?: string;
  until?: string;
  ageSec?: number;
  limit?: number;
}
