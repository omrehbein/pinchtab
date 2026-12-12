import { useEffect, useMemo, useState } from "react";
import { Button, Input, Modal } from "../atoms";
import * as api from "../../services/api";
import type { LaunchInstanceRequest, Profile } from "../../generated/types";
import type { Workspace } from "../../services/api/workspaces";

interface Props {
  open: boolean;
  profile: Profile | null;
  onClose: () => void;
  initialMode?: "headed" | "headless";
}

const PORT_VALIDATION_ERROR =
  "Port must be a whole number between 1 and 65535.";

function shellQuote(value: string): string {
  return `'${value.replace(/'/g, `'"'"'`)}'`;
}

function normalizeLaunchPort(rawPort: string): {
  port?: string;
  error?: string;
} {
  const trimmed = rawPort.trim();
  if (!trimmed) {
    return {};
  }

  if (!/^\d+$/.test(trimmed)) {
    return { error: PORT_VALIDATION_ERROR };
  }

  const numericPort = Number(trimmed);
  if (numericPort < 1 || numericPort > 65535) {
    return { error: PORT_VALIDATION_ERROR };
  }

  return { port: String(numericPort) };
}

export default function StartInstanceModal({ open, profile, onClose, initialMode }: Props) {
  const [port, setPort] = useState("");
  const [headless, setHeadless] = useState(false);
  const [browser, setBrowser] = useState<string>("");
  const [launchError, setLaunchError] = useState("");
  const [launchLoading, setLaunchLoading] = useState(false);
  const [copyFeedback, setCopyFeedback] = useState("");
  const [workspaceList, setWorkspaceList] = useState<{ profileId: string; items: Workspace[] } | null>(null);
  const [selection, setSelection] = useState<{ profileId: string; workspaceId: string } | null>(null);
  const [workspaceError, setWorkspaceError] = useState("");
  const selectedWorkspace = open && profile?.id && profile.id === selection?.profileId && workspaceList?.profileId === profile.id
    ? workspaceList.items.find((item) => item.profileId === profile.id && item.workspaceId === selection.workspaceId)
    : undefined;
  const { port: normalizedPort, error: portError } = useMemo(
    () => normalizeLaunchPort(port),
    [port],
  );

  useEffect(() => {
    if (open) {
      setHeadless(initialMode === "headless");
      setLaunchError("");
      setCopyFeedback("");
      return;
    }

    setPort("");
    setHeadless(false);
    setBrowser("");
    setLaunchError("");
    setLaunchLoading(false);
    setCopyFeedback("");
  }, [open, profile?.id, profile?.name, initialMode]);

  useEffect(() => {
    let active = true;
    setSelection(null);
    setWorkspaceList(null);
    setWorkspaceError("");
    if (open && profile?.id) {
      const profileId = profile.id;
      api.fetchProfileWorkspaces(profileId).then(
        (items) => { if (active) setWorkspaceList({ profileId, items }); },
        (error: unknown) => { if (active) setWorkspaceError(error instanceof Error ? error.message : "Failed to load workspaces"); },
      );
    }
    return () => { active = false; };
  }, [open, profile?.id]);

  const launchCommand = useMemo(() => {
    if (!profile?.id || !selectedWorkspace) return "";

    const payload: LaunchInstanceRequest = {
      profileId: profile.id,
      mode: headless ? undefined : "headed",
      port: normalizedPort,
      browser: browser || undefined,
    };

    return `curl -X POST ${shellQuote(`${window.location.origin}/instances/start`)} -H ${shellQuote("Content-Type: application/json")} -H ${shellQuote(`X-PinchTab-Profile-Id: ${profile.id}`)} -H ${shellQuote(`X-Browser-Workspace-Id: ${selectedWorkspace.workspaceId}`)} -d ${shellQuote(JSON.stringify(payload))}`;
  }, [browser, headless, normalizedPort, profile, selectedWorkspace]);

  const handleLaunch = async () => {
    if (!profile || launchLoading) return;
    if (!profile.id) {
      setLaunchError("Profile ID missing");
      return;
    }
    if (!selectedWorkspace || selectedWorkspace.profileId !== profile.id) {
      setLaunchError("Select a workspace for this profile.");
      return;
    }
    if (portError) {
      setLaunchError(portError);
      return;
    }

    setLaunchError("");
    setLaunchLoading(true);

    try {
      const payload: LaunchInstanceRequest = {
        profileId: profile.id,
        port: normalizedPort,
        mode: headless ? undefined : "headed",
        browser: browser || undefined,
      };

      await api.launchInstance(payload, { profileId: profile.id, workspaceId: selectedWorkspace.workspaceId });
      onClose();
    } catch (e) {
      console.error("Launch failed:", e);
      const msg = e instanceof Error ? e.message : "Failed to launch instance";
      setLaunchError(msg);
    } finally {
      setLaunchLoading(false);
    }
  };

  const handleCopyCommand = async () => {
    try {
      await navigator.clipboard.writeText(launchCommand);
      setCopyFeedback("Copied!");
      setTimeout(() => setCopyFeedback(""), 2000);
    } catch {
      setCopyFeedback("Failed to copy");
      setTimeout(() => setCopyFeedback(""), 2000);
    }
  };

  return (
    <Modal
      open={open}
      onClose={() => {
        if (!launchLoading) {
          onClose();
        }
      }}
      title="🖥️ Start Profile"
      actions={
        <>
          <Button
            variant="secondary"
            disabled={launchLoading}
            onClick={onClose}
          >
            Cancel
          </Button>
          <Button
            variant="primary"
            onClick={handleLaunch}
            loading={launchLoading}
            disabled={Boolean(portError) || !selectedWorkspace}
          >
            Start
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {!profile && (
          <p role="alert" className="text-sm text-destructive">Profile unavailable.</p>
        )}
        {launchError && (
          <div className="rounded border border-destructive/50 bg-destructive/10 px-3 py-2 text-sm text-destructive">
            {launchError}
          </div>
        )}
        <div>
          <label htmlFor="launch-workspace" className="mb-1 block text-xs text-text-muted">Workspace</label>
          <select
            id="launch-workspace"
            value={selectedWorkspace?.workspaceId ?? ""}
            onChange={(e) => setSelection(profile?.id && e.target.value ? { profileId: profile.id, workspaceId: e.target.value } : null)}
            className="w-full rounded border border-border-subtle bg-bg-elevated px-3 py-2 text-sm text-text-primary"
          >
            <option value="">Select a workspace</option>
            {profile?.id && workspaceList?.profileId === profile.id && workspaceList.items.filter((item) => item.profileId === profile.id).map((item) => (
              <option key={item.workspaceId} value={item.workspaceId}>{item.label || item.workspaceId}</option>
            ))}
          </select>
          {workspaceError && <p className="mt-1 text-xs text-destructive">{workspaceError}</p>}
        </div>
        <Input
          label="Port"
          placeholder="Auto-select from configured range"
          value={port}
          onChange={(e) => setPort(e.target.value)}
        />
        {portError ? (
          <p className="-mt-2 text-xs text-destructive">{portError}</p>
        ) : (
          <p className="-mt-2 text-xs text-text-muted">
            Leave blank to auto-select a free port from the configured instance
            port range.
          </p>
        )}
        <label className="flex items-center gap-2 text-sm text-text-secondary">
          <input
            type="checkbox"
            checked={headless}
            onChange={(e) => setHeadless(e.target.checked)}
            className="h-4 w-4"
          />
          Headless (best for Docker/VPS)
        </label>

        <div>
          <label className="mb-1 block text-xs text-text-muted">Browser</label>
          <select
            value={browser}
            onChange={(e) => setBrowser(e.target.value)}
            className="w-full rounded border border-border-subtle bg-bg-elevated px-3 py-2 text-sm text-text-primary"
          >
            <option value="">Server default</option>
            <option value="chrome">Chrome</option>
            <option value="cloak">CloakBrowser</option>
            <option value="ghost-chrome">Ghost + Chrome</option>
          </select>
        </div>

        <div>
          <label className="mb-1 block text-xs text-text-muted">
            Direct launch command (backup)
          </label>
          <textarea
            readOnly
            value={launchCommand}
            className="h-20 w-full resize-none rounded border border-border-subtle bg-bg-elevated px-3 py-2 font-mono text-xs text-text-secondary"
          />
          <div className="mt-2 flex items-center gap-2">
            <Button size="sm" variant="secondary" onClick={handleCopyCommand}>
              Copy Command
            </Button>
            {copyFeedback && (
              <span className="text-xs text-success">{copyFeedback}</span>
            )}
          </div>
        </div>
      </div>
    </Modal>
  );
}
