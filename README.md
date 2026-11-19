# zed

Zed is an all-in-one repo of packages to create web apps using go as web assembly to programatically build gui,
with backend repos to serve and handle the app.
Go utility and GUI libraries, in a single module: `github.com/torlangballe/zed`.

- **[zutil](zutil)** — general utilities: strings, geometry, logging, files, HTTP, RPC, SQL, scheduling, users and more.
- **[zui](zui)** — the Zetrus GUI framework, compiled to a web assembly binary.
	It is for creating web apps programatically, but can also build GUI based on structs and their zui field tags, using the ```zfields``` package.

```sh
go get github.com/torlangballe/zed
```

## Server Example:
A minimal backend that serves a zui web assembly app, and handles RPC calls from it:

```go
//go:build server

package main

import (
	"github.com/gorilla/mux"
	"github.com/torlangballe/zed/zui/zapp"
	"github.com/torlangballe/zed/zutil/xrpc"
	"github.com/torlangballe/zed/zutil/znamedfuncs"
	"github.com/torlangballe/zed/zutil/znet"
	"github.com/torlangballe/zed/zutil/zrest"
	"github.com/torlangballe/zed/zutil/zwebsocket"
)

// HelloCalls has methods the gui can call with RPC, as "HelloCalls.Greet".
type HelloCalls struct{}

func (HelloCalls) Greet(name string, reply *string) error {
	*reply = "Hello " + name
	return nil
}

func main() {
	router := mux.NewRouter()
	executor := znamedfuncs.NewExecutor()
	executor.Register(HelloCalls{})

	xrpc.MainRPC = xrpc.NewRPC()
	xrpc.MainRPC.Executor = executor
	xrpc.MainRPC.ConnectServerFunc = func(serverID string) (*zwebsocket.Server, error) {
		return xrpc.MainRPC.MakeServer(zrest.AppURLPrefix+"zrpc/", 0, false, router) // websocket on /zrpc/, where the gui connects
	}
	xrpc.MainRPC.SetServer(xrpc.MainServerID)
	xrpc.MainRPC.Start()

	zapp.Init(executor)                             // set executor for rpc, and setup www directory and zapp www directory as file serve sources.
	zapp.ServeZUIWasm(router, false, nil)           // Start the serving
	znet.ServeHTTPInBackground(":8080", "", router) // no certificate stub path, so plain http
	select {}
}
```

Build and run the server with the `server` build tag:

```sh
go build -tags server -o server
```

It serves http://localhost:8080, with the gui expected in `www/main.wasm`.

## GUI Example:
A minimal gui with a button that calls `HelloCalls.Greet` on the server above, and shows the reply in a label:

```go
//go:build zui

package main

import (
	"github.com/torlangballe/zed/zui/zapp"
	"github.com/torlangballe/zed/zui/zbutton"
	"github.com/torlangballe/zed/zui/zcontainer"
	"github.com/torlangballe/zed/zui/zlabel"
	"github.com/torlangballe/zed/zui/zpresent"
	"github.com/torlangballe/zed/zutil/xrpc"
	"github.com/torlangballe/zed/zutil/zgeo"
)

func main() {
	zapp.New()
	zapp.SetUIDefaults(0) // 0 connects RPC to /zrpc/ on the port the page was served from

	label := zlabel.New("Press Greet")
	button := zbutton.New("Greet")
	button.SetPressedHandler("", 0, func() {
		go func() { // RPC calls block, so don't make them in a gui event handler
			var reply string
			err := xrpc.MainCaller().Call("HelloCalls.Greet", "zed", &reply)
			if err != nil {
				reply = err.Error()
			}
			label.SetText(reply)
		}()
	})
	stack := zcontainer.StackViewVert("root")
	stack.Add(button, zgeo.TopLeft)
	stack.Add(label, zgeo.TopLeft)

	zpresent.PresentView(stack, zpresent.AttributesDefault())
	select {}
}
```

Build the gui with the `zui` build tag to `www/main.wasm`, then run the server and open http://localhost:8080:

```sh
GOOS=js GOARCH=wasm go build -tags zui -o www/main.wasm
./server
```

## Build tags

Server and gui code live side by side in the same packages, and are separated with build tags:

| Tag      | Used for                       | Build with |
|----------|--------------------------------|------------|
| `server` | Backend code                   | `go build -tags server` |
| `zui`    | Gui code, compiled to wasm     | `GOOS=js GOARCH=wasm go build -tags zui` |

A plain `go build ./...` with no tags is expected to fail, as some packages only
compile with one of the tags.

## File naming

File names show which build a file belongs to. New files should follow the same rules:

| File name     | Built for                  | Needs a `//go:build` line? |
|---------------|----------------------------|----------------------------|
| `x_server.go` | server                     | Yes: `//go:build server` |
| `x_ui.go`     | gui                        | Yes: `//go:build zui` |
| `x_js.go`     | wasm only                  | No, Go applies `_js` from the file name |
| `x!js.go`     | everything except wasm     | Yes: `//go:build !js` (Go doesn't understand `!` in a file name; it's only a hint for readers) |

Tags can be combined, e.g. `//go:build !js && zui` for native (non-wasm) gui code.

## Testing

```sh
go test -tags server ./...
GOOS=js GOARCH=wasm go build -tags zui ./zui/...   # check the gui compiles
```

## Known issues

- `zui/zvideo` doesn't compile for wasm (`zview.SetElementRect` is undefined).
- `zutil/zrest`'s `TestCalls` sometimes fails when run with the whole suite; it passes when run alone.

## License

[Mozilla Public License 2.0](LICENSE)
