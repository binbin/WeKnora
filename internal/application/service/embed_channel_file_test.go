package service

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

type stubEmbedFileBindings struct {
	interfaces.MessageFileBindingLookup
	kbIDsByRef map[string][]string
}

func (s *stubEmbedFileBindings) GetMessageFileBindings(
	_ context.Context, _ uint64, reference, _ string,
) (*types.MessageFileBindings, error) {
	return &types.MessageFileBindings{
		KnowledgeBaseIDs: append([]string(nil), s.kbIDsByRef[reference]...),
	}, nil
}

func newEmbedFileService(
	agent *types.CustomAgent, kbIDsByRef map[string][]string,
) *embedChannelService {
	return &embedChannelService{
		agentService: &stubAgentForEmbed{agent: agent},
		kbService: &agentOrgReadableKBService{kbs: []*types.KnowledgeBase{
			{ID: "kb-city", TenantID: 5, OrgUnitID: "city"},
			{ID: "kb-county", TenantID: 5, OrgUnitID: "county"},
		}},
		fileBindings: &stubEmbedFileBindings{kbIDsByRef: kbIDsByRef},
	}
}

func TestEmbedFileAllowedKeepsReadableKBFile(t *testing.T) {
	svc := newEmbedFileService(
		&types.CustomAgent{
			TenantID:  5,
			OrgUnitID: "city",
			Config: types.CustomAgentConfig{
				KBSelectionMode: "selected",
				KnowledgeBases:  []string{"kb-city"},
			},
		},
		map[string][]string{"resource://city-file": {"kb-city"}},
	)
	ch := &types.EmbedChannel{ID: "ch-1", TenantID: 5, AgentID: "agent-1"}

	if !svc.EmbedFileAllowed(embedOrgCtx(), ch, "resource://city-file") {
		t.Fatal("file bound to a readable agent KB should stay accessible")
	}
}

func TestEmbedFileAllowedDropsFileAfterOrgMove(t *testing.T) {
	svc := newEmbedFileService(
		&types.CustomAgent{
			TenantID:  5,
			OrgUnitID: "city",
			Config: types.CustomAgentConfig{
				KBSelectionMode: "selected",
				KnowledgeBases:  []string{"kb-county"},
			},
		},
		map[string][]string{"resource://county-file": {"kb-county"}},
	)
	ch := &types.EmbedChannel{ID: "ch-1", TenantID: 5, AgentID: "agent-1"}

	if svc.EmbedFileAllowed(embedOrgCtx(), ch, "resource://county-file") {
		t.Fatal("file bound to a KB outside the agent org must be denied")
	}
}

func TestEmbedFileAllowedKeepsUnboundExport(t *testing.T) {
	svc := newEmbedFileService(
		&types.CustomAgent{
			TenantID:  5,
			OrgUnitID: "city",
			Config: types.CustomAgentConfig{
				KBSelectionMode: "selected",
				KnowledgeBases:  []string{"kb-city"},
			},
		},
		map[string][]string{},
	)
	ch := &types.EmbedChannel{ID: "ch-1", TenantID: 5, AgentID: "agent-1"}

	if !svc.EmbedFileAllowed(embedOrgCtx(), ch, "resource://chart-export") {
		t.Fatal("unbound message export should remain accessible")
	}
}
