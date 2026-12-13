import { request } from "./client";
import { fetchProfiles } from "./profiles";

export interface WorkspaceIdentity {
  profileId: string;
  workspaceId: string;
}

export function workspaceRequestOptions(
  identity: WorkspaceIdentity,
  options?: RequestInit,
): RequestInit {
  if (!identity.profileId.trim() || !identity.workspaceId.trim()) {
    throw new Error("profileId and workspaceId are required");
  }
  const headers = new Headers(options?.headers);
  headers.set("X-PinchTab-Profile-Id", identity.profileId);
  headers.set("X-Browser-Workspace-Id", identity.workspaceId);
  return { ...options, headers };
}

export interface Workspace extends WorkspaceIdentity {
  label?: string;
  browser?: string;
  createdAt: string;
  status: string;
}

export function workspaceKey(identity: WorkspaceIdentity): string {
  return JSON.stringify([identity.profileId, identity.workspaceId]);
}

function workspacePath(identity: WorkspaceIdentity): string {
  return `/profiles/${encodeURIComponent(identity.profileId)}/workspaces/${encodeURIComponent(identity.workspaceId)}`;
}

export async function fetchProfileWorkspaces(
  profileId?: string,
): Promise<Workspace[]> {
  if (profileId !== undefined) {
    return request<Workspace[]>(
      `/profiles/${encodeURIComponent(profileId)}/workspaces`,
    );
  }
  const profiles = await fetchProfiles();
  return (
    await Promise.all(
      profiles.map((profile) => fetchProfileWorkspaces(profile.id)),
    )
  ).flat();
}

export function fetchWorkspace(
  identity: WorkspaceIdentity,
): Promise<Workspace> {
  return request<Workspace>(workspacePath(identity));
}

export function registerWorkspace(
  identity: WorkspaceIdentity,
  label = "",
): Promise<Workspace> {
  return request<Workspace>(
    `/profiles/${encodeURIComponent(identity.profileId)}/workspaces`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ workspaceId: identity.workspaceId, label }),
    },
  );
}
