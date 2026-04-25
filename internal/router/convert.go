package router

import "github.com/gin-gonic/gin"

func InitConvertRouter(deps RouterDeps, r *gin.RouterGroup) {
	r.POST("/convert", deps.ConvertHandler.Convert)
}
