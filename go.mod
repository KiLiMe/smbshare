module github.com/KiLiMe/smbshare

go 1.27.3

require (
	github.com/3xport/servesmb v1.0.2-0.20260628055724-7fe865e904fc
	github.com/hirochachacha/go-smb2 v1.1.0
	github.com/spf13/afero v1.15.0
	github.com/vivaui/viva v0.7.2-0.20261219014726-e46c6ecf8dc7
	golang.org/x/sys v0.50.0
)

require (
	github.com/dsnet/compress v0.0.0-20171208185109-cc9eb1d7ad76 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/geoffgarside/ber v1.1.0 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

tool github.com/vivaui/viva/cmd/viva

replace github.com/3xport/servesmb => github.com/KiLiMe/servesmb v1.0.3-smb1refuse.3

replace github.com/vivaui/viva => github.com/KiLiMe/viva v0.0.0-20261230012805-1abf7e199c5e
