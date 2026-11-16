package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"jira-panel/internal/store"

	"github.com/gin-gonic/gin"
)

func (h *Handler) SaveAIOutput(c *gin.Context) {
	var req store.AIOutput
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.Feature = strings.TrimSpace(req.Feature)
	req.Title = strings.TrimSpace(req.Title)
	if req.Feature == "" || strings.TrimSpace(req.Content) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "类型和内容不能为空"})
		return
	}
	ctx := context.Background()
	if err := h.st.CreateAIOutput(ctx, &req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, req)
}

func (h *Handler) ListAIOutputs(c *gin.Context) {
	limit, _ := strconv.ParseInt(c.Query("limit"), 10, 64)
	outs, err := h.st.ListAIOutputs(context.Background(),
		c.Query("feature"), c.Query("refType"), c.Query("refId"), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"outputs": outs})
}

func (h *Handler) DeleteAIOutput(c *gin.Context) {
	if err := h.st.DeleteAIOutput(context.Background(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
