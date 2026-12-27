import { describe, expect, it } from 'vitest';
import { workspaceMenuItems } from './workspaceMenu.js';

const t = (key) => key;
const texts = (items) => items.filter((item) => item.type === 'text').map((item) => item.text);

describe('workspaceMenuItems', () => {
  it('says that nothing matches when a search leaves an empty list', () => {
    expect(texts(workspaceMenuItems([], 'zzz', () => {}, t))).toEqual(['nav.noWorkspacesMatch']);
  });

  it('says that there are no workspaces when nothing was searched', () => {
    expect(texts(workspaceMenuItems([], '', () => {}, t))).toEqual(['nav.noWorkspacesFound']);
  });
});
