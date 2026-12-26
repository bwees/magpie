package dtos

import (
	"magpie/internal/domain"
)

type TitleAccessResponse struct {
	ManageFiles bool `json:"manageFiles"`
}

type TitleByID struct {
	ID   domain.TitleID `path:"id"`
	User domain.Principal
}
