// Counts that plugin pages show on their sidebar entry (`main.nav`), by entry id.
import { badgeOf } from '../navigation/pluginBadge.js';

const counts = $state({});

export const pluginBadges = {
  /** @param {string} id Sidebar entry id: `plugin-<plugin>-<extension>`. */
  get(id) {
    return counts[id] ?? 0;
  },
};

/** Listens for `plugin:badge` from any plugin page; returns the function that stops it. */
export function listenForPluginBadges() {
  const onMessage = (event) => {
    const badge = badgeOf(event, window.location.origin);
    if (badge) counts[badge.id] = badge.count;
  };
  window.addEventListener('message', onMessage);
  return () => {
    window.removeEventListener('message', onMessage);
    // Signing out keeps the page: the next user must not see these counts.
    for (const id of Object.keys(counts)) delete counts[id];
  };
}
