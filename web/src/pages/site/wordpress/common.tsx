export const locales = [
  { value: "en_US", label: "English (US)" },
  { value: "en_GB", label: "English (UK)" },
  { value: "de_DE", label: "Deutsch" },
  { value: "fr_FR", label: "Français" },
  { value: "es_ES", label: "Español" },
  { value: "it_IT", label: "Italiano" },
  { value: "nl_NL", label: "Nederlands" },
  { value: "pt_BR", label: "Português (Brasil)" },
  { value: "pl_PL", label: "Polski" },
  { value: "tr_TR", label: "Türkçe" },
  { value: "ru_RU", label: "Русский" },
  { value: "hi_IN", label: "हिन्दी" },
  { value: "ta_IN", label: "தமிழ்" },
  { value: "ja", label: "日本語" },
  { value: "zh_CN", label: "简体中文" },
  { value: "ar", label: "العربية" },
];

export type Shown = { title: string; items: { label: string; value: string; secret?: boolean }[] };
