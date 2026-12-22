/** @type {import('tailwindcss').Config} */
const token = (name) => `rgb(var(--${name}) / <alpha-value>)`;
export default {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    fontSize: {
      // 11 label-caps-free micro, 12 meta, 13 body, 14 emphasis, 15 card title, 18 section, 24 page title, 28 figures
      "2xs": ["11px", { lineHeight: "16px" }],
      xs: ["12px", { lineHeight: "16px" }],
      sm: ["13px", { lineHeight: "20px" }],
      base: ["14px", { lineHeight: "20px" }],
      md: ["15px", { lineHeight: "22px" }],
      lg: ["18px", { lineHeight: "26px" }],
      xl: ["24px", { lineHeight: "32px", letterSpacing: "-0.02em" }],
      "2xl": ["28px", { lineHeight: "34px", letterSpacing: "-0.02em" }],
    },
    extend: {
      colors: {
        canvas: token("canvas"),
        surface: { DEFAULT: token("surface"), muted: token("surface-muted") },
        line: { DEFAULT: token("line"), strong: token("line-strong") },
        ink: { DEFAULT: token("ink"), muted: token("ink-muted"), faint: token("ink-faint") },
        brand: { DEFAULT: token("brand"), strong: token("brand-strong"), soft: token("brand-soft"), tint: token("brand-tint") },
        green: { DEFAULT: token("green"), soft: token("green-soft") },
        amber: { DEFAULT: token("amber"), soft: token("amber-soft") },
        red: { DEFAULT: token("red"), soft: token("red-soft") },
        pink: { DEFAULT: token("pink"), soft: token("pink-soft") },
        violet: { DEFAULT: token("violet"), soft: token("violet-soft") },
      },
      fontFamily: { sans: ['"Inter Variable"', "system-ui", "sans-serif"], mono: ["ui-monospace", "SFMono-Regular", "Menlo", "monospace"] },
      borderRadius: { card: "16px", control: "10px" },
      boxShadow: {
        card: "0 1px 2px rgb(16 24 40 / 0.04)",
        pop: "0 8px 24px -6px rgb(16 24 40 / 0.14), 0 2px 4px rgb(16 24 40 / 0.04)",
        brand: "0 4px 12px -2px rgb(5 112 227 / 0.35)",
      },
    },
  },
  plugins: [],
};
