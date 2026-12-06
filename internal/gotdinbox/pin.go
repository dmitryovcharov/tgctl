package gotdinbox

// ExactPin is the gotd/td module version this spike locks (Must 1).
// Must match go.mod require github.com/gotd/td — Deny drift without re-running the spike.
const ExactPin = "v0.176.0"

// ModulePath is the module path under test.
const ModulePath = "github.com/gotd/td"
