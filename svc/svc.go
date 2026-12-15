package svc

import (
	"github.com/gin-gonic/gin"
	"github.com/xcodego/shark/sharkapp"
)

type Context struct {
	*sharkapp.App

	Router *gin.RouterGroup
}

func NewContext(app *sharkapp.App) *Context {
	var router *gin.RouterGroup
	if app.GinEngine != nil {
		router = app.GinEngine.Group("/api")
	}
	return &Context{
		App:    app,
		Router: router,
	}
}
