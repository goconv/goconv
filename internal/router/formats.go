package router

import "github.com/gin-gonic/gin"

func InitFormatsRouter(deps RouterDeps, r *gin.RouterGroup) {
	r.GET("/formats", deps.FormatsHandler.Formats)
}
