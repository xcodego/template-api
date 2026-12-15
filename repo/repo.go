package repo

import "game-third-api/svc"

type Repo struct {
	svc *svc.Context
}

func NewRepo(svc *svc.Context) *Repo {
	return &Repo{
		svc: svc,
	}
}
