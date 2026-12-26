import { get } from 'svelte/store';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { workspacesStore } from './workspaces.svelte.js';

const mocks = vi.hoisted(() => ({ getPage: vi.fn() }));

vi.mock('../api/workspaces.js', () => ({ workspaces: { getPage: mocks.getPage } }));

// The shape /rest/api/v2/workspaces answers with.
const page = (data, totalItems) => ({
  data,
  pagination: { page: 1, page_size: 200, total_items: totalItems, total_pages: 2 },
});

afterEach(() => {
  workspacesStore.clear();
  mocks.getPage.mockReset();
});

describe('workspacesStore', () => {
  it('reports a partial cache when the directory has more rows than the first page', async () => {
    mocks.getPage.mockResolvedValue(page([{ id: 1, name: 'Alpha' }], 250));

    await workspacesStore.load();

    expect(get(workspacesStore).total).toBe(250);
    expect(get(workspacesStore).truncated).toBe(true);
  });

  it('reports a complete cache when the first page holds the whole directory', async () => {
    mocks.getPage.mockResolvedValue(page([{ id: 1, name: 'Alpha' }], 1));

    await workspacesStore.load();

    expect(get(workspacesStore).truncated).toBe(false);
  });

  it('returns the number of server matches with a search', async () => {
    mocks.getPage.mockResolvedValue(page([{ id: 9, name: 'Time Off' }], 31));

    const result = await workspacesStore.searchWorkspaces('time');

    expect(result).toEqual({ workspaces: [{ id: 9, name: 'Time Off' }], total: 31 });
  });
});
