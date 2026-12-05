import type { Key } from "./en";
import type { Message } from "./message";

/** Brazilian Portuguese. Terms follow the glossary in DESIGN.md. */
export const ptBR: Record<Key, Message> = {
  "nav.dashboard": "Painel",
  "nav.displays": "Monitores",
  "nav.profiles": "Perfis",
  "nav.settings": "Configurações",

  "settings.theme.title": "Tema",
  "settings.theme.dark": "Escuro",
  "settings.theme.light": "Claro",
  "settings.theme.system": "Usar a configuração do Windows",

  "settings.language.title": "Idioma",
  "settings.language.description":
    "O idioma do ScreenOps. Automático segue o idioma de exibição do Windows: português quando o Windows está em português, inglês nos demais casos.",
  "settings.language.system": "Automático ({language})",
  "settings.language.changed": "Idioma alterado.",
};
