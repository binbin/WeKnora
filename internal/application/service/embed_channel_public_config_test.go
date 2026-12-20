package service

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

type stubAgentForEmbed struct {
	interfaces.CustomAgentService
	agent *types.CustomAgent
	err   error
}

func (s *stubAgentForEmbed) GetAgentByID(_ context.Context, _ string) (*types.CustomAgent, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.agent, nil
}

func TestResolveKnowledgeBaseIDsFromAgent(t *testing.T) {
	svc := &embedChannelService{
		agentService: &stubAgentForEmbed{
			agent: &types.CustomAgent{
				Config: types.CustomAgentConfig{
					KBSelectionMode: "selected",
					KnowledgeBases:  []string{"kb-a", "kb-b"},
				},
			},
		},
	}
	ids := svc.resolveKnowledgeBaseIDs(context.Background(), &types.EmbedChannel{
		AgentID: "agent-1",
	})
	if len(ids) != 2 || ids[0] != "kb-a" || ids[1] != "kb-b" {
		t.Fatalf("unexpected kb ids: %#v", ids)
	}
}

func TestPublicConfigDropsKBOutsideAgentOrg(t *testing.T) {
	ctx := types.WithPrincipal(
		context.Background(),
		types.Principal{Type: types.PrincipalEmbedChannel, ID: "5:ch-1"},
	)
	ctx = context.WithValue(ctx, types.TenantIDContextKey, uint64(5))
	svc := &embedChannelService{
		agentService: &stubAgentForEmbed{
			agent: &types.CustomAgent{
				TenantID:  5,
				OrgUnitID: "city",
				Config: types.CustomAgentConfig{
					KBSelectionMode: "selected",
					KnowledgeBases:  []string{"kb-city", "kb-county"},
				},
			},
		},
		kbService: &agentOrgReadableKBService{kbs: []*types.KnowledgeBase{
			{ID: "kb-city", TenantID: 5, OrgUnitID: "city"},
			{ID: "kb-county", TenantID: 5, OrgUnitID: "county"},
		}},
	}
	cfg := svc.PublicConfig(ctx, &types.EmbedChannel{
		ID:       "ch-1",
		TenantID: 5,
		AgentID:  "agent-1",
		Name:     "Support",
	})
	if len(cfg.KnowledgeBaseIDs) != 1 || cfg.KnowledgeBaseIDs[0] != "kb-city" {
		t.Fatalf("public config kb ids = %#v, want only kb-city", cfg.KnowledgeBaseIDs)
	}
}

func TestPublicConfigUsesAgentKBs(t *testing.T) {
	svc := &embedChannelService{
		agentService: &stubAgentForEmbed{
			agent: &types.CustomAgent{
				Config: types.CustomAgentConfig{
					KBSelectionMode: "selected",
					KnowledgeBases:  []string{"kb-primary"},
				},
			},
		},
	}
	cfg := svc.PublicConfig(context.Background(), &types.EmbedChannel{
		ID:      "ch-1",
		AgentID: "agent-1",
		Name:    "Support",
	})
	if len(cfg.KnowledgeBaseIDs) != 1 || cfg.KnowledgeBaseIDs[0] != "kb-primary" {
		t.Fatalf("unexpected public config: %#v", cfg)
	}
	if cfg.AgentID != "agent-1" || cfg.ChannelID != "ch-1" {
		t.Fatalf("unexpected ids: %#v", cfg)
	}
	if cfg.DisplayTitle != "Support" {
		t.Fatalf("display_title = %q, want channel name", cfg.DisplayTitle)
	}
}

func TestPublicConfigDisplayTitlePrefersPageTitle(t *testing.T) {
	svc := &embedChannelService{
		agentService: &stubAgentForEmbed{
			agent: &types.CustomAgent{
				Name: "Agent Name",
			},
		},
	}
	cfg := svc.PublicConfig(context.Background(), &types.EmbedChannel{
		ID:        "ch-3",
		AgentID:   "agent-3",
		Name:      "Internal Channel",
		PageTitle: "Visitor Chat",
	})
	if cfg.DisplayTitle != "Visitor Chat" {
		t.Fatalf("display_title = %q, want page title", cfg.DisplayTitle)
	}
}

func TestPublicConfigIncludesCapabilityFlags(t *testing.T) {
	svc := &embedChannelService{
		agentService: &stubAgentForEmbed{
			agent: &types.CustomAgent{
				Config: types.CustomAgentConfig{
					KBSelectionMode:    "all",
					WebSearchEnabled:   true,
					ImageUploadEnabled: true,
				},
			},
		},
	}
	cfg := svc.PublicConfig(context.Background(), &types.EmbedChannel{
		ID:             "ch-cap",
		TenantID:       42,
		AgentID:        "agent-cap",
		AllowWebSearch: true,
		WidgetPosition: "top-left",
	})
	if !cfg.AllowWebSearch {
		t.Fatalf("allow_web_search = false, want true")
	}
	if !cfg.AgentWebSearchEnabled {
		t.Fatalf("agent_web_search_enabled = false, want true")
	}
	if !cfg.AgentImageUploadEnabled {
		t.Fatalf("agent_image_upload_enabled = false, want true")
	}
	if cfg.WidgetPosition != "top-left" {
		t.Fatalf("widget_position = %q, want top-left", cfg.WidgetPosition)
	}
}

func TestPublicConfigGuestLinkFollowsAgentImageUpload(t *testing.T) {
	svc := &embedChannelService{
		agentService: &stubAgentForEmbed{
			agent: &types.CustomAgent{
				Config: types.CustomAgentConfig{
					ImageUploadEnabled: true,
					WebSearchEnabled:   true,
				},
			},
		},
	}
	cfg := svc.PublicConfig(context.Background(), &types.EmbedChannel{
		ID:              "guest-1",
		TenantID:        7,
		AgentID:         "agent-1",
		AllowFileUpload: false,
		AllowWebSearch:  false,
		PublishToken:    types.GuestLinkSessionSecretPrefix + "secret",
	})
	if !cfg.AgentImageUploadEnabled {
		t.Fatal("agent_image_upload_enabled = false, want true")
	}
	if !cfg.AllowFileUpload {
		t.Fatal("allow_file_upload should follow agent image upload for guest links")
	}
	if !cfg.AgentWebSearchEnabled {
		t.Fatal("agent_web_search_enabled = false, want true")
	}
	if !cfg.AllowWebSearch {
		t.Fatal("allow_web_search should follow agent web search for guest links")
	}
}

func TestPublicConfigDisplayTitleFallsBackToAgentName(t *testing.T) {
	svc := &embedChannelService{
		agentService: &stubAgentForEmbed{
			agent: &types.CustomAgent{
				Name: "客服助手",
				Config: types.CustomAgentConfig{
					KBSelectionMode: "all",
				},
			},
		},
	}
	cfg := svc.PublicConfig(context.Background(), &types.EmbedChannel{
		ID:      "ch-2",
		AgentID: "agent-2",
	})
	if cfg.DisplayTitle != "客服助手" {
		t.Fatalf("display_title = %q, want agent name", cfg.DisplayTitle)
	}
	if cfg.AgentName != "客服助手" {
		t.Fatalf("agent_name = %q", cfg.AgentName)
	}
}
