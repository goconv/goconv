package v1

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

type responseCodeProvider interface {
	ResponseCode() int
}

type responseDataProvider interface {
	ResponseData() interface{}
}

func HandleSuccess(ctx *gin.Context, data interface{}) {
	if data == nil {
		data = map[string]interface{}{}
	}
	resp := Response{Code: errorCodeMap[ErrSuccess], Message: ErrSuccess.Error(), Data: data}
	if _, ok := errorCodeMap[ErrSuccess]; !ok {
		resp = Response{Code: 0, Message: "", Data: data}
	}
	ctx.JSON(http.StatusOK, resp)
}

func HandleError(ctx *gin.Context, httpCode int, err error, data interface{}) {
	if data == nil {
		if provider, ok := err.(responseDataProvider); ok {
			data = provider.ResponseData()
		} else {
			data = map[string]string{}
		}
	}

	if provider, ok := err.(responseCodeProvider); ok {
		resp := Response{Code: provider.ResponseCode(), Message: err.Error(), Data: data}
		ctx.JSON(httpCode, resp)
		return
	}

	// 首先尝试直接匹配错误值
	if code, ok := errorCodeMap[err]; ok {
		resp := Response{Code: code, Message: err.Error(), Data: data}
		ctx.JSON(httpCode, resp)
		return
	}

	// 如果直接匹配失败，通过错误消息匹配预定义错误
	errMsg := err.Error()
	var predefinedErr error
	for e := range errorCodeMap {
		if e.Error() == errMsg {
			predefinedErr = e
			break
		}
	}

	if predefinedErr != nil {
		resp := Response{Code: errorCodeMap[predefinedErr], Message: predefinedErr.Error(), Data: data}
		ctx.JSON(httpCode, resp)
		return
	}

	// 未知错误
	resp := Response{Code: 500, Message: "unknown error", Data: data}
	ctx.JSON(httpCode, resp)
}

type Error struct {
	Code    int
	Message string
}

var errorCodeMap = map[error]int{}

// IsPredefinedError 检查错误是否是预定义的错误
func IsPredefinedError(err error) bool {
	if _, ok := err.(responseCodeProvider); ok {
		return true
	}
	if _, ok := errorCodeMap[err]; ok {
		return true
	}
	errMsg := err.Error()
	for e := range errorCodeMap {
		if e.Error() == errMsg {
			return true
		}
	}
	return false
}

func newError(code int, msg string) error {
	err := errors.New(msg)
	errorCodeMap[err] = code
	return err
}
func (e Error) Error() string {
	return e.Message
}
