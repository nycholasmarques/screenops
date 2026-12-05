# ScreenOps installer texts, one LangString per language (included by project.nsi after MUI_LANGUAGE, read as
# UTF-8). The pages themselves are translated by NSIS's own language files.

LangString WailsWin10Required ${LANG_ENGLISH} "This product is only supported on Windows 10 (Server 2016) and later."
LangString WailsWin10Required ${LANG_PORTUGUESEBR} "Este produto só funciona no Windows 10 (Server 2016) ou mais recente."

LangString WailsArchitectureNotSupported ${LANG_ENGLISH} "This product can't be installed on the current Windows architecture. Supports: ${ARCH}"
LangString WailsArchitectureNotSupported ${LANG_PORTUGUESEBR} "Este produto não pode ser instalado nesta arquitetura do Windows. Arquiteturas suportadas: ${ARCH}"

LangString WailsInstallWebView ${LANG_ENGLISH} "Installing: WebView2 Runtime"
LangString WailsInstallWebView ${LANG_PORTUGUESEBR} "Instalando: WebView2 Runtime"

LangString ClosingApp ${LANG_ENGLISH} "Closing ScreenOps if it is running"
LangString ClosingApp ${LANG_PORTUGUESEBR} "Fechando o ScreenOps, se estiver aberto"

LangString DeleteData ${LANG_ENGLISH} "Also delete your ScreenOps profiles, settings and logs?$\r$\n$\r$\n${DATA_DIR}$\r$\n${LOGS_DIR}$\r$\n$\r$\nChoose No to keep them for a later install."
LangString DeleteData ${LANG_PORTUGUESEBR} "Apagar também os perfis, as configurações e os logs do ScreenOps?$\r$\n$\r$\n${DATA_DIR}$\r$\n${LOGS_DIR}$\r$\n$\r$\nEscolha Não para mantê-los para uma próxima instalação."
