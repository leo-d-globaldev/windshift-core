/**
 * The sidebar entry and count of a `plugin:badge` message, or null when it is something else.
 * The plugin is taken from the address of the page that sent it, so a plugin only marks its own entries.
 * @param {{ origin: string, data: any, source: any }} event
 * @param {string} origin
 * @returns {{ id: string, count: number } | null}
 */
export function badgeOf(event, origin) {
  if (event.origin !== origin || event.data?.type !== 'plugin:badge') return null;
  const { extension, count } = event.data;
  if (typeof extension !== 'string' || !Number.isFinite(count)) return null;
  let path = '';
  try {
    path = event.source?.location?.pathname ?? '';
  } catch {
    return null;
  }
  const plugin = path.match(/^\/api\/plugins\/([A-Za-z0-9._-]+)\/assets\//)?.[1];
  return plugin
    ? { id: `plugin-${plugin}-${extension}`, count: Math.max(0, Math.floor(count)) }
    : null;
}
