/** @vitest-environment jsdom */

import '@testing-library/jest-dom/vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { workspacesStore } from '../stores/workspaces.svelte.js';
import WorkspaceBreadcrumbs from './WorkspaceBreadcrumbs.svelte';

const mocks = vi.hoisted(() => ({ getPage: vi.fn() }));

vi.mock('../api/workspaces.js', () => ({ workspaces: { getPage: mocks.getPage } }));
vi.mock('../stores/i18n.svelte.js', () => ({ t: (key) => key }));

const workspace = (id, name, more = {}) => ({ id, name, key: `W${id}`, active: true, ...more });
const page = (data, totalItems = data.length) => ({
  data,
  pagination: { page: 1, page_size: 200, total_items: totalItems, total_pages: 1 },
});

const cached = [workspace(1, 'Alpha'), workspace(2, 'Time Tracking')];
const timeOff = workspace(223, 'Time Off');

/** The first page as the directory answers it, then `search(query)` for searches. */
function serve(totalItems, /** @type {(query: string) => any} */ search = () => page([])) {
  mocks.getPage.mockImplementation(async (filters) =>
    filters.search ? search(filters.search) : page(cached, totalItems)
  );
}

const searches = () =>
  mocks.getPage.mock.calls.map(([filters]) => filters.search).filter((query) => query);
const titles = () =>
  screen.queryAllByTestId('workspace-dropdown-item').map((row) => row.textContent.trim());

async function openAndType(query) {
  await workspacesStore.load();
  render(WorkspaceBreadcrumbs);
  await fireEvent.click(screen.getByTestId('workspace-breadcrumb-picker'));
  const input = await screen.findByPlaceholderText('nav.searchWorkspaces');
  await fireEvent.input(input, { target: { value: query } });
  return input;
}

beforeEach(() => {
  mocks.getPage.mockReset();
});

afterEach(() => {
  cleanup();
  workspacesStore.clear();
});

describe('WorkspaceBreadcrumbs search', () => {
  it('finds a workspace that is not on the cached first page', async () => {
    serve(250, () => page([timeOff]));

    await openAndType('Time off');

    await waitFor(() => expect(titles()).toEqual(['Time Off']));
    expect(searches()).toEqual(['Time off']);
  });

  it('does not ask the server when the whole directory is cached', async () => {
    serve(2);

    await openAndType('Time');
    await new Promise((resolve) => setTimeout(resolve, 250));

    expect(titles()).toEqual(['Time Tracking']);
    expect(searches()).toEqual([]);
  });

  it('keeps the cached matches when the server search fails', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    serve(250, () => Promise.reject(new Error('offline')));

    await openAndType('Time');
    await waitFor(() => expect(searches()).toEqual(['Time']));
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(titles()).toEqual(['Time Tracking']);
  });

  it('leaves personal workspaces out of the server matches', async () => {
    serve(250, () => page([timeOff, workspace(300, 'Time of Leo', { is_personal: true })]));

    await openAndType('Time of');

    await waitFor(() => expect(titles()).toEqual(['Time Off']));
  });

  it('searches once for the last text typed', async () => {
    serve(250, () => page([timeOff]));

    const input = await openAndType('Tim');
    await fireEvent.input(input, { target: { value: 'Time o' } });

    await waitFor(() => expect(titles()).toEqual(['Time Off']));
    expect(searches()).toEqual(['Time o']);
  });

  it('ignores a slow answer to an earlier text', async () => {
    let answerFirst = () => {};
    serve(250, (query) =>
      query === 'Tim'
        ? new Promise((resolve) => {
            answerFirst = () => resolve(page([workspace(400, 'Time o clock')]));
          })
        : page([timeOff])
    );

    const input = await openAndType('Tim');
    await waitFor(() => expect(searches()).toEqual(['Tim']));
    await fireEvent.input(input, { target: { value: 'Time o' } });
    await waitFor(() => expect(titles()).toEqual(['Time Off']));
    answerFirst();
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(titles()).toEqual(['Time Off']);
  });

  it('finds a cached workspace by the name the server has now', async () => {
    serve(250, () => page([workspace(1, 'Time Off')]));

    await openAndType('Time off');

    await waitFor(() => expect(titles()).toEqual(['Time Off']));
  });

  it('searches the server when the text was typed before the directory arrived', async () => {
    let answerDirectory = () => {};
    mocks.getPage.mockImplementation((filters) =>
      filters.search
        ? Promise.resolve(page([timeOff]))
        : new Promise((resolve) => {
            answerDirectory = () => resolve(page(cached, 250));
          })
    );
    const loading = workspacesStore.load();
    render(WorkspaceBreadcrumbs);
    await fireEvent.click(screen.getByTestId('workspace-breadcrumb-picker'));
    const input = await screen.findByPlaceholderText('nav.searchWorkspaces');
    await fireEvent.input(input, { target: { value: 'Time off' } });
    await new Promise((resolve) => setTimeout(resolve, 200));
    answerDirectory();
    await loading;

    await waitFor(() => expect(titles()).toEqual(['Time Off']));
  });
});
