import babel from "@rolldown/plugin-babel";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react, { reactCompilerPreset } from "@vitejs/plugin-react";
import { msw } from "msw/vite";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [
    tanstackRouter({
      target: "react",
      // Compile routes before tests start so first visits don't time out in CI.
      autoCodeSplitting: !process.env.VITEST,
    }),
    react(),
    babel({
      plugins: ["babel-plugin-relay"],
      presets: [reactCompilerPreset()],
    }),
    tailwindcss(),
    msw(),
  ],
  resolve: { tsconfigPaths: true },
  server: {
    // Vite checks both the file path and the raw import used by the mocks.
    fs: {
      allow: [".", "../graph/schema.graphql", "../graph/schema.graphql?raw"],
    },
    proxy: { "/graphql": "http://127.0.0.1:8080" },
  },
  build: {
    outDir: "dist/site",
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            {
              name: "relay",
              test: /node_modules\/(react-relay|relay-runtime)\//,
            },
          ],
        },
      },
    },
  },
  test: { environment: "jsdom", include: ["src/**/*.test.{ts,tsx}"] },
});
