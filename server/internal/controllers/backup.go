package controllers

import (
	"context"
	"net/http"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type BackupController struct {
	service *services.BackupService
}

func NewBackupController(s *services.BackupService) *BackupController {
	return &BackupController{service: s}
}

func (c *BackupController) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/platform/backups", c.list, web.Route{Access: admin, ID: "listBackups", Summary: "List database backups, newest first (admin)"})
	r.Post("/platform/backups", c.create, web.Route{Access: admin, ID: "createBackup", Summary: "Back up the database now (admin)", Timeout: services.DailyTimeout})
	r.Post("/platform/backups/{name}/restore", c.restore, web.Route{Access: admin, Status: http.StatusAccepted, ID: "restoreBackup", Summary: "Restore a backup and restart the server (admin)", Timeout: services.DailyTimeout})
}

func (c *BackupController) list(context.Context, gusset.None) ([]dtos.BackupResponse, error) {
	backups, err := c.service.List()
	if err != nil {
		return nil, err
	}
	response := make([]dtos.BackupResponse, 0, len(backups))
	for _, b := range backups {
		response = append(response, dtos.BackupResponse(b))
	}
	return response, nil
}

func (c *BackupController) create(ctx context.Context, _ gusset.None) (dtos.BackupResponse, error) {
	backup, err := c.service.Manual(ctx)
	return dtos.BackupResponse(backup), err
}

func (c *BackupController) restore(_ context.Context, in dtos.BackupByName) (dtos.RestoreResponse, error) {
	return dtos.RestoreResponse{Restarting: true}, c.service.Restore(in.Name)
}
