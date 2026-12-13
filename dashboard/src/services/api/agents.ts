import type { Agent, AgentDetail } from "../../generated/types";
import { request } from "./client";
import { workspaceRequestOptions, type WorkspaceIdentity } from "./workspaces";

export async function fetchAgents(): Promise<Agent[]> {
  return request<Agent[]>("/api/agents");
}

export async function fetchAgent(
  id: string,
  identity: WorkspaceIdentity,
  mode?: string,
): Promise<AgentDetail> {
  const params = new URLSearchParams();
  if (mode) {
    params.set("mode", mode);
  }
  const suffix = params.size > 0 ? `?${params.toString()}` : "";
  return request<AgentDetail>(
    `/api/agents/${encodeURIComponent(id)}${suffix}`,
    workspaceRequestOptions(identity),
  );
}
