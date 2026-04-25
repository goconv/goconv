package router

import "github.com/gin-gonic/gin"

func InitThumbnailRouter(deps RouterDeps, r *gin.RouterGroup) {
	r.POST("/thumbnail", deps.ThumbnailHandler.Thumbnail)
}
