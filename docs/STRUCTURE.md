# Project layout

- `main.go` starts Wails and passes the release version to the backend. The linker still sets `main.currentVersion`.
- `backend/` contains the standalone application and its local HTTP server.
- `core/` contains the database drivers and connection manager. It retains the public `AssetsFS` and `RenderIndexHTML` functions for consumers such as condui.
- `vault/` and `sshtunnel/` retain their existing Go import paths.
- `frontend/` contains the React and Vite project. Wails generates bindings here. Git ignores bindings, dependencies and build output.

Build the frontend before compiling Go. The embed directive in `frontend/assets.go` reads `dist/` relative to that file. See the [build instructions](../README.md#building).
