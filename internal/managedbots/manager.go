package managedbots

// Capability is the closed set for manager can_manage_bots (Must 2).
type Capability int

const (
	// CapabilityUnknown is unset / unproven — Exact refuse (Deny silent allow).
	CapabilityUnknown Capability = iota
	// CapabilityDenied is proven can_manage_bots=false.
	CapabilityDenied
	// CapabilityAllowed is proven can_manage_bots=true from RightsSource.
	CapabilityAllowed
)

// RightsSource proves manager can_manage_bots from the actual manager
// (session / MTProto probe). Deny caller CLI self-assertion as proof.
type RightsSource interface {
	ProbeCanManageBots() (Capability, error)
}

// StaticRights is a test/harness RightsSource with a fixed Capability.
type StaticRights struct {
	Cap Capability
}

// ProbeCanManageBots implements RightsSource.
func (s StaticRights) ProbeCanManageBots() (Capability, error) {
	return s.Cap, nil
}

// Manager is the bind surface after rights were probed (not caller-asserted).
type Manager struct {
	CanManageBots Capability
}

// ResolveManager probes rights and builds Manager. Nil source → Unknown.
func ResolveManager(src RightsSource) (Manager, error) {
	if src == nil {
		return Manager{CanManageBots: CapabilityUnknown}, nil
	}
	cap, err := src.ProbeCanManageBots()
	if err != nil {
		return Manager{}, err
	}
	return Manager{CanManageBots: cap}, nil
}

// RequireCanManageBots Exact-refuses managers without proven can_manage_bots.
func RequireCanManageBots(m Manager) error {
	switch m.CanManageBots {
	case CapabilityAllowed:
		return nil
	case CapabilityDenied, CapabilityUnknown:
		return refuse(CodeManagerCannotManageBots,
			"manager lacks can_manage_bots (Exact refuse)")
	default:
		return refuse(CodeManagerCannotManageBots,
			"manager can_manage_bots capability unknown")
	}
}
