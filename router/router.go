package router

import (
	demoHandler "game-third-api/handler/demo"
	"game-third-api/repo"
	"game-third-api/svc"
)

type Router struct {
	svc         *svc.Context
	repo        *repo.Repo
	demoHandler *demoHandler.DemoHandler
}

func NewRouter(svc *svc.Context) *Router {
	repo := repo.NewRepo(svc)
	return &Router{
		svc:         svc,
		repo:        repo,
		demoHandler: demoHandler.NewDemoHandler(svc, repo),
	}
}

func (r *Router) Start() {
	r.demoHandler.Start()

}

func (r *Router) Stop() {
}
