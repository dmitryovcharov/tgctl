// Package tdpin keeps github.com/gotd/td in the module graph for baseline Must.
// Runtime MTProto usage lands in later features.
package tdpin

import (
	_ "github.com/gotd/td/telegram"
	_ "github.com/gotd/td/telegram/updates"

	"tgctl/internal/gotdinbox"
)

// ModulePath is the pinned gotd module path (cite/tests).
const ModulePath = gotdinbox.ModulePath

// ExactVersion is the spike-locked gotd/td version (Must match go.mod).
const ExactVersion = gotdinbox.ExactPin
