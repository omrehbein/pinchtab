import type {
  PluginConfig,
  PluginRuntimeContext,
  ToolResult,
} from "./types.js";

// Browser state belongs to a profile-scoped Workspace, not a credential.
// Retain one acquisition outcome per owner until explicit clear or module unload.
// Never expire or evict entries into automatic credential reissuance.
type ReadyCredential = { kind: "ready"; credentialId: string; token: string };
type CredentialEntry = {
  state:
    | { kind: "pending"; promise: Promise<void> }
    | ReadyCredential
    | { kind: "terminal"; error: string };
};
const workspaceCredentials = new Map<string, CredentialEntry>();
const credentialCacheMaxEntries = 256;
const credentialResetError =
  "Workspace credential acquisition was reset; request canceled";

function workspaceKey(profileId: string, workspaceId: string): string {
  return JSON.stringify([profileId, workspaceId]);
}

function isServerTokenPath(path: string): boolean {
  const stripped = path.split("?", 1)[0];
  return stripped === "/health";
}

type CredentialResolution =
  | {
      kind: "ok";
      ownerKey: string;
      entry: CredentialEntry;
      credential: ReadyCredential;
    }
  | { kind: "no-agent" }
  | { kind: "error"; error: string };

function resolveCredentialEntry(
  ownerKey: string,
  entry: CredentialEntry,
): CredentialResolution {
  if (workspaceCredentials.get(ownerKey) !== entry) {
    return { kind: "error", error: credentialResetError };
  }
  const state = entry.state;
  if (state.kind === "ready") {
    return { kind: "ok", ownerKey, entry, credential: state };
  }
  return {
    kind: "error",
    error:
      state.kind === "terminal"
        ? state.error
        : "Workspace credential acquisition is pending",
  };
}

async function ensureWorkspaceCredential(
  cfg: PluginConfig,
  context: PluginRuntimeContext | undefined,
): Promise<CredentialResolution> {
  // Preserve the existing host-agent owner value; sessionId is attribution only.
  const workspaceId = context?.agentId?.trim();
  if (!workspaceId) return { kind: "no-agent" };
  const profileId = cfg.profileId?.trim();
  if (!profileId) {
    return {
      kind: "error",
      error: "Pinchtab plugin missing required profileId; cannot issue Workspace credential",
    };
  }
  if (!cfg.token || !cfg.baseUrl) {
    return {
      kind: "error",
      error: "Pinchtab plugin missing baseUrl or token; cannot issue Workspace credential",
    };
  }
  const ownerKey = workspaceKey(profileId, workspaceId);
  let entry = workspaceCredentials.get(ownerKey);
  if (!entry) {
    // All states count toward capacity; forgetting an outcome would permit reminting.
    if (workspaceCredentials.size >= credentialCacheMaxEntries) {
      return {
        kind: "error",
        error: "Workspace credential cache is full; explicit reset required",
      };
    }
    const reserved: CredentialEntry = {
      state: {
        kind: "pending",
        // The microtask cannot start management I/O before the entry is reserved.
        promise: Promise.resolve().then(() =>
          acquireWorkspaceCredential(cfg, profileId, workspaceId, ownerKey, reserved),
        ),
      },
    };
    workspaceCredentials.set(ownerKey, reserved);
    entry = reserved;
  }
  if (entry.state.kind === "pending") await entry.state.promise;
  return resolveCredentialEntry(ownerKey, entry);
}

