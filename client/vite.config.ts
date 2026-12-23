import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// In development the API runs on :3000. Proxying keeps the client and API on
// one origin, so the session cookie is sent without any CORS setup.
const api = "http://localhost:3000";

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      "/api": api,
      "/auth": api,
      "/logout": api,
      "/health": api,
    },
  },
});
