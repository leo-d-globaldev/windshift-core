<script>
  import Tooltip from '../components/Tooltip.svelte';
  import { t } from '../stores/i18n.svelte.js';

  let {
    icon: Icon,
    label,
    href = null,
    onclick = null,
    isActive = false,
    expanded = false,
    variant = 'default',
    tooltipSuffix = '',
    shortcut = '',
    /** A count of things waiting for the user; 0 shows nothing. */
    badge = 0,
    id = undefined
  } = $props();

  // Collapsed buttons center the icon so alignment survives narrow columns
  // (Linux reserve scrollbars shrink the collapsed rail to ~32px buttons).
  const baseClasses = $derived(
    expanded
      ? 'relative w-full px-3 h-10 rounded flex items-center justify-start text-left cursor-pointer'
      : 'relative w-full h-10 rounded flex items-center justify-center cursor-pointer'
  );

  const variantClasses = $derived(
    variant === 'primary'
      ? 'bg-[var(--ds-interactive)] bg-primary text-white text-sm font-medium transition'
      : variant === 'accent'
        ? `nav-button nav-button-accent ${isActive ? 'nav-button-selected' : ''}`
      : `nav-button ${isActive ? 'nav-button-selected' : ''}`
  );

  const badgeText = $derived(badge > 99 ? '99+' : String(badge));
  const accessibleLabel = $derived(badge > 0 ? `${label} (${badge})` : label);
  const shortcutKeys = $derived(shortcut.trim().split(/\s+/).filter(Boolean));
</script>

{#snippet badgeMark()}
  {#if badge > 0}
    <span class="nav-badge" class:nav-badge-corner={!expanded} data-testid="nav-badge" aria-hidden="true">{badgeText}</span>
  {/if}
{/snippet}

<Tooltip content="{accessibleLabel}{tooltipSuffix}" placement="right" disabled={expanded}>
  {#if href}
    <a
      {id}
      {href}
      {onclick}
      class="{baseClasses} {variantClasses}"
      aria-label={accessibleLabel}
      aria-current={isActive ? 'page' : undefined}
    >
      <Icon class="w-5 h-5 flex-shrink-0" />
      {#if expanded}<span class="ml-3 min-w-0 flex-1 overflow-hidden text-ellipsis whitespace-nowrap text-sm">{label}</span>{/if}
      {@render badgeMark()}
      {#if expanded && shortcut}
        <span
          class="nav-shortcut"
          title={t('commandPalette.pressToOpen', { shortcut })}
          aria-label={t('commandPalette.pressToOpen', { shortcut })}
        >
          {#each shortcutKeys as key, index (`${key}-${index}`)}
            <kbd class="nav-shortcut-key">{key}</kbd>
          {/each}
        </span>
      {/if}
    </a>
  {:else}
    <button
      {id}
      {onclick}
      class="{baseClasses} {variantClasses}"
      aria-label={accessibleLabel}
    >
      <Icon class="w-5 h-5 flex-shrink-0" />
      {#if expanded}<span class="ml-3 min-w-0 flex-1 overflow-hidden text-ellipsis whitespace-nowrap">{label}</span>{/if}
      {@render badgeMark()}
      {#if expanded && shortcut}
        <span
          class="nav-shortcut"
          title={t('commandPalette.pressToOpen', { shortcut })}
          aria-label={t('commandPalette.pressToOpen', { shortcut })}
        >
          {#each shortcutKeys as key, index (`${key}-${index}`)}
            <kbd class="nav-shortcut-key">{key}</kbd>
          {/each}
        </span>
      {/if}
    </button>
  {/if}
</Tooltip>

<style>
  .nav-badge {
    flex-shrink: 0;
    min-width: 18px;
    margin-left: 8px;
    padding: 0 5px;
    border-radius: 9px;
    background: var(--ds-background-danger-bold, #c9372c);
    color: #fff;
    font-size: 11px;
    font-weight: 600;
    line-height: 18px;
    text-align: center;
  }

  .nav-badge-corner {
    position: absolute;
    top: 2px;
    right: 2px;
    min-width: 16px;
    margin-left: 0;
    padding: 0 4px;
    line-height: 16px;
    font-size: 10px;
  }
</style>
