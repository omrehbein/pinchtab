import { useEffect, useState } from "react";
import * as api from "../../services/api";
import type { InstanceTab } from "../../types";

export function useAllTabs(
  profileId?: string,
  workspaceId?: string,
  refreshKey?: number,
): InstanceTab[] {
  const key =
    profileId?.trim() && workspaceId?.trim()
      ? api.workspaceKey({ profileId, workspaceId })
      : "";
  const [result, setResult] = useState<{ key: string; tabs: InstanceTab[] }>();

  useEffect(() => {
    if (!key || !profileId || !workspaceId) return;
    let cancelled = false;
    setResult(undefined);
    void api
      .fetchAllTabs({ profileId, workspaceId })
      .then((response) => {
        if (!cancelled) {
          setResult({ key, tabs: response });
        }
      })
      .catch(() => {
        if (!cancelled) {
          setResult(undefined);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [key, profileId, workspaceId, refreshKey]);

  return result?.key === key ? result.tabs : [];
}
