package envelope

// Exit codes — SSOT with docs/exit-codes.md (cli-output-contract).
const (
	ExitSuccess  = 0
	ExitFailed   = 1 // internal / invariant breach
	ExitRefused  = 2 // args · local validation · safe-continue-not-proven
	ExitExternal = 3 // Telegram / network / external service (status=failed)
)

// ExternalCodes are failed codes that map to exit 3 (not 1).
// Deny treating these as ExitRefused / “input error”.
var ExternalCodes = map[string]struct{}{
	"telegram_rpc":      {},
	"telegram_flood":    {},
	"network_error":     {},
	"external_service":  {},
}

// ExitFor maps status+code → process exit (Must 2).
func ExitFor(status Status, code string) int {
	switch status {
	case StatusSuccess:
		return ExitSuccess
	case StatusRefused:
		return ExitRefused
	case StatusFailed:
		if _, ok := ExternalCodes[code]; ok {
			return ExitExternal
		}
		return ExitFailed
	default:
		return ExitFailed
	}
}
