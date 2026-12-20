package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const (
	testChunkAllowedKB      = "kb-allowed"
	testChunkOtherKB        = "kb-other"
	kbSelectionModeSelected = "selected"
	kbSelectionModeNone     = "none"
)

type openAPIFakeChunkService struct {
	interfaces.ChunkService
	chunks map[string]*types.Chunk
}

func (f *openAPIFakeChunkService) GetChunkByIDOnly(
	_ context.Context, id string,
) (*types.Chunk, error) {
	chunk, ok := f.chunks[id]
	if !ok {
		return nil, service.ErrChunkNotFound
	}
	return chunk, nil
}

type openAPIFakeKnowledgeService struct {
	interfaces.KnowledgeService
	knowledge *types.Knowledge
}

func (f *openAPIFakeKnowledgeService) GetKnowledgeByIDOnly(
	_ context.Context, id string,
) (*types.Knowledge, error) {
	if f.knowledge == nil || f.knowledge.ID != id {
		return nil, service.ErrChunkNotFound
	}
	return f.knowledge, nil
}

func newOpenAPIChunkRouter(
	t *testing.T,
	agent *types.CustomAgent,
	chunks map[string]*types.Chunk,
) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	handler := NewOpenAPIChunkHandler(
		&openAPIFakeChunkService{chunks: chunks},
		&openAPIFakeKnowledgeService{knowledge: &types.Knowledge{
			ID:       "doc-1",
			TenantID: testOpenAPITenantID,
			Title:    "文件汇编.pdf",
		}},
		&openAPIFakeAgentService{agent: agent},
		nil,
	)
	router := gin.New()
	router.GET(
		"/api/v1/chat/chunks/:chunk_id",
		middleware.PublishAPIKeyAuth(
			&openAPIFakePublishKeyService{key: openAPIValidKey()},
			&openAPIFakeTenantService{tenant: &types.Tenant{ID: testOpenAPITenantID}},
		),
		handler.GetChunk,
	)
	return router
}

func getOpenAPIChunk(router *gin.Engine, chunkID, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/chunks/"+chunkID, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func selectedKBAgent() *types.CustomAgent {
	agent := openAPITestAgent()
	agent.Config.KBSelectionMode = kbSelectionModeSelected
	agent.Config.KnowledgeBases = []string{testChunkAllowedKB}
	return agent
}

func testChunk(id string, tenantID uint64, kbID string) *types.Chunk {
	return &types.Chunk{
		ID:              id,
		TenantID:        tenantID,
		KnowledgeID:     "doc-1",
		KnowledgeBaseID: kbID,
		ChunkIndex:      3,
		Content:         "政策正文",
	}
}

