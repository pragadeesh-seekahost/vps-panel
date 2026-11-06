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
    },
    fontWeight: { normal: "400", medium: "500", semibold: "600" },
    extend: {
      colors: {
        canvas: token("canvas"),
        surface: { DEFAULT: token("surface"), raised: token("surface-raised"), sunken: token("surface-sunken") },
        line: { DEFAULT: token("line"), strong: token("line-strong") },
        ink: { DEFAULT: token("ink"), muted: token("ink-muted"), faint: token("ink-faint") },
        accent: { DEFAULT: token("accent"), strong: token("accent-strong"), ink: token("accent-ink") },
        good: token("good"),
        warn: token("warn"),
        bad: token("bad"),
      },
      borderRadius: {
        card: "var(--radius-card)",
        control: "var(--radius-control)",
        pill: "9999px",
      },
      fontFamily: {
        sans: ['"DM Sans Variable"', "ui-sans-serif", "system-ui", "sans-serif"],
        mono: ["ui-monospace", "SFMono-Regular", "Menlo", "monospace"],
      },
      boxShadow: {
        // Flat surfaces: structure comes from the slate steps and borders.
        card: "0 1px 0 0 rgb(255 255 255 / 0.025) inset",
        glow: "0 1px 0 0 rgb(255 255 255 / 0.14) inset",
      },
    },
  },
  plugins: [],
};
