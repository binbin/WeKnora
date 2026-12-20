package service

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// agentOrgReadableKBService keeps KBs the active OrgUnit may read.
// Empty active unit denies bound KBs, matching publish callers before
// the agent OrgUnit is stamped onto context.
type agentOrgReadableKBService struct {
	interfaces.KnowledgeBaseService
	kbs []*types.KnowledgeBase
}

func (s *agentOrgReadableKBService) kbByID(id string) *types.KnowledgeBase {
	for _, kb := range s.kbs {
		if kb != nil && kb.ID == id {
			return kb
		}
	}
	return nil
}

func (s *agentOrgReadableKBService) readable(ctx context.Context, kb *types.KnowledgeBase) bool {
	if kb == nil {
		return false
	}
	if kb.OrgUnitID == "" {
		return true
	}
	activeID, ok := types.OrgUnitIDFromContext(ctx)
	return ok && kb.OrgUnitID == activeID
}

func (s *agentOrgReadableKBService) FilterReadableKnowledgeBaseIDs(
	ctx context.Context, kbIDs []string,
) ([]string, error) {
	out := make([]string, 0, len(kbIDs))
	for _, id := range kbIDs {
		if s.readable(ctx, s.kbByID(id)) {
			out = append(out, id)
		}
	}
	return out, nil
}

func (s *agentOrgReadableKBService) ListKnowledgeBases(
	ctx context.Context,
) ([]*types.KnowledgeBase, error) {
	out := make([]*types.KnowledgeBase, 0, len(s.kbs))
	for _, kb := range s.kbs {
		if s.readable(ctx, kb) {
			out = append(out, kb)
		}
	}
	return out, nil
}

func (s *agentOrgReadableKBService) ListKnowledgeBasesByTenantID(
	_ context.Context, _ uint64,
) ([]*types.KnowledgeBase, error) {
	return s.kbs, nil
}

func cityCountyKBs() []*types.KnowledgeBase {
	return []*types.KnowledgeBase{
		{ID: "kb-city", TenantID: 10000, OrgUnitID: "city"},
		{ID: "kb-county", TenantID: 10000, OrgUnitID: "county"},
	}
}

func publishAgentSelected(orgUnitID string, kbIDs ...string) *types.CustomAgent {
	return &types.CustomAgent{
		TenantID:  10000,
		OrgUnitID: orgUnitID,
		Config: types.CustomAgentConfig{
			KBSelectionMode: "selected",
			KnowledgeBases:  kbIDs,
		},
	}
}

func TestResolveKnowledgeBases_PublishKeepsKBInAgentOrg(t *testing.T) {
	svc := &sessionService{
		knowledgeBaseService: &agentOrgReadableKBService{kbs: cityCountyKBs()},
	}
	ctx := types.WithPrincipal(context.Background(), types.Principal{
		Type: types.PrincipalAPIPublish, ID: "2",
	})

	kbIDs, _, err := svc.resolveKnowledgeBases(ctx, &types.QARequest{
		Session:     &types.Session{TenantID: 10000},
		CustomAgent: publishAgentSelected("city", "kb-city"),
	})
	if err != nil {
		t.Fatalf("resolveKnowledgeBases returned error: %v", err)
	}
	if len(kbIDs) != 1 || kbIDs[0] != "kb-city" {
		t.Fatalf("kbIDs = %#v, want kb-city still readable in agent org", kbIDs)
	}
}

func TestResolveKnowledgeBases_PublishDropsKBAfterOrgMove(t *testing.T) {
	svc := &sessionService{
		knowledgeBaseService: &agentOrgReadableKBService{kbs: cityCountyKBs()},
	}
	ctx := types.WithPrincipal(context.Background(), types.Principal{
		Type: types.PrincipalAPIPublish, ID: "2",
	})

	kbIDs, _, err := svc.resolveKnowledgeBases(ctx, &types.QARequest{
		Session:     &types.Session{TenantID: 10000},
		CustomAgent: publishAgentSelected("city", "kb-county"),
	})
	if err != nil {
		t.Fatalf("resolveKnowledgeBases returned error: %v", err)
	}
	if len(kbIDs) != 0 {
		t.Fatalf("kbIDs = %#v, want empty after KB left agent org", kbIDs)
	}
}