async function acquireWorkspaceCredential(
  cfg: PluginConfig,
  profileId: string,
  workspaceId: string,
  ownerKey: string,
  entry: CredentialEntry,
): Promise<void> {
  const isCurrent = () => workspaceCredentials.get(ownerKey) === entry;
  const fail = (error: string) => {
    if (isCurrent()) entry.state = { kind: "terminal", error };
  };
  if (!isCurrent()) return;
  const controller = new AbortController();
  const timeout = cfg.timeoutMs ?? cfg.timeout ?? 30000;
  const timer = setTimeout(() => controller.abort(), timeout);
  try {
    const workspacesPath =
      "/profiles/" + encodeURIComponent(profileId) + "/workspaces";
    const headers = {
      Authorization: "Bearer " + cfg.token,
      "Content-Type": "application/json",
    };
    const registration = await fetch(cfg.baseUrl + workspacesPath, {
      method: "POST",
      headers,
      body: JSON.stringify({ workspaceId, label: "openclaw" }),
      signal: controller.signal,
    });
    if (!isCurrent()) return;
    // Do not return management response bodies: they can contain credentials.
    await registration.text().catch(() => "");
    if (!isCurrent()) return;
    if (!registration.ok) {
      fail("Workspace registration failed: " + registration.status);
      return;
    }
    const res = await fetch(
      cfg.baseUrl +
        workspacesPath +
        "/" +
        encodeURIComponent(workspaceId) +
        "/credentials",
      { method: "POST", headers, body: "{}", signal: controller.signal },
    );
    if (!isCurrent()) return;
    if (!res.ok) {
      await res.text().catch(() => "");
      if (!isCurrent()) return;
      fail("Workspace credential issuance failed: " + res.status);
      return;
    }
    const data = (await res.json().catch(() => null)) as {
      credentialId?: string;
      token?: string;
    } | null;
    if (!isCurrent()) return;
    if (
      typeof data?.credentialId === "string" &&
      data.credentialId &&
      typeof data.token === "string" &&
      data.token
    ) {
      entry.state = {
        kind: "ready",
        credentialId: data.credentialId,
        token: data.token,
      };
      return;
    }
    fail("Workspace credential response missing credentialId or token");
  } catch (err: any) {
    const reason =
      err?.name === "AbortError"
        ? "timed out after " + timeout + "ms"
        : "connection failed";
    // An uncertain issuance must not be retried automatically.
    fail("Workspace credential issuance failed: " + reason);
  } finally {
    clearTimeout(timer);
  }
}

export function clearPinchtabSessionCache(): void {
  // Explicit reset starts a new module-local acquisition epoch.
  workspaceCredentials.clear();
}

function buildRequestHeaders(
  context: PluginRuntimeContext | undefined,
  authorizationValue: string | undefined,
): Record<string, string> {
  const headers: Record<string, string> = {};
  if (authorizationValue) headers["Authorization"] = authorizationValue;
  if (context?.agentId) headers["X-OpenClaw-Agent-Id"] = context.agentId;
  if (context?.sessionId) headers["X-OpenClaw-Session-Id"] = context.sessionId;
  return headers;
}

/**
 * Caller must pass an already-resolved cfg (see `resolveEffectiveConfig` in session.ts).
 * The two tool entry points (`executePinchtabAction`, `executeBrowserAction`) resolve once
 * at the top and pass the resolved cfg through every subsequent call. Skipping resolution
 * here means a raw cfg with empty baseUrl/token will hit `http://localhost:9867` blindly.
 */
export async function pinchtabFetch(
  cfg: PluginConfig,
  path: string,
  opts: { method?: string; body?: unknown; rawResponse?: boolean } = {},
  context?: PluginRuntimeContext,
): Promise<any> {
  const base = cfg.baseUrl || "http://localhost:9867";
  const resolvedCfg = { ...cfg, baseUrl: base };

  return performPinchtabFetch(resolvedCfg, path, opts, context);
}

