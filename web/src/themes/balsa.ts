import { defineTheme } from "../components/ui/theme";

const cjk = ["PingFang TC", "Noto Sans TC", "Microsoft JhengHei", "sans-serif"];

/** lss: Balsa's flat preset, with Funnel type and quiet solid surfaces. */
export const balsaTheme = defineTheme({
  id: "balsa",
  name: "lss",
  extends: "modern-flat",
  options: {
    typography: "modern",
    shape: "subtle",
    size: "compact",
    spacing: "balanced",
    border: "soft",
    elevation: "none",
    motion: "balanced",
    material: "solid",
  },
  overrides: {
    tokens: {
      // small things are sharp, containers softer, switches and tags round
      radius: { control: 6, surface: 10, panel: 14, badge: 999, toggle: 999 },
      typography: {
        titleFonts: ["Funnel Display Variable", ...cjk],
        bodyFonts: ["Funnel Sans Variable", ...cjk],
        controlFonts: ["Funnel Sans Variable", ...cjk],
      },
    },
  },
});
