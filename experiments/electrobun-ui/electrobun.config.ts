import type { ElectrobunConfig } from "electrobun";

// The prototype for docs/research/electrobun-ui-panel.md: one Go app that opens the
// panel either as a WKWebView (EBUI_MODE=webview) or as an Electrobun UI window
// (EBUI_MODE=ui). EBUI_WGPU=0 builds it without Dawn and libElectrobunUI, the way
// the shipping app is built, for the bundle-size comparison.
const wgpu = process.env.EBUI_WGPU !== "0";

export default {
  app: {
    name: wgpu ? "EBUI Panel Probe" : "EBUI Panel Probe NoWGPU",
    identifier: wgpu ? "dev.foksa.ebui-panel-probe" : "dev.foksa.ebui-panel-probe-nowgpu",
    version: "0.0.1",
  },
  runtime: {
    exitOnLastWindowClosed: false,
  },
  build: {
    mainProcess: "go",
    go: {
      package: ".",
    },
    views: {
      panel: {
        entrypoint: "panel-probe.ts",
      },
    },
    copy: {
      // the real panel page, unchanged
      "../../src/panel/index.html": "views/panel/index.html",
      "../../src/panel/index.css": "views/panel/index.css",
      "../../src/panel/logos/claude.svg": "views/panel/logos/claude.svg",
      "../../src/panel/logos/openai.svg": "views/panel/logos/openai.svg",
      "../../assets/tray-template.png": "views/assets/tray-template.png",
      // the same panel rendered with the sample state, for the Electrobun UI variant
      "panel-rendered.html": "views/panel/rendered.html",
    },
    mac: {
      bundleCEF: false,
      bundleWGPU: wgpu,
      createDmg: false,
    },
  },
  release: {
    generatePatch: false,
  },
} satisfies ElectrobunConfig;
