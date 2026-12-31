module github.com/atreus-go/app/admin

go 1.26.0

require (
	github.com/atreus-go/atreus v0.0.0
	github.com/atreus-go/idl v0.0.0
	github.com/go-kratos/kratos/v2 v2.8.2
	github.com/google/wire v0.6.0
	google.golang.org/protobuf v1.34.1
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/sys v0.49.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
	modernc.org/sqlite v1.64.0 // indirect
)

replace (
	github.com/atreus-go/atreus => ../../atreus
	github.com/atreus-go/idl => ../../idl
)
