import { useEffect, useRef, useState } from "react";
import { Button } from "../components/atoms";
import { useAppStore } from "../stores/useAppStore";
import type {
  Workspace,
  WorkspaceCredential,
  WorkspaceIdentity,
} from "../services/api/workspaces";
import {
  fetchWorkspace,
  fetchWorkspaceCredentials,
  revokeWorkspaceCredential,
  workspaceKey,
} from "../services/api/workspaces";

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
  const [selectionLocked, setSelectionLocked] = useState(false);
  const [detailIdentity, setDetailIdentity] = useState(selected);
  useEffect(() => {
    if (!selectionLocked) setDetailIdentity(selected);
  }, [selected?.profileId, selected?.workspaceId, selectionLocked]);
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
        disabled={selectionLocked}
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
          disabled={selectionLocked}
          key={workspaceKey(workspace)}
          aria-pressed={
            !!detailIdentity &&
            workspaceKey(detailIdentity) === workspaceKey(workspace)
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
      {detailIdentity && (
        <WorkspaceDetails
          key={workspaceKey(detailIdentity)}
          identity={detailIdentity}
          onDeliveryLockChange={setSelectionLocked}
        />
      )}
    </div>
  );
}

function WorkspaceDetails({
  identity,
  onDeliveryLockChange,
}: {
  identity: WorkspaceIdentity;
  onDeliveryLockChange: (locked: boolean) => void;
}) {
  const [workspace, setWorkspace] = useState<Workspace>();
  const [credentials, setCredentials] = useState<WorkspaceCredential[]>([]);
  const delivery = useAppStore((state) => state.credentialDelivery);
  const issueDelivery = useAppStore((state) => state.issueCredentialDelivery);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [revision, setRevision] = useState(0);
  const active = useRef(false);
  const pending = useRef(false);
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
    };
  }, []);
  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError("");
    Promise.all([fetchWorkspace(identity), fetchWorkspaceCredentials(identity)])
      .then(([owner, items]) => {
        if (cancelled) return;
        setWorkspace(owner);
        setCredentials(items);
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
  }, [identity.profileId, identity.workspaceId, revision]);
  useEffect(() => {
    onDeliveryLockChange(busy || !!delivery);
  }, [busy, delivery, onDeliveryLockChange]);
  const mutate = async (credentialId?: string) => {
    if (pending.current || useAppStore.getState().credentialDelivery) return;
    pending.current = true;
    onDeliveryLockChange(true);
    setBusy(true);
    setError("");
    try {
      if (credentialId !== undefined) {
        await revokeWorkspaceCredential(identity, credentialId);
        if (active.current)
          setCredentials((current) =>
            current.map((item) =>
              item.credentialId === credentialId
                ? { ...item, status: "revoked" }
                : item,
            ),
          );
      } else {
        await issueDelivery(identity);
        if (active.current) setRevision((value) => value + 1);
      }
    } catch (err) {
      if (active.current)
        setError(
          (err instanceof Error ? err.message : "Credential operation failed") +
            ". The result may be uncertain; refresh credentials before another operation.",
        );
    } finally {
      pending.current = false;
      if (active.current) setBusy(false);
    }
  };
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
      <h4>Credentials ({credentials.length})</h4>
      <p className="text-text-muted">
        Credentials grant access to this Workspace. Revoking one does not remove
        the Workspace, its tabs, or other credentials.
      </p>
      <div className="flex gap-2">
        <Button
          size="sm"
          disabled={busy || loading || !!delivery || !workspace}
          onClick={() => void mutate()}
        >
          Issue credential
        </Button>
        <Button
          size="sm"
          variant="secondary"
          disabled={busy || loading}
          onClick={() => setRevision((value) => value + 1)}
        >
          Refresh credentials
        </Button>
      </div>
      {credentials.map((credential) => (
        <div
          key={credential.credentialId}
          className="space-y-1 border-t border-border-subtle pt-2"
        >
          <span className="block break-all">
            Credential: {credential.credentialId}
          </span>
          <span>{credential.status}</span>
          <Button
            size="sm"
            variant="secondary"
            disabled={
              busy || loading || !!delivery || credential.status !== "active"
            }
            onClick={() => void mutate(credential.credentialId)}
          >
            Revoke credential
          </Button>
        </div>
      ))}
    </section>
  );
}
