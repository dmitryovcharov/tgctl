// Package tdpin keeps github.com/gotd/td in the module graph for baseline Must.
// Runtime MTProto usage lands in later features.
package tdpin

import (
	_ "github.com/gotd/td/telegram"
)

// ModulePath is the pinned gotd module path (cite/tests).
const ModulePath = "github.com/gotd/td"
