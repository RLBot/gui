<script lang="ts">
import { draggable, droppable, type DragDropState } from "@thisux/sveltednd";
import { Browser } from "@wailsio/runtime";
import { flip, type AnimationConfig, type FlipParams } from "svelte/animate";
import { fromAction } from "svelte/attachments";
import { fade, type TransitionConfig } from "svelte/transition";
import { BotInfo, HumanInfo, PsyonixBotInfo } from "../../../bindings/gui";
import type { DraggablePlayer } from "../..";
import cannotAutoRunIcon from "../../assets/cannot_play.svg";
import closeIcon from "../../assets/close.svg";
import duplicateIcon from "../../assets/duplicate.svg";
import editIcon from "../../assets/edit.svg";
import warningIcon from "../../assets/exclamation-triangle-fill.svg";
import defaultIcon from "../../assets/rlbot_mono.png";
import { iconThumbnailUrl } from "../../icon-url";
import PlayerOverridesModal from "./PlayerOverridesModal.svelte";

let {
  team,
  onDrop,
  items = $bindable(),
  globalAutoStart = $bindable(true),
  duplicateAgentIds = new Set<string>(),
}: {
  team: "blue" | "orange";
  onDrop: (state: DragDropState<string>) => void;
  items: DraggablePlayer[];
  globalAutoStart: boolean;
  duplicateAgentIds: Set<string>;
} = $props();

function remove(id: string) {
  items = items.filter((x) => x.id !== id);
}

// Skip flip animations for rows that are scrolled out of view. Large teams
// otherwise create an animation for every row on each add or remove.
let visibleBounds: { container: Element; top: number; bottom: number } | null =
  null;

function flipInView(
  node: Element,
  fromTo: { from: DOMRect; to: DOMRect },
  params?: FlipParams,
): AnimationConfig {
  if (!params?.duration) {
    return { duration: 0 };
  }
  const container = node.closest(".bots");
  if (container) {
    if (!visibleBounds || visibleBounds.container !== container) {
      const bounds = container.getBoundingClientRect();
      visibleBounds = { container, top: bounds.top, bottom: bounds.bottom };
      queueMicrotask(() => {
        if (visibleBounds?.container === container) {
          visibleBounds = null;
        }
      });
    }
    if (
      fromTo.to.bottom < visibleBounds.top ||
      fromTo.to.top > visibleBounds.bottom
    ) {
      return { duration: 0 };
    }
  }
  return flip(node, fromTo, params);
}

// Let clicks pass through a row that is fading out so it cannot block the row
// that is moving into its place.
function fadeOut(
  node: Element,
  params: { duration?: number },
): TransitionConfig {
  const animation = fade(node, params);
  return {
    ...animation,
    css: (t, u) => `${animation.css?.(t, u) ?? ""}; pointer-events: none;`,
  };
}

function dupe(id: string) {
  const index = items.findIndex((x) => x.id === id);
  if (index !== -1) {
    // Create a copy with a new ID
    const newItem = {
      ...items[index],
      overrides: { ...items[index].overrides },
      id: crypto.randomUUID(), // Generate a new unique ID
    };
    // Insert the new item after the original
    items = [...items.slice(0, index + 1), newItem, ...items.slice(index + 1)];
  }
}

// Long team lists skip row animations so that adding and removing bots stays
// responsive when many rows are present.
const ANIMATION_ITEM_LIMIT = 20;
const animationDuration = $derived(
  items.length > ANIMATION_ITEM_LIMIT ? 0 : 100,
);

let editedPlayer: DraggablePlayer | undefined = $state(undefined);
let showEditPrompt = $state(false);

async function showEditModal(d: DraggablePlayer) {
  if (d) {
    editedPlayer = d;
    showEditPrompt = true;
  }
}

function botAgentIdWarning(d: DraggablePlayer): string | null {
  if (!(d.info instanceof BotInfo)) return null;

  const agentId = d.info.config.settings.agentId;

  if (!agentId) {
    return "Empty agent id found. Please add an agent_id field with a unique value to the bot's toml file.";
  }

  if (duplicateAgentIds.has(d.info.config.settings.agentId)) {
    return `Duplicate agent id "${agentId}" found in another active config`;
  }

  return null;
}

function reasonsForManualStart(d: DraggablePlayer): string[] {
  let reasons: string[] = [];
  if (d.info instanceof BotInfo) {
    if (!globalAutoStart) reasons.push("Auto-start disabled in Extra");
    if (!d.info.config.settings.runCommand)
      reasons.push("No run_command declared");
    if (!d.overrides.autoStart) reasons.push("Auto-start disabled for bot");
  }
  return reasons;
}

function canAutoStart(d: DraggablePlayer): boolean {
  return reasonsForManualStart(d).length === 0;
}

function hasOverrides(d: DraggablePlayer): boolean {
  return (
    d.overrides.name !== null ||
    !d.overrides.autoStart ||
    d.overrides.loadout != null
  );
}
</script>

