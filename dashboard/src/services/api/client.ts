import type { Instance } from "../../generated/types";
import { dispatchServerUnreachable } from "../auth";

const BASE = ""; // Uses proxy in dev
const DASHBOARD_SOURCE_HEADER = "X-PinchTab-Source";
const DASHBOARD_SOURCE = "dashboard";

export class ApiError extends Error {
  status: number;
  code?: string;

  constructor(message: string, status: number, code?: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError;
}

async function parseError(
  res: Response,
): Promise<{ code?: string; error?: string }> {
  return (await res
    .json()
    .catch(() => ({ code: "", error: res.statusText }))) as {
    code?: string;
    error?: string;
  };
}

export async function fetchOk(
  url: string,
  options?: RequestInit,
): Promise<Response> {
  let res: Response;
  try {
    res = await fetch(BASE + url, withDashboardSource(options));
  } catch (error) {
    dispatchServerUnreachable();
    throw error;
  }
  if (!res.ok) {
    const err = await parseError(res);
    throw new ApiError(err.error || "Request failed", res.status, err.code);
  }
  return res;
}

export async function request<T>(
  url: string,
  options?: RequestInit,
): Promise<T> {
  return (await fetchOk(url, options)).json();
}

export async function requestText(
  url: string,
  options?: RequestInit,
): Promise<string> {
  return (await fetchOk(url, options)).text();
}

export async function requestBlob(
  url: string,
  options?: RequestInit,
): Promise<Blob> {
  return (await fetchOk(url, options)).blob();
}

export function withDashboardSource(options?: RequestInit): RequestInit {
  const headers = new Headers(options?.headers);
  headers.set(DASHBOARD_SOURCE_HEADER, DASHBOARD_SOURCE);
  return {
    ...options,
    headers,
  };
}

export function normalizeInstance(instance: Instance): Instance {
  return {
    ...instance,
    mode: instance.mode ?? (instance.headless ? "headless" : "headed"),
  };
}

// createEventStream opens an EventSource and wires beforeunload cleanup.
// The caller registers its own typed listeners on the returned `es`.
export function createEventStream(url: string): {
  es: EventSource;
  unsubscribe: () => void;
} {
  const es = new EventSource(url);
  // Clean up on page unload to prevent ERR_INCOMPLETE_CHUNKED_ENCODING.
  const cleanup = () => es.close();
  window.addEventListener("beforeunload", cleanup);
  const unsubscribe = () => {
    window.removeEventListener("beforeunload", cleanup);
    es.close();
  };
  return { es, unsubscribe };
}

// subscribeJsonEvent registers a typed SSE listener that JSON-parses each event's
// data, applies an optional transform, and dispatches to handler. Malformed
// payloads are ignored. The EventSource string-event overload types the callback
// event as MessageEvent, so `e.data` is valid.
export function subscribeJsonEvent<T>(
  es: EventSource,
  event: string,
  handler: ((value: T) => void) | undefined,
  parse: (raw: unknown) => T = (raw) => raw as T,
): void {
  es.addEventListener(event, (e) => {
    try {
      handler?.(parse(JSON.parse(e.data)));
    } catch {
      // ignore malformed events
    }
  });
}
