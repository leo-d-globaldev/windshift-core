import { describe, expect, it } from 'vitest';
import { badgeOf } from './pluginBadge.js';

const origin = 'https://windshift.test';
const event = (data = {}, over = {}) => ({
  origin,
  data: { type: 'plugin:badge', extension: 'working-profile', count: 3, ...data },
  source: { location: { pathname: '/api/plugins/people/assets/badge.html' } },
  ...over,
});

describe('badgeOf', () => {
  it('marks the entry of the plugin whose page sent it', () => {
    expect(badgeOf(event(), origin)).toEqual({ id: 'plugin-people-working-profile', count: 3 });
    expect(badgeOf(event({ count: -1 }), origin)?.count).toBe(0);
  });

  it('ignores other messages, origins and pages', () => {
    expect(badgeOf(event({ type: 'plugin:resize' }), origin)).toBeNull();
    expect(badgeOf(event({}, { origin: 'https://other.test' }), origin)).toBeNull();
    expect(badgeOf(event({ count: 'many' }), origin)).toBeNull();
    expect(
      badgeOf(event({}, { source: { location: { pathname: '/dashboard' } } }), origin)
    ).toBeNull();
    expect(badgeOf(event({}, { source: null }), origin)).toBeNull();
  });
});
