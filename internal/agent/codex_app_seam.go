package agent

import "github.com/matt-wright86/mardi-gras/internal/codexapp"

// UseCodexTransport replaces how LaunchCodexApp reaches `codex app-server`
// (by default it spawns the binary) and returns a function that restores the
// previous behaviour. It exists so tests in other packages can drive a launch
// or a resume against a scripted server, with no codex binary and no model
// call.
func UseCodexTransport(f func(LaunchCodexAppOptions) (codexapp.Transport, *codexapp.SubprocessTransport, error)) (restore func()) {
	prev := codexTransportFactory
	codexTransportFactory = f
	return func() { codexTransportFactory = prev }
}
