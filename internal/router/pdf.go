package router

import "github.com/gin-gonic/gin"

func InitPDFRouter(deps RouterDeps, r *gin.RouterGroup) {
	pdf := r.Group("/pdf")
	{
		pdf.POST("/pages", deps.PDFHandler.Pages)
		pdf.POST("/split", deps.PDFHandler.Split)
		pdf.POST("/merge", deps.PDFHandler.Merge)
		pdf.POST("/compress", deps.PDFHandler.Compress)
	}
}
