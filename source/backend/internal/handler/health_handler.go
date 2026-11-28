package handler

import "net/http"

// HealthHandler handles GET /api/v1/health.
//
// @Summary      Health check
// @Description  Returns 200 with {"status":"ok"} when the service is alive.
// @Tags         Health
// @Produce      json
// @Success      200  {object}  map[string]string
// @Router       /health  [get]
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
