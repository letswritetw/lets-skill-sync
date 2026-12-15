import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import tailwindcss from "@tailwindcss/vite";

// The build lands inside the Go module and is embedded into the lss binary,
// so installing lss never needs Node.
export default defineConfig({
  plugins: [vue(), tailwindcss()],
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  build: { outDir: "../internal/app/ui/dist", emptyOutDir: true },
  // `npm run dev` talks to a running `lss ui --port 18765`
  server: { proxy: { "/api": { target: "http://127.0.0.1:18765", changeOrigin: true } } },
});
