package newbot

import (
	"strings"

	"github.com/google/uuid"
)

// EnsureDurableCreate persists a new idle journal when Resolve chose create_new.
// Returns the operation_id used (generated when prep omitted one).
// Deny calling on resume — caller Must only persist creates.
func EnsureDurableCreate(opsRoot string, prep Prepared, dec Decision) (opID string, err error) {
	if dec.Action != ActionCreate {
		return "", refuse(CodeInvalidArgs, "EnsureDurableCreate requires ActionCreate")
	}
	opID = dec.OperationID
	if opID == "" {
		opID = prep.OperationID
	}
	if opID == "" {
		opID = "op-" + strings.ReplaceAll(uuid.NewString(), "-", "")
		if err := ValidateOperationID(opID); err != nil {
			return "", err
		}
	}
	jp, ip := JournalPaths(opsRoot, opID)
	_, err = CreateSession(jp, prep, opID, ip)
	if err != nil {
		return "", err
	}
	return opID, nil
}
