// The panel's real view script plus a paint probe. index.ts renders the state it gets
// over RPC into #providers; once that happened, the probe waits for the frame that
// shows it and reports to the host.
import "../../src/panel/index.ts";

declare global {
  interface Window {
    __electrobunHostBridge?: { postMessage(message: string): void };
  }
}

const post = (id: string, payload: unknown) =>
  window.__electrobunHostBridge?.postMessage(JSON.stringify({ type: "message", id, payload }));

const providers = document.getElementById("providers")!;
const observer = new MutationObserver(() => {
  observer.disconnect();
  const rendered = performance.now();
  // rAF runs right before the frame that includes the render is drawn; the task
  // queued from it runs once that frame was committed.
  requestAnimationFrame(() => {
    const raf = performance.now();
    setTimeout(() => {
      post("painted", { rendered, raf, painted: performance.now() });
      if (location.hash === "#dump") {
        // `checked` is a property; innerHTML only has attributes
        document.querySelectorAll("input").forEach((i) => i.toggleAttribute("checked", i.checked));
        const body = document.body.cloneNode(true) as HTMLElement;
        body.querySelectorAll("script").forEach((s) => s.remove());
        post("dump", { html: body.innerHTML });
      }
    }, 0);
  });
});
observer.observe(providers, { childList: true });
