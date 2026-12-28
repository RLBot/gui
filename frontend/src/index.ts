import SuperJSON from "superjson";
import { mount } from "svelte";
import {
  BotInfo,
  HumanInfo,
  LoadoutConfig,
  type PlayerJs,
  PsyonixBotInfo,
} from "../bindings/gui";
import App from "./App.svelte";

// Production builds minify class names. Give each class a fixed identifier
// so SuperJSON does not serialize the minified class name.
SuperJSON.registerClass(BotInfo, "BotInfo");
SuperJSON.registerClass(PsyonixBotInfo, "PsyonixBotInfo");
SuperJSON.registerClass(HumanInfo, "HumanInfo");
SuperJSON.registerClass(LoadoutConfig, "LoadoutConfig");

const app = mount(App, {
  target: document.body,
  // props: {
  //   name: "world",
  // },
});

export function parseJSON<T>(item: string | null): T | null {
  if (item === null) {
    return null;
  }

  try {
    return JSON.parse(item);
  } catch (e) {
    console.warn("JSON Parse error", e);
    return null;
  }
}

export function parseSuperJSON<T>(item: string | null): T | null {
  if (item === null) {
    return null;
  }

  try {
    return SuperJSON.parse<T>(item);
  } catch (e) {
    const migrated = parseLegacyPlayers(item);
    if (migrated) {
      return migrated as T;
    }

    console.warn("SuperJSON Parse error", e);
    return null;
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function hasLegacyClassIdentifier(value: unknown): boolean {
  if (Array.isArray(value)) {
    if (value[0] === "class" && value[1] === "e") {
      return true;
    }
    return value.some(hasLegacyClassIdentifier);
  }

  if (isRecord(value)) {
    return Object.values(value).some(hasLegacyClassIdentifier);
  }

  return false;
}

// Release 1 minified all registered classes to the name "e". SuperJSON stored
// that name in local storage and deserialized every player as a LoadoutConfig,
// so the GUI sent bots as human players. Rebuild the class instances from the
// stored fields.
function parseLegacyPlayers(item: string): DraggablePlayer[] | null {
  let data: unknown;
  try {
    data = JSON.parse(item);
  } catch {
    return null;
  }

  if (
    !isRecord(data) ||
    !Array.isArray(data.json) ||
    !isRecord(data.meta) ||
    !hasLegacyClassIdentifier(data.meta.values)
  ) {
    return null;
  }

  const players: DraggablePlayer[] = [];
  for (const value of data.json) {
    if (!isRecord(value)) {
      return null;
    }

    const infoData = isRecord(value.info) ? value.info : {};
    const info =
      "config" in infoData || "tomlPath" in infoData
        ? BotInfo.createFrom(infoData)
        : "skill" in infoData || "name" in infoData
          ? PsyonixBotInfo.createFrom(infoData)
          : HumanInfo.createFrom(infoData);

    const overridesData = isRecord(value.overrides) ? value.overrides : {};
    const loadoutData = isRecord(overridesData.loadout)
      ? overridesData.loadout
      : null;

    players.push({
      ...(value as unknown as DraggablePlayer),
      info,
      overrides: {
        name:
          typeof overridesData.name === "string" ? overridesData.name : null,
        loadout: loadoutData ? LoadoutConfig.createFrom(loadoutData) : null,
        autoStart: overridesData.autoStart !== false,
      },
    });
  }

  return players;
}

export interface PlayerFieldOverrides {
  name: string | null;
  loadout: LoadoutConfig | null;
  autoStart: boolean;
}

export interface DraggablePlayer {
  id: string;
  displayName: string;
  icon: string;
  info: BotInfo | PsyonixBotInfo | HumanInfo;
  tags: string[];
  uniquePathSegment?: string;
  overrides: PlayerFieldOverrides;
}

export interface ToggleableScript {
  id: string;
  displayName: string;
  icon: string;
  info: BotInfo;
  tags: string[];
  uniquePathSegment?: string;
}

export function draggablePlayerToPlayerJs(d: DraggablePlayer): PlayerJs {
  if (d.info instanceof BotInfo) {
    const player = BotInfo.createFrom(structuredClone(d.info));
    // Apply overrides
    player.config.settings.name =
      d.overrides.name ?? player.config.settings.name;
    player.loadout = d.overrides.loadout ?? d.info.loadout;
    if (!d.overrides.autoStart) {
      player.config.settings.runCommand = "";
      player.config.settings.runCommandLinux = "";
    }
    // We don't need to know the icon to start a bot.
    // This fixes oversized requests that result in a CORS error on windows (WebView2)
    player.icon = "";

    return {
      sort: "rlbot",
      player: player,
    };
  }

  if (d.info instanceof PsyonixBotInfo) {
    const player = PsyonixBotInfo.createFrom(structuredClone(d.info));
    // Apply overrides
    player.name = d.overrides.name ?? ""; // Empty names are replaced with random names for Psyonix bots
    player.loadout = d.overrides.loadout ?? d.info.loadout;

    return {
      sort: "psyonix",
      player: player,
    };
  }

  return {
    sort: "human",
    player: d.info,
  };
}

export default app;
