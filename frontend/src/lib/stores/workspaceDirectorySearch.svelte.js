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
    // The server's row wins: the cached one may still have an old name.
    const byId = new Map(cached.map((workspace) => [workspace.id, workspace]));
    for (const workspace of found) {
      if (!workspace.is_personal) byId.set(workspace.id, workspace);
    }
    return [...byId.values()];
  });

  function search(value) {
    query = value;
    clearTimeout(timer);
    const current = ++generation;
    const text = value.trim();
    if (!text) {
      found = [];
      return;
    }
    timer = setTimeout(async () => {
      // Whether the cache is partial is only known once the directory is loaded.
      await workspacesStore.load();
      if (current !== generation || !directory.current.truncated) return;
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
