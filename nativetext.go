package main

// The few texts Windows draws itself rather than the React screens: the
// tray tooltip, file-dialog filters and window titles (shown in the
// taskbar and Alt+Tab). The screens have their own catalog in
// frontend/src/i18n.

type nativeKey int

const (
	textTrayNoMatch nativeKey = iota // "ScreenOps — <profile>" has no text of its own
	textProfilesFilter
	textJSONFilter
	textIdentifyTitle
	textConfirmTitle
	textSwitcherTitle
)

var nativeTexts = map[string]map[nativeKey]string{
	"en": {
		textTrayNoMatch:    "ScreenOps — no saved profile matches the layout",
		textProfilesFilter: "ScreenOps profiles (*.json)",
		textJSONFilter:     "JSON (*.json)",
		textIdentifyTitle:  "ScreenOps — identify",
		textConfirmTitle:   "ScreenOps — keep display settings?",
		textSwitcherTitle:  "ScreenOps — switch profile",
	},
	"pt-BR": {
		textTrayNoMatch:    "ScreenOps — nenhum perfil salvo corresponde à disposição atual",
		textProfilesFilter: "Perfis do ScreenOps (*.json)",
		textJSONFilter:     "JSON (*.json)",
		textIdentifyTitle:  "ScreenOps — identificar",
		textConfirmTitle:   "ScreenOps — manter as configurações de vídeo?",
		textSwitcherTitle:  "ScreenOps — trocar de perfil",
	},
}

// uiLanguage returns the language the UI uses now (en | pt-BR); main sets
// it once the settings are loaded.
var uiLanguage = func() string { return "en" }

// text is k in the UI language. A language without the key is a bug that
// the parity test catches; English stands in at run time.
func text(k nativeKey) string {
	if s, ok := nativeTexts[uiLanguage()][k]; ok {
		return s
	}
	return nativeTexts["en"][k]
}
