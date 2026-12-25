import IconBook from '@tabler/icons-svelte-runes/icons/book';
import IconCalendar from '@tabler/icons-svelte-runes/icons/calendar';
import IconClock from '@tabler/icons-svelte-runes/icons/clock';
import IconFlag from '@tabler/icons-svelte-runes/icons/flag';
import IconFolderSearch from '@tabler/icons-svelte-runes/icons/folder-search';
import IconMessage2Plus from '@tabler/icons-svelte-runes/icons/message-2-plus';
import IconPackage from '@tabler/icons-svelte-runes/icons/package';
import IconSettings from '@tabler/icons-svelte-runes/icons/settings';
import IconSitemap from '@tabler/icons-svelte-runes/icons/sitemap';
import IconUsers from '@tabler/icons-svelte-runes/icons/users';

/**
 * @typedef {Object} NavItem
 * @property {string} id
 * @property {any} icon
 * @property {string} labelKey   i18n key resolved at render time via t().
 * @property {string} href
 * @property {string[]} activeViews  Route view names that highlight this item.
 * @property {string} [permission]   Key on permissionStore that must be truthy to show.
 * @property {boolean} [grouped]     Rarely used: shown in the sidebar's "More" menu.
 */

/** @type {NavItem[]} */
export const mainNavItems = [
  {
    id: 'collections',
    icon: IconFolderSearch,
    labelKey: 'nav.collections',
    href: '/collections',
    activeViews: ['collections-list'],
    grouped: true,
  },
  {
    id: 'time',
    icon: IconClock,
    labelKey: 'nav.timeAndProjects',
    href: '/time',
    activeViews: ['time'],
    grouped: true,
  },
  {
    id: 'milestones',
    icon: IconFlag,
    labelKey: 'nav.milestones',
    href: '/milestones',
    activeViews: ['milestones', 'milestone-detail'],
    grouped: true,
  },
  {
    id: 'iterations',
    icon: IconCalendar,
    labelKey: 'nav.iterations',
    href: '/iterations',
    activeViews: ['iterations', 'iteration-detail'],
    grouped: true,
  },
  {
    id: 'logbook',
    icon: IconBook,
    labelKey: 'nav.knowledgeBase',
    href: '/logbook',
    activeViews: ['logbook', 'logbook-document'],
    permission: 'canAccessLogbook',
  },
  {
    id: 'assets',
    icon: IconPackage,
    labelKey: 'nav.assets',
    href: '/assets',
    activeViews: ['assets', 'asset-detail'],
    permission: 'canAccessAssets',
  },
  {
    id: 'portal-hub',
    icon: IconMessage2Plus,
    labelKey: 'nav.portalHub',
    href: '/channels',
    activeViews: ['hub', 'hub-inbox', 'channels'],
    permission: 'canAccessPortalHub',
    grouped: true,
  },
  {
    id: 'organizations',
    icon: IconUsers,
    labelKey: 'nav.organizations',
    href: '/organizations',
    activeViews: ['organizations'],
    permission: 'canAccessCustomers',
    grouped: true,
  },
  {
    id: 'teams',
    icon: IconSitemap,
    labelKey: 'nav.teams',
    href: '/teams',
    activeViews: ['teams-list', 'team-detail'],
  },
];

/** @type {NavItem[]} */
export const bottomNavItems = [
  {
    id: 'admin',
    icon: IconSettings,
    labelKey: 'nav.admin',
    href: '/admin',
    activeViews: ['admin'],
    permission: 'canAccessAdmin',
  },
];
