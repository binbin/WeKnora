package service

import (
	"context"
	"slices"
	"strings"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

const (
	kbSelectionModeSelected = "selected"
	kbSelectionModeNone     = "none"
)

// filterKBIDsForAgentOrg drops KB IDs the bound agent's OrgUnit cannot
// currently read. Agents without an OrgUnit keep the input list so
// historical publish bindings stay usable.
func filterKBIDsForAgentOrg(
	ctx context.Context,
	kbService interfaces.KnowledgeBaseService,
	agent *types.CustomAgent,
	kbIDs []string,
) []string {
	if agent == nil || len(kbIDs) == 0 {
		return kbIDs
	}
	orgUnitID := strings.TrimSpace(agent.OrgUnitID)
	if orgUnitID == "" {
		return kbIDs
	}
	if kbService == nil {
		return nil
	}
	ctx = types.WithOrgUnitID(ctx, orgUnitID)
	filtered, err := kbService.FilterReadableKnowledgeBaseIDs(ctx, kbIDs)
	if err != nil {
		return nil
	}
	return filtered
}

// agentSelectionAllowsKB reports whether the agent's configured selection
// includes the knowledge base, before the live org-visibility check.
func agentSelectionAllowsKB(agent *types.CustomAgent, kbID string) bool {
	if agent == nil || strings.TrimSpace(kbID) == "" {
		return false
	}
	switch agent.Config.KBSelectionMode {
	case kbSelectionModeNone:
		return false
	case kbSelectionModeSelected:
		return slices.Contains(agent.Config.KnowledgeBases, kbID)
	default:
		return true
	}
}

// AgentMayReadKnowledgeBase combines configured selection with the agent's
// current OrgUnit visibility. Publish, embed, and citation readers use this
// so a KB that left the agent org stops serving content immediately.
func AgentMayReadKnowledgeBase(
	ctx context.Context,
	kbService interfaces.KnowledgeBaseService,
	agent *types.CustomAgent,
	kbID string,
) bool {
	if !agentSelectionAllowsKB(agent, kbID) {
		return false
	}
	filtered := filterKBIDsForAgentOrg(ctx, kbService, agent, []string{kbID})
	return len(filtered) == 1 && filtered[0] == kbID
}
