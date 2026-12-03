module github.com/1molchuan/1molchuan-code/desktop-native

go 1.27.4

replace github.com/1molchuan/1molchuan-code/server => ../server

require (
	connectrpc.com/connect/v2 v2.0.2
	github.com/1molchuan/1molchuan-code/server v0.0.0
	github.com/egoist/mygo v0.11.1
)

require (
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)
