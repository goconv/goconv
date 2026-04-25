package router

import "github.com/gin-gonic/gin"

func InitOutputsRouter(deps RouterDeps, r *gin.RouterGroup) {
	r.GET("/outputs/:job/:file", deps.OutputsHandler.Download)
}
