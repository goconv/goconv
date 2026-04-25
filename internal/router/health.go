package router

import "github.com/gin-gonic/gin"

func InitHealthRouter(deps RouterDeps, r gin.IRoutes) {
	r.GET("/healthz", deps.HealthHandler.Healthz)
	r.GET("/readyz", deps.HealthHandler.Readyz)
}
