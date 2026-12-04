module jetfxp/server

go 1.27.0

toolchain go1.27.4

require (
	github.com/Microsoft/go-winio v0.6.4
	github.com/fclairamb/ftpserverlib v0.33.1
	github.com/pkg/sftp v1.13.12
	github.com/spf13/afero v1.15.0
	golang.org/x/crypto v0.59.0
	golang.org/x/sys v0.50.0
)

require (
	github.com/kr/fs v0.1.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/fclairamb/ftpserverlib => ./third_party/ftpserverlib

replace github.com/pkg/sftp => ./third_party/sftp
