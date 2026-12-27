<script lang="ts">
import type { Snippet } from "svelte";
import { fromAction } from "svelte/attachments";
import { portal } from "svelte-portal";
import close from "../assets/close.svg";

let {
  title = "Modal",
  visible = $bindable(true),
  closeable = true,
  children,
  footer,
}: {
  title?: string | Snippet;
  visible?: boolean;
  closeable?: boolean;
  children?: Snippet;
  footer?: Snippet;
} = $props();

let wrap: EventTarget;

let mouseDownWasOutside = false;

function handleOuter(e: MouseEvent) {
  if (e.target === wrap && mouseDownWasOutside && closeable === true)
    visible = false;
}
function handleMouseDown(e: MouseEvent) {
  const res = e.target === wrap;
  mouseDownWasOutside = res;
  return res;
}
</script>

<!-- svelte-ignore a11y_click_events_have_key_events -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class={"modalContainer " + (visible ? "" : "hidden")}
  bind:this={wrap}
  onclick={handleOuter}
  onmousedown={handleMouseDown}
  {@attach fromAction(portal, () => "body")}
>
  <div class="modal">
    <header>
      <h2>
        {#if typeof title === "string"}
          {title}
        {:else}
          {@render title()}
        {/if}
      </h2>
      {#if closeable === true}
        <button
          onclick={() => {
            visible = false;
          }}><img src={close} alt="close" /></button
        >
      {/if}
    </header>
    <div class="modalBody">
      {@render children?.()}
    </div>
    {#if footer}
      <div class="modalFooter">
        {@render footer()}
      </div>
    {/if}
  </div>
</div>

<style>
  .modalContainer {
    display: flex;
    height: 100vh;
    width: 100vw;
    position: fixed;
    top: 0px;
    left: 0px;
    justify-content: center;
    align-items: center;
    z-index: 100;
    background-color: #00000060;

    opacity: 1;
    visibility: visible;
    transition: opacity 0.2s ease-in-out, visibility 0.2s ease-in-out;
  }

  .hidden, .hidden * {
    opacity: 0;
    visibility: hidden;
    transition: opacity 0.2s ease-in-out, visibility 0s linear 0.2s;
  }

  .modal {
    background-color: var(--background);
    padding: 0.2rem;
    border-radius: 0.6rem;
    min-width: 20vw;
    min-height: 20vh;
    max-height: 90vh;
    display: flex;
    flex-direction: column;
    box-shadow: 0px 0px 1rem rgba(0, 0, 0, 0.5);
  }
  header {
    padding: 0.2rem;
    border-bottom: 1px solid var(--background-alt);
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  header h2 {
    padding: 0 0.6rem;
    user-select: none;
  }
  header button {
    padding: 0px;
    background-color: transparent;
    filter: invert() brightness(var(--icon-brightness));
  }
  .modalBody {
    padding: 1rem;
    max-width: 90vw;
    overflow-y: auto;
    flex: 1;
    min-height: 0;
  }

  .modalFooter {
    padding: 1rem;
    border-top: 1px solid var(--background-alt);
    flex-shrink: 0;
  }
</style>
