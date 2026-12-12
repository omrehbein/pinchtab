export const SERVER_UNREACHABLE_EVENT = "pinchtab-server-unreachable";

export function dispatchServerUnreachable(): void {
  window.dispatchEvent(new Event(SERVER_UNREACHABLE_EVENT));
}

export function sameOriginUrl(url: string): string {
  const absolute = new URL(url, window.location.origin);
  return absolute.pathname + absolute.search;
}
