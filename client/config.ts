// The API is served from the same origin as the web app: nginx proxies /api
// and /ws to the server in Docker (docker/nginx.conf), and Vite does the same
// in development (vite.config.ts). So every URL here is relative to the page,
// and nothing changes between localhost and a public domain.
const config = {
  api: {
    baseUrl: "",
  },
  // The WebSocket URL for the page's own host, wss:// when the page is
  // served over HTTPS (a browser blocks ws:// from an https:// page).
  wsUrl(): string {
    const scheme = window.location.protocol === "https:" ? "wss" : "ws";
    return `${scheme}://${window.location.host}/ws`;
  },
};

export default config;
