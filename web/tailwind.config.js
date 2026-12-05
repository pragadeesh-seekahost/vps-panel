/** @type {import('tailwindcss').Config} */
// Design tokens live as CSS variables in src/index.css; this file maps them
// to Tailwind names so components never hard-code colours or radii.
const token = (name) => `rgb(var(--${name}) / <alpha-value>)`;

export default {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    // One family, five sizes: caption, body, title, heading, display.
    // xs/sm/lg/xl/3xl are the only names; base and 2xl alias body and heading.
    fontSize: {
      xs: ["13px", { lineHeight: "18px" }],
      sm: ["15px", { lineHeight: "22px" }],
      base: ["15px", { lineHeight: "22px" }],
      lg: ["17px", { lineHeight: "24px" }],
      xl: ["22px", { lineHeight: "28px", letterSpacing: "-0.01em" }],
      "2xl": ["22px", { lineHeight: "28px", letterSpacing: "-0.01em" }],
      "3xl": ["30px", { lineHeight: "36px", letterSpacing: "-0.02em" }],
      // Page titles and headline numbers: large and light, the one bold
      // typographic gesture of the design.
      "4xl": ["44px", { lineHeight: "50px", letterSpacing: "-0.03em" }],
    },
    fontWeight: { light: "300", normal: "400", medium: "500", semibold: "600" },
    extend: {
      colors: {
        canvas: token("canvas"),
        surface: { DEFAULT: token("surface"), raised: token("surface-raised"), sunken: token("surface-sunken") },
        line: { DEFAULT: token("line"), strong: token("line-strong") },
        ink: { DEFAULT: token("ink"), muted: token("ink-muted"), faint: token("ink-faint") },
        accent: {
          DEFAULT: token("accent"),
          strong: token("accent-strong"),
          soft: token("accent-soft"),
          ink: token("accent-ink"),
        },
        good: { DEFAULT: token("good"), ink: token("good-ink") },
        warn: { DEFAULT: token("warn"), ink: token("warn-ink") },
        bad: { DEFAULT: token("bad"), ink: token("bad-ink") },
      },
      borderRadius: {
        card: "var(--radius-card)",
        tile: "var(--radius-tile)",
        control: "var(--radius-control)",
        pill: "9999px",
      },
      fontFamily: {
        sans: ['"DM Sans Variable"', "ui-sans-serif", "system-ui", "sans-serif"],
        mono: ["ui-monospace", "SFMono-Regular", "Menlo", "monospace"],
      },
      boxShadow: {
        // Soft lift for glass cards; pop for floating menus and the search pill.
        card: "0 1px 2px rgb(23 32 27 / 0.04), 0 12px 32px -18px rgb(43 70 38 / 0.22)",
        pop: "0 2px 6px rgb(23 32 27 / 0.06), 0 24px 48px -20px rgb(43 70 38 / 0.35)",
        glow: "0 1px 0 0 rgb(255 255 255 / 0.18) inset",
      },
    },
  },
  plugins: [],
};
