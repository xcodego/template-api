package main

import (
	_ "game-third-api/docs"
	"game-third-api/router"
	"game-third-api/server"
	"game-third-api/svc"

	"github.com/xcodego/shark/sharkapp"
)

// @title game-third-api
// @version 1.0

// @BasePath  /api

// @securityDefinitions.apiKey ApiKeyAuth
// @in header
// @name x-token

// go get -u github.com/swaggo/swag/cmd/swag
// go install github.com/swaggo/swag/cmd/swag@v1.16.4
// swag v1.16.4
//
// swag init --parseDependency -g  main.go

func main() {
	options, err := sharkapp.NewOption("kthird", "game-admin")
	app, err := sharkapp.New(options)
	if err != nil {
		panic(err)
	}
	svc := svc.NewContext(app)
	app.Hunt(server.NewServer(svc), router.NewRouter(svc))
}
