/** @type {import('tailwindcss').Config} */
// Design tokens live as CSS variables in src/index.css (one set for light, one for dark);
// this file maps them to Tailwind names so components never hard-code colours.
const token = (name) => `rgb(var(--${name}) / <alpha-value>)`;

export default {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    fontSize: {
      // 11 micro, 12 meta, 14 body, 15 emphasis, 16 card title, 18 section, 24 page title, 28 figures
      "2xs": ["11px", { lineHeight: "16px" }],
      xs: ["12px", { lineHeight: "16px" }],
      sm: ["14px", { lineHeight: "22px" }],
      base: ["15px", { lineHeight: "22px" }],
      md: ["16px", { lineHeight: "24px" }],
      lg: ["18px", { lineHeight: "26px" }],
      xl: ["24px", { lineHeight: "32px", letterSpacing: "-0.02em" }],
      "2xl": ["28px", { lineHeight: "34px", letterSpacing: "-0.02em" }],
    },
    // Light weights only: medium is the strongest the design uses.
    fontWeight: { normal: "400", medium: "500" },
    extend: {
      colors: {
        canvas: token("canvas"),
        surface: { DEFAULT: token("surface"), muted: token("surface-muted") },
        line: { DEFAULT: token("line"), strong: token("line-strong") },
        edge: token("edge"),
        ink: { DEFAULT: token("ink"), muted: token("ink-muted"), faint: token("ink-faint") },
        brand: {
          DEFAULT: token("brand"),
          strong: token("brand-strong"),
          soft: token("brand-soft"),
          tint: token("brand-tint"),
        },
        green: { DEFAULT: token("green"), soft: token("green-soft") },
        amber: { DEFAULT: token("amber"), soft: token("amber-soft") },
        red: { DEFAULT: token("red"), soft: token("red-soft") },
        pink: { DEFAULT: token("pink"), soft: token("pink-soft") },
        violet: { DEFAULT: token("violet"), soft: token("violet-soft") },
        tip: { DEFAULT: token("tip"), ink: token("tip-ink") },
        code: { DEFAULT: token("code"), ink: token("code-ink") },
        track: token("track"),
        raised: token("raised"),
      },
      fontFamily: {
        sans: ['"DM Sans Variable"', "system-ui", "sans-serif"],
        mono: ["ui-monospace", "SFMono-Regular", "Menlo", "monospace"],
      },
      backgroundImage: {
        active: "radial-gradient(50% 50% at 50% 50%, rgb(var(--active-centre)) 0%, rgb(var(--active-edge)) 100%)",
      },
      borderRadius: { card: "16px", control: "10px" },
      borderWidth: { card: "1.5px" },
      boxShadow: {
        card: "0 1px 2px rgb(16 24 40 / 0.04)",
        pop: "0 8px 24px -6px rgb(16 24 40 / 0.14), 0 2px 4px rgb(16 24 40 / 0.04)",
      },
    },
  },
  plugins: [],
};
