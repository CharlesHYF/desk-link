module github.com/CharlesHYF/desk-link/apps/desktop

go 1.26.6

ignore ./frontend/node_modules

require (
	connectrpc.com/connect v1.21.1
	github.com/CharlesHYF/desk-link/packages/core v0.0.0
	github.com/CharlesHYF/desk-link/packages/proto v0.0.0
	github.com/stretchr/testify v1.12.1
	github.com/wailsapp/wails/v3 v3.1.0
)

require (
	github.com/coder/websocket v1.8.14 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/term v0.46.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

replace github.com/CharlesHYF/desk-link/packages/core => ../../packages/core

replace github.com/CharlesHYF/desk-link/packages/proto => ../../packages/proto
