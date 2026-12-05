//go:build windows

package windows

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

// DisplayLanguage returns the current user's Windows display language as a
// BCP 47 name such as "pt-BR". GetUserPreferredUILanguages with
// MUI_LANGUAGE_NAME lists the user's UI languages in preference order; the
// first one is the display language.
// https://learn.microsoft.com/windows/win32/api/winnls/nf-winnls-getuserpreferreduilanguages
func DisplayLanguage() (string, error) {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return "", fmt.Errorf("GetUserPreferredUILanguages: %w", err)
	}
	if len(langs) == 0 || langs[0] == "" {
		return "", errors.New("GetUserPreferredUILanguages returned no language")
	}
	return langs[0], nil
}
