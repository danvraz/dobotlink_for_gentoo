package packaging

import _ "embed"

//go:embed systemd/dobotlink-linux.service
var UserService string

//go:embed applications/dobotlink.desktop
var Desktop string

//go:embed applications/dobotlink-status.desktop
var StatusDesktop string
