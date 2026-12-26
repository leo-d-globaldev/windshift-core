import { fromStore } from 'svelte/store';
import { workspacesStore } from './workspaces.svelte.js';

const SEARCH_DELAY_MS = 150;

/**
 * Search text and rows for a workspace menu. The store caches the first
 * directory page only, so while that cache is partial, typing also asks the
 * server and adds its matches to the cached rows. The caller still filters
 * the rows by the query (workspaceMenuItems does).
 */
export function createWorkspaceDirectorySearch() {
  const directory = fromStore(workspacesStore);
  let query = $state('');
  let found = $state([]);
  let generation = 0;
  let timer = null;

  const rows = $derived.by(() => {
    const cached = directory.current.regularWorkspaces;
    if (!query.trim() || found.length === 0) return cached;
    const known = new Set(cached.map((workspace) => workspace.id));
    return [...cached, ...found.filter((ws) => !ws.is_personal && !known.has(ws.id))];
  });

  function search(value) {
    query = value;
    clearTimeout(timer);
    const current = ++generation;
    const text = value.trim();
    if (!text || !directory.current.truncated) {
      found = [];
      return;
    }
    timer = setTimeout(async () => {
      const result = await workspacesStore.searchWorkspaces(text);
      if (current === generation) found = result.workspaces;
    }, SEARCH_DELAY_MS);
  }

  return {
    get query() {
      return query;
    },
    get rows() {
      return rows;
    },
    search,
  };
}
