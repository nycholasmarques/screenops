//go:build windows

package windows

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/nycholasmarques/screenops/internal/platform/windows/win32"
)

// SessionUsers returns the account of this process token and the user signed
// in to the session the process runs in, both as DOMAIN\user.
func SessionUsers() (process, session string, err error) {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", "", fmt.Errorf("GetTokenInformation(TokenUser): %w", err)
	}
	account, domain, _, err := tu.User.Sid.LookupAccount("")
	if err != nil {
		return "", "", fmt.Errorf("LookupAccountSid: %w", err)
	}
	user, err := win32.WTSQuerySessionString(win32.WTS_CURRENT_SESSION, win32.WTSUserName)
	if err != nil {
		return "", "", err
	}
	sdomain, err := win32.WTSQuerySessionString(win32.WTS_CURRENT_SESSION, win32.WTSDomainName)
	if err != nil {
		return "", "", err
	}
	return domain + `\` + account, sdomain + `\` + user, nil
}

// SameAccount compares DOMAIN\user names the way Windows does (case-insensitive).
func SameAccount(a, b string) bool { return strings.EqualFold(a, b) }
