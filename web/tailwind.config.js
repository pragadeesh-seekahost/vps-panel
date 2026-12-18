/** @type {import('tailwindcss').Config} */
// Design tokens live as CSS variables in src/index.css; this file maps them
// to Tailwind names so components never hard-code colours or radii.
const token = (name) => `rgb(var(--${name}) / <alpha-value>)`;

export default {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    // Five sizes: caption, body, title, heading, display. xs/sm/lg/xl/3xl are
    // the only names; base and 2xl alias body and heading.
    fontSize: {
      xs: ["13px", { lineHeight: "18px" }],
      sm: ["15px", { lineHeight: "22px" }],
      base: ["15px", { lineHeight: "22px" }],
      lg: ["17px", { lineHeight: "24px" }],
      xl: ["22px", { lineHeight: "28px", letterSpacing: "-0.01em" }],
      "2xl": ["22px", { lineHeight: "28px", letterSpacing: "-0.01em" }],
      "3xl": ["30px", { lineHeight: "36px", letterSpacing: "-0.02em" }],
      // Page titles and the dashboard's opening line, set in the serif: the
      // one typographic gesture of the design.
      "4xl": ["36px", { lineHeight: "44px", letterSpacing: "-0.015em" }],
    },
    fontWeight: { normal: "400", medium: "500", semibold: "600" },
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
        sea: { DEFAULT: token("sea"), soft: token("sea-soft") },
        plum: { DEFAULT: token("plum"), soft: token("plum-soft") },
        sun: { DEFAULT: token("sun"), soft: token("sun-soft") },
        coral: { DEFAULT: token("coral"), soft: token("coral-soft") },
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
        sans: ['"Instrument Sans Variable"', "ui-sans-serif", "system-ui", "sans-serif"],
        serif: ['"Newsreader Variable"', "ui-serif", "Georgia", "serif"],
        mono: ["ui-monospace", "SFMono-Regular", "Menlo", "monospace"],
      },
      boxShadow: {
        // Only things that float above the page cast a shadow: menus, dialogs, tips.
        pop: "0 1px 3px rgb(30 32 29 / 0.06), 0 12px 32px -12px rgb(30 32 29 / 0.18)",
      },
    },
  },
  plugins: [],
};