func TestOpenAPIChunkReturnsAllowedChunk(t *testing.T) {
	router := newOpenAPIChunkRouter(t, selectedKBAgent(), map[string]*types.Chunk{
		"c1": testChunk("c1", testOpenAPITenantID, testChunkAllowedKB),
	})

	recorder := getOpenAPIChunk(router, "c1", testOpenAPIToken)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{
		"id":"c1","knowledge_id":"doc-1","knowledge_base_id":"kb-allowed",
		"knowledge_title":"文件汇编.pdf","chunk_index":3,"content":"政策正文"
	}`, recorder.Body.String())
}

func TestOpenAPIChunkRequiresPublishKey(t *testing.T) {
	router := newOpenAPIChunkRouter(t, selectedKBAgent(), nil)

	recorder := getOpenAPIChunk(router, "c1", "")

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
	assertOpenAPIChatError(t, recorder.Body.Bytes(), "unauthorized")
}

func TestOpenAPIChunkOutOfScopeLooksMissing(t *testing.T) {
	cases := map[string]struct {
		agent *types.CustomAgent
		chunk *types.Chunk
	}{
		"other knowledge base": {
			agent: selectedKBAgent(),
			chunk: testChunk("c1", testOpenAPITenantID, testChunkOtherKB),
		},
		"other tenant": {
			agent: selectedKBAgent(),
			chunk: testChunk("c1", testOpenAPITenantID+1, testChunkAllowedKB),
		},
		"other tenant in all mode": {
			agent: openAPITestAgent(),
			chunk: testChunk("c1", testOpenAPITenantID+1, testChunkOtherKB),
		},
		"none mode": {
			agent: func() *types.CustomAgent {
				agent := openAPITestAgent()
				agent.Config.KBSelectionMode = kbSelectionModeNone
				return agent
			}(),
			chunk: testChunk("c1", testOpenAPITenantID, testChunkAllowedKB),
		},
		"empty selected list": {
			agent: func() *types.CustomAgent {
				agent := openAPITestAgent()
				agent.Config.KBSelectionMode = kbSelectionModeSelected
				return agent
			}(),
			chunk: testChunk("c1", testOpenAPITenantID, testChunkAllowedKB),
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			router := newOpenAPIChunkRouter(t, tc.agent, map[string]*types.Chunk{"c1": tc.chunk})

			recorder := getOpenAPIChunk(router, "c1", testOpenAPIToken)

			require.Equal(t, http.StatusNotFound, recorder.Code)
			assertOpenAPIChatError(t, recorder.Body.Bytes(), "chunk_not_found")
		})
	}
}

func TestOpenAPIChunkAllModeAllowsSameTenant(t *testing.T) {
	router := newOpenAPIChunkRouter(t, openAPITestAgent(), map[string]*types.Chunk{
		"c1": testChunk("c1", testOpenAPITenantID, testChunkOtherKB),
	})

	recorder := getOpenAPIChunk(router, "c1", testOpenAPIToken)

	require.Equal(t, http.StatusOK, recorder.Code)
}

type openAPIOrgKBService struct {
	interfaces.KnowledgeBaseService
	kbs map[string]*types.KnowledgeBase
}

func (s *openAPIOrgKBService) FilterReadableKnowledgeBaseIDs(
	ctx context.Context, kbIDs []string,
) ([]string, error) {
	activeID, _ := types.OrgUnitIDFromContext(ctx)
	out := make([]string, 0, len(kbIDs))
	for _, id := range kbIDs {
		kb := s.kbs[id]
		if kb == nil {
			continue
		}
		if kb.OrgUnitID == "" || kb.OrgUnitID == activeID {
			out = append(out, id)
		}
	}
	return out, nil
}

func newOpenAPIChunkRouterWithKBs(
	t *testing.T,
	agent *types.CustomAgent,
	chunks map[string]*types.Chunk,
	kbs map[string]*types.KnowledgeBase,
) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	handler := NewOpenAPIChunkHandler(
		&openAPIFakeChunkService{chunks: chunks},
		&openAPIFakeKnowledgeService{knowledge: &types.Knowledge{
			ID:       "doc-1",
			TenantID: testOpenAPITenantID,
			Title:    "文件汇编.pdf",
		}},
		&openAPIFakeAgentService{agent: agent},
		&openAPIOrgKBService{kbs: kbs},
	)
	router := gin.New()
	router.GET(
		"/api/v1/chat/chunks/:chunk_id",
		middleware.PublishAPIKeyAuth(
			&openAPIFakePublishKeyService{key: openAPIValidKey()},
			&openAPIFakeTenantService{tenant: &types.Tenant{ID: testOpenAPITenantID}},
		),
		handler.GetChunk,
	)
	return router
}

func TestOpenAPIChunkKeepsKBInAgentOrg(t *testing.T) {
	agent := selectedKBAgent()
	agent.OrgUnitID = "city"
	router := newOpenAPIChunkRouterWithKBs(
		t,
		agent,
		map[string]*types.Chunk{
			"c1": testChunk("c1", testOpenAPITenantID, testChunkAllowedKB),
		},
		map[string]*types.KnowledgeBase{
			testChunkAllowedKB: {ID: testChunkAllowedKB, TenantID: testOpenAPITenantID, OrgUnitID: "city"},
		},
	)

	recorder := getOpenAPIChunk(router, "c1", testOpenAPIToken)

	require.Equal(t, http.StatusOK, recorder.Code)
}

func TestOpenAPIChunkDropsKBAfterOrgMove(t *testing.T) {
	agent := selectedKBAgent()
	agent.OrgUnitID = "city"
	agent.Config.KnowledgeBases = []string{testChunkOtherKB}
	router := newOpenAPIChunkRouterWithKBs(
		t,
		agent,
		map[string]*types.Chunk{
			"c1": testChunk("c1", testOpenAPITenantID, testChunkOtherKB),
		},
		map[string]*types.KnowledgeBase{
			testChunkOtherKB: {ID: testChunkOtherKB, TenantID: testOpenAPITenantID, OrgUnitID: "county"},
		},
	)

	recorder := getOpenAPIChunk(router, "c1", testOpenAPIToken)

	require.Equal(t, http.StatusNotFound, recorder.Code)
	assertOpenAPIChatError(t, recorder.Body.Bytes(), "chunk_not_found")
}

func TestOpenAPIChunkAllModeDropsUnreadableOrgKB(t *testing.T) {
	agent := openAPITestAgent()
	agent.OrgUnitID = "city"
	agent.Config.KBSelectionMode = "all"
	router := newOpenAPIChunkRouterWithKBs(
		t,
		agent,
		map[string]*types.Chunk{
			"c1": testChunk("c1", testOpenAPITenantID, testChunkOtherKB),
		},
		map[string]*types.KnowledgeBase{
			testChunkOtherKB: {ID: testChunkOtherKB, TenantID: testOpenAPITenantID, OrgUnitID: "county"},
		},
	)

	recorder := getOpenAPIChunk(router, "c1", testOpenAPIToken)

	require.Equal(t, http.StatusNotFound, recorder.Code)
	assertOpenAPIChatError(t, recorder.Body.Bytes(), "chunk_not_found")
}

func TestOpenAPIChunkMissingChunk(t *testing.T) {
	router := newOpenAPIChunkRouter(t, selectedKBAgent(), map[string]*types.Chunk{})

	recorder := getOpenAPIChunk(router, "nope", testOpenAPIToken)

	require.Equal(t, http.StatusNotFound, recorder.Code)
	assertOpenAPIChatError(t, recorder.Body.Bytes(), "chunk_not_found")
}
