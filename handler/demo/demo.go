package demoHandler

import (
	"game-third-api/errcode"
	"game-third-api/repo"
	demoService "game-third-api/service/demo"
	"game-third-api/svc"
	"net/http"

	"github.com/gin-gonic/gin"
)

type DemoHandler struct {
	svc     *svc.Context
	service *demoService.DemoService
}

func NewDemoHandler(svc *svc.Context, repo *repo.Repo) *DemoHandler {
	return &DemoHandler{
		svc:     svc,
		service: demoService.NewDemoService(svc, repo),
	}
}

func (h *DemoHandler) Start() {
	h.svc.Router.POST("/v1/Demo", h.demo)
}

// @Router /v1/Demo [post]
// @Tags 演示
// @Summary 测试接口
// @Security ApiKeyAuth
// @Param body body demoService.DemoReq true "请求参数"
// @Success 200 {object} demoService.DemoResp "响应数据"
// codegen:deletable
func (h *DemoHandler) demo(c *gin.Context) {
	var req demoService.DemoReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, errcode.InvalidParams.WithData(err.Error()))
		return
	}
	ctx := c.Request.Context()
	resp, err := h.service.Demo(ctx, &req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, errcode.Success.WithData(resp))
}
