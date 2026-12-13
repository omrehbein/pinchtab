import type {
  ActivityQuery,
  DashboardActivityResponse,
} from "../../activities/types";
import { request } from "./client";
import { workspaceRequestOptions, type WorkspaceIdentity } from "./workspaces";

export async function fetchActivity(
  identity: WorkspaceIdentity,
  query: ActivityQuery,
): Promise<DashboardActivityResponse> {
  if (
    query.profileId !== identity.profileId ||
    query.workspaceId !== identity.workspaceId
  ) {
    throw new Error("Activity query must match the selected workspace pair");
  }
  const options = workspaceRequestOptions(identity);
  const params = new URLSearchParams();
  if (query) {
    for (const [key, value] of Object.entries(query)) {
      if (value === undefined || value === null || value === "") {
        continue;
      }
      params.set(key, String(value));
    }
  }
  const suffix = params.size > 0 ? `?${params.toString()}` : "";
  return request<DashboardActivityResponse>(`/api/activity${suffix}`, options);
}
