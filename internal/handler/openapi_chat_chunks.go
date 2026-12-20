package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

// OpenAPIChunkHandler serves read-only chunk lookups for publish API keys, so
// API clients can resolve the `<kb chunk_id=… />` citations returned by
// /chat/completions without needing a workspace-level API key.
type OpenAPIChunkHandler struct {
	chunks         interfaces.ChunkService
	knowledges     interfaces.KnowledgeService
	agents         interfaces.CustomAgentService
	knowledgeBases interfaces.KnowledgeBaseService
}

// NewOpenAPIChunkHandler constructs the publish-key chunk lookup handler.
func NewOpenAPIChunkHandler(
	chunks interfaces.ChunkService,
	knowledges interfaces.KnowledgeService,
	agents interfaces.CustomAgentService,
	knowledgeBases interfaces.KnowledgeBaseService,
) *OpenAPIChunkHandler {
	return &OpenAPIChunkHandler{
		chunks:         chunks,
		knowledges:     knowledges,
		agents:         agents,
		knowledgeBases: knowledgeBases,
	}
}

// openAPIChunkResponse is a deliberately small projection of types.Chunk: the
// citation reader only needs the text and where it came from, and publish keys
// should not see index/revision internals.
type openAPIChunkResponse struct {
	ID              string `json:"id"`
	KnowledgeID     string `json:"knowledge_id"`
	KnowledgeBaseID string `json:"knowledge_base_id"`
	KnowledgeTitle  string `json:"knowledge_title"`
	ChunkIndex      int    `json:"chunk_index"`
	Content         string `json:"content"`
}

// GetChunk handles GET /api/v1/chat/chunks/:chunk_id.
func (h *OpenAPIChunkHandler) GetChunk(c *gin.Context) {
	ctx := c.Request.Context()
	pubCtx, ok := types.AgentPublishAPIKeyContextFromContext(ctx)
	if !ok || pubCtx.KeyID == 0 || pubCtx.AgentID == "" {
		writeOpenAPIError(
			c, http.StatusUnauthorized, openAPIErrTypeAuth,
			"unauthorized", "missing publish api key context",
		)
		return
	}

	chunkID := strings.TrimSpace(c.Param("chunk_id"))
	if chunkID == "" {
		writeOpenAPIError(
			c, http.StatusBadRequest, openAPIErrTypeInvalidRequest,
			"invalid_request", "chunk_id is required",
		)
		return
	}

	agent, err := h.agents.GetAgentByID(ctx, pubCtx.AgentID)
	if err != nil || agent == nil {
		logger.Warnf(
			ctx, "openapi chunk: agent unavailable (agent_id=%s): %v",
			pubCtx.AgentID, err,
		)
		writeOpenAPIError(
			c, http.StatusForbidden, openAPIErrTypePermission,
			"agent_unavailable", "agent is not available for this api key",
		)
		return
	}

	chunk, err := h.chunks.GetChunkByIDOnly(ctx, chunkID)
	if errors.Is(err, service.ErrChunkNotFound) || (err == nil && chunk == nil) {
		writeOpenAPIChunkNotFound(c)
		return
	}
	if err != nil {
		logger.Errorf(ctx, "openapi chunk: lookup failed (chunk_id=%s): %v", chunkID, err)
		writeOpenAPIError(
			c, http.StatusInternalServerError, openAPIErrTypeServer,
			"server_error", "failed to load chunk",
		)
		return
	}

	// Out-of-scope chunks answer 404, same as missing ones, so a key cannot
	// probe which chunk ids exist in other workspaces or knowledge bases.
	if !h.openAPIChunkAllowed(ctx, pubCtx, agent, chunk) {
		writeOpenAPIChunkNotFound(c)
		return
	}

	c.JSON(http.StatusOK, openAPIChunkResponse{
		ID:              chunk.ID,
		KnowledgeID:     chunk.KnowledgeID,
		KnowledgeBaseID: chunk.KnowledgeBaseID,
		KnowledgeTitle:  h.knowledgeTitle(c, chunk),
		ChunkIndex:      chunk.ChunkIndex,
		Content:         chunk.Content,
	})
}

// knowledgeTitle is best-effort: a missing title must not hide the chunk text.
func (h *OpenAPIChunkHandler) knowledgeTitle(c *gin.Context, chunk *types.Chunk) string {
	if chunk.KnowledgeID == "" {
		return ""
	}
	knowledge, err := h.knowledges.GetKnowledgeByIDOnly(c.Request.Context(), chunk.KnowledgeID)
	if err != nil || knowledge == nil || knowledge.TenantID != chunk.TenantID {
		return ""
	}
	if knowledge.Title != "" {
		return knowledge.Title
	}
	return knowledge.FileName
}

// openAPIChunkAllowed mirrors the embed channel scope rules: same workspace as
// the key, inside the knowledge bases the bound agent may search, and still
// readable by the agent's current OrgUnit.
func (h *OpenAPIChunkHandler) openAPIChunkAllowed(
	ctx context.Context,
	pubCtx types.AgentPublishAPIKeyContext,
	agent *types.CustomAgent,
	chunk *types.Chunk,
) bool {
	if chunk.KnowledgeBaseID == "" {
		return false
	}
	if chunk.TenantID != pubCtx.TenantID || agent.TenantID != pubCtx.TenantID {
		return false
	}
	return service.AgentMayReadKnowledgeBase(
		ctx, h.knowledgeBases, agent, chunk.KnowledgeBaseID,
	)
}

func writeOpenAPIChunkNotFound(c *gin.Context) {
	writeOpenAPIError(
		c, http.StatusNotFound, openAPIErrTypeInvalidRequest,
		"chunk_not_found", "chunk not found",
	)
}
