module github.com/KiLiMe/smbshare-ui

go 1.27.3

require (
	github.com/KiLiMe/smbshare-api v0.1.0
	github.com/egoist/mygo v0.9.2
)

require (
	github.com/3xport/servesmb v1.0.2-0.20260628055724-7fe865e904fc // indirect
	github.com/ProtonMail/go-crypto v1.4.1 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/geoffgarside/ber v1.1.0 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/klauspost/compress v1.18.6 // indirect
	github.com/spf13/afero v1.15.0 // indirect
	github.com/ulikunitz/xz v0.5.15 // indirect
	go.digitalxero.dev/rpm v0.3.4 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

tool github.com/egoist/mygo/cmd/mygo

// 服务层在本机上的那份（推之前按 docs/development.md 处理）。
replace github.com/KiLiMe/smbshare-api => ../smbshare-api

// servesmb 的 fork 补丁：replace 只对「主模块」生效，所以服务层和界面这两份
// go.mod 都要写同一条，版本必须一致（deps_test.go 的 TestServesmbReplaceMatches 守）。
replace github.com/3xport/servesmb => github.com/KiLiMe/servesmb v1.0.3-smb1refuse.3

// Our fork of mygo (the branch my-go-custom-gtk3): one mygo for the whole
// workspace, so the library and `go tool mygo` are the ones wt-go builds on.
replace github.com/egoist/mygo => github.com/KiLiMe/mygo v0.9.1-0.20261204082120-680cb128acef