<div class="teamBotList">
  <p
      class="placeholder"
      style={items.length == 0
          ? ""
          : "opacity: 0;z-index: -999"}
  >
      Drop bots here...
  </p>
  <div
    class="bots"
  >
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    {#each items as bot (bot.id)}
      {const warningText = $derived(botAgentIdWarning(bot))}

      <div
        class="botContainer"
        {@attach fromAction(droppable<string>, () => ({
          // Stable ids keep drop zones intact when rows are added or removed.
          container: `${team}_${bot.id}`,
          callbacks: { onDrop },
        }))}
        animate:flipInView={{ duration: animationDuration }}
        in:fade={{ duration: animationDuration }}
        out:fadeOut={{ duration: animationDuration }}
      >
        <div
          class="bot blurred"
          {@attach fromAction(draggable, () => ({
            container: team,
            dragData: bot.id,
            interactive: ["button"],
          }))}
          onclick={e => e.stopPropagation()}
        >
          <img
            src={iconThumbnailUrl(bot.icon) || defaultIcon}
            alt="icon"
            loading="lazy"
            style={ /* Fix light and dark theme for default icon */
              (!bot.icon || bot.info instanceof HumanInfo)
              ? "filter: brightness(var(--icon-brightness))" : ""
            }
          />
          <p>{bot.overrides.name === null ? bot.displayName : bot.overrides.name}</p>
          {#if bot.uniquePathSegment}
            <span class="unique-bot-identifier">({bot.uniquePathSegment})</span>
          {/if}
          {#if warningText}
          <a href="https://wiki.rlbot.org/v5/botmaking/config-files/#bot-script-config-files" onclick={(event) => { event.preventDefault(); Browser.OpenURL(event.currentTarget.href); }} target="_blank">
            <img src={warningIcon} class="duplicate-agent-icon" alt={warningText} title={warningText} />
          </a>
          {/if}
          {#if !canAutoStart(bot)}
            <img class="bot-icon" src={cannotAutoRunIcon} alt="No auto-run" title={`Must be launched manually (${reasonsForManualStart(bot).join("; ")})`}>
          {/if}
          <div style="flex: 1;"></div>
          {#if !bot.tags.includes("human")}
            <button class="duplicate" title="Duplicate" onclick={dupe.bind(null, bot.id)}>
              <img src={duplicateIcon} alt="Dupe">
            </button>
          {/if}
          {#if bot.info instanceof BotInfo || bot.info instanceof PsyonixBotInfo}
            <button class={hasOverrides(bot) ? "edit has-overrides" : "edit"} title="Edit" onclick={() => showEditModal(bot)}>
              <img src={editIcon} alt="Edit">
            </button>
          {/if}
          <button class="close" onclick={remove.bind(null, bot.id)}>
            <img src={closeIcon} alt="X" />
          </button>
        </div>
      </div>
    {/each}
    <div class="emptyDroppable" {@attach fromAction(droppable<string>, () => ({
      container: `${team}_end`,
      callbacks: { onDrop }
    }))}></div>
  </div>
</div>

<PlayerOverridesModal bind:player={editedPlayer} bind:visible={showEditPrompt} />

<style>
  * {
    user-select: none;
    -webkit-user-select: none;
  }
  .teamBotList {
    overflow: auto;
    height: 100%;
    min-height: 8rem;
    max-height: 12rem;
    display: flex;
    flex-direction: column;
    position: relative;
  }
  :global(.dragging) {
    opacity: 0.75;
  }
  .placeholder {
    position: absolute;
    top: 50%;
    left: 50%;
    transform: translate(-50%, -50%);
    font-size: 1.1rem;
    font-style: italic;
    opacity: 0.8;
    max-width: 90%;
    width: max-content;
    transition: 100ms;
  }
  .bots {
    display: flex;
    flex-direction: column;
    min-height: 100%;
    overflow-y: auto;
  }
  .emptyDroppable {
    flex: 1;
    width: 100%;
    min-height: 1rem;
    z-index: 2;
  }
  .botContainer {
    padding: 0.6rem;
    padding-bottom: 0;
  }
  .bot {
    display: flex;
    align-items: center;
    background-color: var(--background-alt);
    height: 2.25rem;
    padding: 0.2rem;
    gap: 0.5rem;
    border-radius: 0.2rem;
    cursor: grab;
  }
  .bot img {
    height: 2rem;
    width: auto;
    -webkit-user-drag: none;
  }
  .bot:not(:hover) :is(.duplicate, .edit) {
    visibility: hidden;
  }
  .has-overrides img {
    visibility: visible;
  }
  .close, .duplicate, .edit {
    background-color: transparent;
    height: 100%;
    padding: 0;
  }
  .duplicate {
    padding: 0 .1rem;
  }
  :is(.close, .duplicate, .edit) img {
    height: 100%;
    width: auto;
    filter: invert() brightness(var(--icon-brightness));
  }
  :is(.has-overrides) img {
    filter: invert(68%) sepia(66%) saturate(2755%) hue-rotate(360deg) brightness(103%) contrast(104%);
  }
  .bot-icon {
    background-color: transparent;
    padding: 0 .1rem;
    margin: .4rem 0;
    height: 100%;
    width: auto;
    filter: invert(60%);
  }
  .unique-bot-identifier {
    color: #868686;
  }
  .duplicate-agent-icon {
    max-height: 1.5rem;
    /* filter calculated with https://codepen.io/sosuke/pen/Pjoqqp */
    filter: invert(83%) sepia(55%) saturate(4490%) hue-rotate(5deg) brightness(103%) contrast(102%);
  }
</style>
