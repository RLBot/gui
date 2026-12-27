import defaultLogo from "./assets/rlbot_mono.png";
import astra from "./assets/rockethost/Astra.webp";
import chronos from "./assets/rockethost/ChronosV2.1.webp";
import daizen from "./assets/rockethost/Daizen.webp";

import kiyo from "./assets/rockethost/Kiyo3.1.webp";
import london from "./assets/rockethost/London.webp";

import ordis from "./assets/rockethost/Ordis.webp";

import wisp from "./assets/rockethost/Wispv2.webp";
import zeus from "./assets/rockethost/ZeusV3.webp";

// Use canonical server names. Versions in each group share one bundled logo.
const logoGroups: { names: string[]; logo: string }[] = [
  { names: ["Astra"], logo: astra },
  { names: ["Chronos-V2.2"], logo: chronos },
  { names: ["Daizen"], logo: daizen },
  { names: ["Kiyo-v2.2", "Kiyo-v3.0", "Kiyo-v4.0"], logo: kiyo },
  { names: ["London"], logo: london },

  { names: ["Ordis"], logo: ordis },

  { names: ["Wisp"], logo: wisp },
  { names: ["Zeus"], logo: zeus },
];

const logos = new Map(
  logoGroups.flatMap(({ names, logo }) =>
    names.map((name) => [name, logo] as const),
  ),
);

export function rocketHostLogo(name: string): string {
  return logos.get(name) ?? defaultLogo;
}

export function isDefaultRocketHostLogo(name: string): boolean {
  return !logos.has(name);
}