async function performPinchtabFetch(
  cfg: PluginConfig,
  path: string,
  opts: { method?: string; body?: unknown; rawResponse?: boolean },
  context: PluginRuntimeContext | undefined,
): Promise<any> {
  const base = cfg.baseUrl as string;
  const url = `${base}${path}`;
  let authorizationValue = cfg.token ? `Bearer ${cfg.token}` : undefined;
  let usedCredential: Extract<CredentialResolution, { kind: "ok" }> | undefined;

  if (!isServerTokenPath(path)) {
    const resolution = await ensureWorkspaceCredential(cfg, context);
    if (resolution.kind === "error") {
      // Fail closed: do NOT silently fall back to the server token.
      // Credential setup must succeed before browser state can be used safely.
      return { error: resolution.error };
    }
    if (resolution.kind === "ok") {
      usedCredential = resolution;
      authorizationValue = `Workspace ${resolution.credential.token}`;
    }
    // kind === "no-agent": legitimate bearer use (no agent context, e.g. CLI smoke).
  }

  const headers = buildRequestHeaders(context, authorizationValue);
  if (opts.body) headers["Content-Type"] = "application/json";

  const controller = new AbortController();
  const timeout = cfg.timeoutMs ?? cfg.timeout ?? 30000;
  const timer = setTimeout(() => controller.abort(), timeout);

  try {
    const body = opts.body ? JSON.stringify(opts.body) : undefined;
    // Recheck after acquisition awaits and immediately before browser dispatch.
    if (
      usedCredential &&
      (workspaceCredentials.get(usedCredential.ownerKey) !== usedCredential.entry ||
        usedCredential.entry.state !== usedCredential.credential)
    ) {
      return { error: credentialResetError };
    }
    const res = await fetch(url, {
      method: opts.method || (opts.body ? "POST" : "GET"),
      headers,
      body,
      signal: controller.signal,
    });

    if (
      res.status === 401 &&
      usedCredential &&
      workspaceCredentials.get(usedCredential.ownerKey) === usedCredential.entry &&
      usedCredential.entry.state === usedCredential.credential
    ) {
      // Discard this token, retain its outcome, and preserve the original response.
      usedCredential.entry.state = {
        kind: "terminal",
        error: "Workspace credential was rejected; explicit reset required",
      };
    }

    if (opts.rawResponse) return res;
    const text = await res.text();
    if (!res.ok) {
      return { error: `${res.status} ${res.statusText}`, body: text };
    }
    try {
      return JSON.parse(text);
    } catch {
      return { text };
    }
  } catch (err: any) {
    if (err?.name === "AbortError") {
      return { error: `Request timed out after ${timeout}ms: ${path}` };
    }
    return {
      error: `Connection failed: ${err?.message || err}. Is Pinchtab running at ${base}?`,
    };
  } finally {
    clearTimeout(timer);
  }
}

export function textResult(data: any): ToolResult {
  const text =
    typeof data === "string"
      ? data
      : (data?.text ?? JSON.stringify(data, null, 2));
  return { content: [{ type: "text", text }] };
}

export function imageResult(b64: string, mimeType: string): ToolResult {
  return { content: [{ type: "image", data: b64, mimeType }] };
}

export function resourceResult(
  uri: string,
  mimeType: string,
  blob: string,
): ToolResult {
  return { content: [{ type: "resource", resource: { uri, mimeType, blob } }] };
}

export function isRefToken(value: unknown): value is string {
  return typeof value === "string" && /^e\d+$/i.test(value.trim());
}

export function normalizeActionParams(input: any): any {
  const params = { ...input };
  if (!params.ref && isRefToken(params.selector)) {
    params.ref = String(params.selector).trim();
    delete params.selector;
  }
  if (typeof params.ref === "string") {
    params.ref = params.ref.trim();
  }
  return params;
}

export function actionErrorText(result: any): string {
  return `${result?.error || ""} ${result?.body || ""}`.toLowerCase();
}

const STALE_REF_PATTERNS: RegExp[] = [
  /\bstale\b/,
  /\bref\b/,
  /\bno node\b/,
  /\bunknown element\b/,
  /\bcontext canceled\b/,
  // Pinchtab backend-node failures: the cached ref points at a CDP node id
  // that's been detached/garbage-collected.
  /backend[\s-]?node/,
  /\belement not found in dom\b/,
  /\belement no longer (?:in|attached)\b/,
];

export function looksLikeStaleRef(result: any): boolean {
  if (!result?.error) return false;
  const text = actionErrorText(result);
  return STALE_REF_PATTERNS.some((re) => re.test(text));
}
