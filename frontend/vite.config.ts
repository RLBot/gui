import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

export default defineConfig(({ mode }) => ({
    plugins: [svelte()],
    assetsInclude: ["**/*.csv"],
    build: {
        sourcemap: mode === "development" ? "inline" : false,
        assetsInlineLimit: 0,
    },
}));
