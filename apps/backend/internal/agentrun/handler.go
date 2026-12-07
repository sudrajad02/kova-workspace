package agentrun

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"todoflow/backend/internal/platform/middleware"
	"todoflow/backend/internal/platform/response"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(ws *gin.RouterGroup) {
	ws.GET("/agent-runners/models", h.listRunnerModels)
	ws.GET("/agent-runs", h.list)
	ws.GET("/agent-runs/:runId", h.get)
	ws.GET("/agent-runs/:runId/stream", h.stream)
	ws.POST("/agent-runs/:runId/cancel", h.cancel)
	ws.GET("/agent-runs/:runId/diff", h.diff)
	ws.POST("/agent-runs/:runId/promote-pr", h.promotePR)
	ws.POST("/agent-runs/:runId/merge-local", h.mergeLocal)
	ws.POST("/agent-runs/:runId/cleanup", h.cleanup)
	ws.POST("/issues/:issueId/agent-runs", h.trigger)
}

func (h *Handler) listRunnerModels(c *gin.Context) {
	catalog := DiscoverRunnerModels(c.Request.Context())
	response.Success(c, http.StatusOK, "runner models retrieved", catalog)
}

func (h *Handler) list(c *gin.Context) {
	var issueID *uuid.UUID
	if raw := c.Query("issue_id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid issue_id UUID", nil)
			return
		}
		issueID = &parsed
	}

	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))

	items, err := h.svc.List(c.Request.Context(), middleware.WorkspaceID(c), issueID, c.Query("status"), int32(limit), int32(offset))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "agent runs retrieved", items)
}

func (h *Handler) trigger(c *gin.Context) {
	issueID, err := uuid.Parse(c.Param("issueId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid issueId UUID", nil)
		return
	}
	var req TriggerRunRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, http.StatusBadRequest, "invalid trigger payload", err.Error())
			return
		}
	}
	userID := middleware.UserID(c)
	run, err := h.svc.TriggerWithOptions(c.Request.Context(), middleware.WorkspaceID(c), issueID, &userID, req.RunnerType, req.ExecutionMode, req.BranchMode, req.Model, req.ReasoningEffort)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "agent run queued", run)
}

func (h *Handler) get(c *gin.Context) {
	runID, err := uuid.Parse(c.Param("runId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid runId UUID", nil)
		return
	}
	detail, err := h.svc.GetDetail(c.Request.Context(), middleware.WorkspaceID(c), runID)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "agent run detail retrieved", detail)
}

func (h *Handler) cancel(c *gin.Context) {
	runID, err := uuid.Parse(c.Param("runId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid runId UUID", nil)
		return
	}
	run, err := h.svc.Cancel(c.Request.Context(), middleware.WorkspaceID(c), runID)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "agent run cancellation requested", run)
}

func (h *Handler) diff(c *gin.Context) {
	runID, err := uuid.Parse(c.Param("runId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid runId UUID", nil)
		return
	}
	diff, err := h.svc.GetDiff(c.Request.Context(), middleware.WorkspaceID(c), runID)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "agent run diff retrieved", diff)
}

func (h *Handler) promotePR(c *gin.Context) {
	runID, err := uuid.Parse(c.Param("runId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid runId UUID", nil)
		return
	}
	run, err := h.svc.PromoteToPR(c.Request.Context(), middleware.WorkspaceID(c), runID)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "local branch promoted to GitHub PR", run)
}

func (h *Handler) mergeLocal(c *gin.Context) {
	runID, err := uuid.Parse(c.Param("runId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid runId UUID", nil)
		return
	}
	run, err := h.svc.MergeLocal(c.Request.Context(), middleware.WorkspaceID(c), runID)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "local branch merged into base branch", run)
}

func (h *Handler) cleanup(c *gin.Context) {
	runID, err := uuid.Parse(c.Param("runId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid runId UUID", nil)
		return
	}
	var req CleanupWorktreeRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, http.StatusBadRequest, "invalid cleanup payload", err.Error())
			return
		}
	}
	run, err := h.svc.CleanupWorktree(c.Request.Context(), middleware.WorkspaceID(c), runID, req.DeleteBranch)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "worktree cleaned up", run)
}

func (h *Handler) stream(c *gin.Context) {
	runID, err := uuid.Parse(c.Param("runId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid runId UUID", nil)
		return
	}
	afterSeq, _ := strconv.Atoi(c.DefaultQuery("after_seq", "0"))
	wsID := middleware.WorkspaceID(c)

	// Subscribe before replaying DB events so zero events are missed across the boundary.
	var psCh <-chan string
	var cleanupSub func()
	if h.svc.rds != nil {
		ps := h.svc.rds.SubscribeRunEvents(c.Request.Context(), runID)
		if ps != nil {
			msgCh := make(chan string, 64)
			go func() {
				defer close(msgCh)
				for msg := range ps.Channel() {
					msgCh <- msg.Payload
				}
			}()
			psCh = msgCh
			cleanupSub = func() { _ = ps.Close() }
		}
	}
	if cleanupSub != nil {
		defer cleanupSub()
	}

	detail, err := h.svc.GetDetailAfterSeq(c.Request.Context(), wsID, runID, int32(afterSeq))
	if err != nil {
		response.HandleError(c, err)
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	flusher, _ := c.Writer.(http.Flusher)
	writeSSE := func(eventName string, data []byte) {
		_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", eventName, data)
		if flusher != nil {
			flusher.Flush()
		}
	}

	wsStatusPayload, _ := json.Marshal(map[string]any{"worker_online": detail.WorkerOnline})
	writeSSE("worker_status", wsStatusPayload)

	lastSeq := int32(afterSeq)
	for _, ev := range detail.Events {
		if raw, mErr := json.Marshal(ev); mErr == nil {
			writeSSE("agent_event", raw)
		}
		if ev.Seq > lastSeq {
			lastSeq = ev.Seq
		}
	}

	if isTerminalStatus(detail.Run.Status) || psCh == nil {
		donePayload, _ := json.Marshal(map[string]string{"status": detail.Run.Status})
		writeSSE("done", donePayload)
		return
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(c.Writer, ": ping\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		case rawPayload, ok := <-psCh:
			if !ok {
				return
			}
			var ev AgentRunEventDTO
			if err := json.Unmarshal([]byte(rawPayload), &ev); err != nil {
				continue
			}
			if ev.Seq <= lastSeq {
				continue
			}
			lastSeq = ev.Seq
			writeSSE("agent_event", []byte(rawPayload))

			if ev.EventType == "status" {
				if st, _ := ev.Payload["status"].(string); isTerminalStatus(st) {
					donePayload, _ := json.Marshal(map[string]string{"status": st})
					writeSSE("done", donePayload)
					return
				}
			}
		}
	}
}

func isTerminalStatus(status string) bool {
	return status == "succeeded" || status == "failed" || status == "cancelled"
}