func TestResolveKnowledgeBases_EmbedKeepsKBInAgentOrg(t *testing.T) {
	svc := &sessionService{
		knowledgeBaseService: &agentOrgReadableKBService{kbs: cityCountyKBs()},
	}
	ctx := types.WithPrincipal(
		context.Background(),
		types.EmbedSessionPrincipal(10000, "ch-1", "sess-1"),
	)

	kbIDs, _, err := svc.resolveKnowledgeBases(ctx, &types.QARequest{
		Session:     &types.Session{TenantID: 10000},
		CustomAgent: publishAgentSelected("city", "kb-city"),
	})
	if err != nil {
		t.Fatalf("resolveKnowledgeBases returned error: %v", err)
	}
	if len(kbIDs) != 1 || kbIDs[0] != "kb-city" {
		t.Fatalf("kbIDs = %#v, want kb-city for embed in agent org", kbIDs)
	}
}

func TestResolveKnowledgeBases_WorkspaceStillAppliesCallerOrgFilter(t *testing.T) {
	svc := &sessionService{
		knowledgeBaseService: &agentOrgReadableKBService{kbs: cityCountyKBs()},
	}
	ctx := types.WithPrincipal(context.Background(), types.Principal{
		Type: types.PrincipalWebUser, ID: "user-1",
	})
	ctx = types.WithOrgUnitID(ctx, "county")

	kbIDs, _, err := svc.resolveKnowledgeBases(ctx, &types.QARequest{
		Session:     &types.Session{TenantID: 10000},
		CustomAgent: publishAgentSelected("city", "kb-city"),
	})
	if err != nil {
		t.Fatalf("resolveKnowledgeBases returned error: %v", err)
	}
	if len(kbIDs) != 0 {
		t.Fatalf("kbIDs = %#v, want empty for workspace caller outside KB org", kbIDs)
	}
}

func TestResolveKnowledgeBasesFromAgent_PublishAllUsesAgentOrg(t *testing.T) {
	svc := &sessionService{
		knowledgeBaseService: &agentOrgReadableKBService{kbs: cityCountyKBs()},
	}
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(10000))
	ctx = types.WithPrincipal(ctx, types.Principal{
		Type: types.PrincipalAPIPublish, ID: "2",
	})
	agent := &types.CustomAgent{
		TenantID:  10000,
		OrgUnitID: "city",
		Config: types.CustomAgentConfig{
			KBSelectionMode: "all",
			AgentMode:       "normal",
		},
	}

	kbIDs := svc.resolveKnowledgeBasesFromAgent(ctx, agent, 10000)
	if len(kbIDs) != 1 || kbIDs[0] != "kb-city" {
		t.Fatalf("kbIDs = %#v, want only agent-org KB for publish all-mode", kbIDs)
	}
}

func TestResolveKnowledgeBasesFromAgent_EmbedAllUsesAgentOrg(t *testing.T) {
	svc := &sessionService{
		knowledgeBaseService: &agentOrgReadableKBService{kbs: cityCountyKBs()},
	}
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(10000))
	ctx = types.WithPrincipal(
		ctx,
		types.EmbedSessionPrincipal(10000, "ch-1", "sess-1"),
	)
	agent := &types.CustomAgent{
		TenantID:  10000,
		OrgUnitID: "city",
		Config: types.CustomAgentConfig{
			KBSelectionMode: "all",
			AgentMode:       "normal",
		},
	}

	kbIDs := svc.resolveKnowledgeBasesFromAgent(ctx, agent, 10000)
	if len(kbIDs) != 1 || kbIDs[0] != "kb-city" {
		t.Fatalf("kbIDs = %#v, want only agent-org KB for embed all-mode", kbIDs)
	}
}
