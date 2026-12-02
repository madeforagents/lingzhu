package app

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

//go:embed open_app_assets/vscode.svg
var openAppVSCodeSVG []byte

//go:embed open_app_assets/explorer.svg
var openAppExplorerSVG []byte

//go:embed open_app_assets/powershell.svg
var openAppPowerShellSVG []byte

// openAppIconSet holds the application logos the header and its menu show.
type openAppIconSet struct {
	vscode     *ui.SVG
	explorer   *ui.SVG
	powershell *ui.SVG
}

// openAppIcons are the embedded logos, parsed once at startup.
var openAppIcons = openAppIconSet{
	vscode:     ui.MustParseSVG(openAppVSCodeSVG),
	explorer:   ui.MustParseSVG(openAppExplorerSVG),
	powershell: ui.MustParseSVG(openAppPowerShellSVG),
}
