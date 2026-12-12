import { useEffect, useState } from "react";
import { Button } from "../components/atoms";
import type { Workspace, WorkspaceIdentity } from "../services/api/workspaces";
import { fetchWorkspace, workspaceKey } from "../services/api/workspaces";

interface Props {
  profileWorkspaces: Workspace[];
  selected?: WorkspaceIdentity;
  error: string;
  loading: boolean;
  onSelect: (workspace?: WorkspaceIdentity) => void;
  onRefresh: () => void;
}

export default function WorkspacePanel({
  profileWorkspaces,
  selected,
  error,
  loading,
  onSelect,
  onRefresh,
}: Props) {
  const workspaces = [
    ...new Map(
      profileWorkspaces.map((workspace) => [
        workspaceKey(workspace),
        workspace,
      ]),
    ).values(),
  ];
  return (
    <div className="space-y-3 p-4">
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-semibold">
          Workspaces ({workspaces.length})
        </h2>
        <Button
          size="sm"
          variant="secondary"
          onClick={onRefresh}
          disabled={loading}
        >
          Refresh
        </Button>
      </div>
      {error && (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      )}
      {loading && (
        <p role="status" className="text-xs">
          Loading Workspaces…
        </p>
      )}
      <button
        type="button"
        className="text-sm text-primary"
        onClick={() => onSelect()}
      >
        All Workspaces
      </button>
      {!loading && !error && workspaces.length === 0 && (
        <p className="text-sm text-text-muted">No registered Workspaces.</p>
      )}
      {workspaces.map((workspace) => (
        <button
          type="button"
          key={workspaceKey(workspace)}
          aria-pressed={
            !!selected &&
            workspaceKey(selected) === workspaceKey(workspace)
          }
          onClick={() => onSelect(workspace)}
          className="block w-full rounded border border-border-subtle p-2 text-left text-xs"
        >
          <strong className="block">
            {workspace.label || workspace.workspaceId}
          </strong>
          <span className="block break-all">
            Profile: {workspace.profileId}
          </span>
          <span className="block break-all">
            Workspace: {workspace.workspaceId}
          </span>
        </button>
      ))}
      {selected && (
        <WorkspaceDetails key={workspaceKey(selected)} identity={selected} />
      )}
    </div>
  );
}

function WorkspaceDetails({ identity }: { identity: WorkspaceIdentity }) {
  const [workspace, setWorkspace] = useState<Workspace>();
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError("");
    fetchWorkspace(identity)
      .then((owner) => {
        if (!cancelled) setWorkspace(owner);
      })
      .catch((err) => {
        if (!cancelled)
          setError(
            err instanceof Error
              ? err.message
              : "Failed to load Workspace details",
          );
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [identity.profileId, identity.workspaceId]);
  return (
    <section
      aria-label="Workspace details"
      className="space-y-3 border-t border-border-subtle pt-3 text-xs"
    >
      <h3 className="font-semibold">Workspace details</h3>
      <p className="break-all">Profile: {identity.profileId}</p>
      <p className="break-all">Workspace: {identity.workspaceId}</p>
      {loading && <p role="status">Loading details…</p>}
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
      {workspace && (
        <p>
          {workspace.status} · {workspace.browser || "default browser"}
        </p>
      )}
    </section>
  );
}
